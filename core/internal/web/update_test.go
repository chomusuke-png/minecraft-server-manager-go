package web

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/relaunch"
	"minecraft-manager/internal/selfupdate"
	"minecraft-manager/internal/supervisor"
)

func withUpdate(t *testing.T) (*Server, *fakeServers, *client) {
	t.Helper()
	panel, servers, c := setup(t)
	c.loginAsAdmin(panel)
	panel.version, panel.updateWarn = "v1.8.0", 0
	// si no, el aviso a los jugadores sale en el idioma del equipo
	language := i18n.Language()
	i18n.SetLanguage("es")
	t.Cleanup(func() { i18n.SetLanguage(language) })
	t.Cleanup(func() { os.Remove(approot.Path("panel_update.json")) })
	return panel, servers, c
}

func TestUpdateSavesWhatToTurnOnAndRestarts(t *testing.T) {
	panel, servers, c := withUpdate(t)
	servers.states = map[string]supervisor.State{"mia": supervisor.StateRunning, "otra": supervisor.StateStopped}
	servers.players = map[string][]string{"mia": {"Steve"}}

	if status, body := c.do("POST", "/api/update", map[string]string{"version": "v8.0.0"}); status != http.StatusConflict || errorCode(body) != codeUpdateUnavailable {
		t.Errorf("no es la que se mostro: %d %v", status, body)
	}
	status, job := c.do("POST", "/api/update", map[string]string{"version": "v9.0.0"})
	if status != http.StatusAccepted {
		t.Fatalf("got %d %v", status, job)
	}
	waitJob(t, c, job["id"].(string), "succeeded")
	select {
	case <-panel.restart:
	case <-time.After(time.Second):
		t.Fatal("deberia pedir el reinicio")
	}
	if !slices.ContainsFunc(servers.commands, func(command string) bool { return command == "mia: say El servidor se reinicia en 1 minuto." }) {
		t.Errorf("got %q", servers.commands)
	}
	if status, body := c.do("POST", "/api/tools/playit/download", nil); status != http.StatusConflict || errorCode(body) != codeUpdateRunning {
		t.Errorf("ya no se puede empezar otra tarea: %d %v", status, body)
	}
}

func TestAFailedUpdateLeavesEverythingRunning(t *testing.T) {
	panel, _, c := withUpdate(t)
	panel.ops.downloadUpdate = func(*selfupdate.Release) (string, error) { return "", errors.New("sin internet") }
	_, job := c.do("POST", "/api/update", map[string]string{"version": "v9.0.0"})
	if failed := waitJob(t, c, job["id"].(string), "failed"); errorCode(failed) != codeUpdateFailed {
		t.Errorf("got %v", failed)
	}
	if len(panel.restart) != 0 {
		t.Error("no deberia reiniciar")
	}
	if status, _ := c.do("POST", "/api/tools/playit/download", nil); status != http.StatusAccepted {
		t.Errorf("got %d", status)
	}
}

func TestUpdateWaitsForOtherTasks(t *testing.T) {
	panel, _, _ := withUpdate(t)
	release := make(chan struct{})
	job, err := panel.jobs.start("mia", "backup", "es", func(func(JobProgress)) error { <-release; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if panel.jobs.freeze(updateJob) {
		t.Error("hay una copia en curso")
	}
	close(release)
	panel.jobs.wait(job)
	if !panel.jobs.freeze(updateJob) {
		t.Error("ya termino")
	}
}

func TestAfterUpdatingServersTurnOnAgain(t *testing.T) {
	panel, servers, c := withUpdate(t)
	panel.resume(relaunch.State{From: "v1.7.0", To: "v1.8.0", Servers: []string{"mia"}})
	if servers.states["mia"] != supervisor.StateRunning {
		t.Error("estaba encendido antes de actualizar")
	}
	_, body := c.do("GET", "/api/update", nil)
	if result, _ := body["result"].(map[string]any); result["version"] != "v1.8.0" || result["failed"] != false || body["boot"] == "" || body["canInstall"] != true {
		t.Errorf("got %v", body)
	}
}
