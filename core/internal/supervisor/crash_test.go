package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/instance"
)

func (h *harness) setMode(name, mode string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.modes[name] = mode
}

func TestCrashIsRememberedUntilStartedAgain(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "crash")
	if err := h.sup.Start("a", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("a", CodeRestartGaveUp)
	waitClosed(t, h.sup.Wait("a"))

	// otro supervisor es el panel despues de reiniciarlo
	restarted := New(config.NewStore(&config.Config{}, ""))
	for name, sup := range map[string]*Supervisor{"abierto": h.sup, "reiniciado": restarted} {
		status := sup.Status("a")
		if status.State != StateCrashed || status.Crash == nil || !status.Crash.Final || status.Crash.Code != CodeRestartGaveUp || !status.Crash.HasLog {
			t.Errorf("%s: got %s %+v", name, status.State, status.Crash)
		}
	}
	source, text, ok := CrashLog(instance.Dir("a"))
	if !ok || source != "" || !strings.Contains(text, "Exception in server tick loop") {
		t.Errorf("got %q %q", source, text)
	}
	// cada intento arranca de nuevo: solo cuenta el ultimo
	if n := strings.Count(text, "Starting minecraft server"); n != 1 {
		t.Errorf("el registro trae %d intentos", n)
	}

	h.setMode("a", "")
	if err := h.sup.Start("a", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("a", CodeRunning)
	if status := h.sup.Status("a"); status.Crash != nil {
		t.Errorf("iniciarlo a mano deberia sacar el aviso, got %+v", status.Crash)
	}
	if status := restarted.Status("a"); status.State != StateStopped || status.Crash != nil {
		t.Errorf("got %s %+v", status.State, status.Crash)
	}
}

func TestARecoveredCrashStaysVisible(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "crash")
	h.sup.maxCrashes = 100
	h.sup.Start("a", StartOptions{})
	h.waitFor("a", CodeCrashed)
	h.setMode("a", "")
	h.waitFor("a", CodeRunning)

	status := h.sup.Status("a")
	if status.State != StateRunning || status.Crash == nil || status.Crash.Final || status.Crash.Code != CodeCrashed {
		t.Errorf("got %s %+v", status.State, status.Crash)
	}
}

func TestExitingCleanlyWithAReportIsACrash(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "report")
	h.sup.maxCrashes = 1
	// un informe viejo no es de esta caida
	old := filepath.Join(instance.Dir("a"), "crash-reports", "crash-viejo.txt")
	os.MkdirAll(filepath.Dir(old), 0755)
	os.WriteFile(old, []byte("Description: Vieja\n"), 0644)
	past := time.Now().Add(-time.Hour)
	os.Chtimes(old, past, past)

	h.sup.Start("a", StartOptions{})
	h.waitFor("a", CodeRestartGaveUp)
	waitClosed(t, h.sup.Wait("a"))

	crash := h.sup.Status("a").Crash
	if crash == nil || crash.Report != "crash-reports/crash-nuevo.txt" || crash.Reason != "Ticking entity · java.lang.NullPointerException: algo" {
		t.Fatalf("got %+v", crash)
	}
	if source, text, _ := CrashLog(instance.Dir("a")); source != crash.Report || !strings.Contains(text, "Ticking entity") {
		t.Errorf("got %q %q", source, text)
	}
	// sin el informe queda el final de la consola
	os.RemoveAll(filepath.Dir(old))
	if source, text, ok := CrashLog(instance.Dir("a")); !ok || source != "" || !strings.Contains(text, "Done (") {
		t.Errorf("got %v %q %q", ok, source, text)
	}
}

func TestClosingBeforeLoadingIsACrash(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "halfload")
	h.sup.maxCrashes = 1
	h.sup.Start("a", StartOptions{})
	event := h.waitFor("a", CodeClosedLoading)
	if event.Params["exitCode"] != 0 {
		t.Errorf("got %v", event.Params)
	}
	waitClosed(t, h.sup.Wait("a"))
	if state := h.sup.Status("a").State; state != StateCrashed {
		t.Errorf("got %s", state)
	}
}

func TestStartingFromTheConsoleClearsTheNotice(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "crash")
	h.sup.maxCrashes = 1
	h.sup.Start("a", StartOptions{})
	h.waitFor("a", CodeRestartGaveUp)
	waitClosed(t, h.sup.Wait("a"))

	ForgetCrash(instance.Dir("a"))
	if status := h.sup.Status("a"); status.State != StateStopped || status.Crash != nil {
		t.Errorf("got %s %+v", status.State, status.Crash)
	}
}
