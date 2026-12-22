package supervisor

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
)

func addMod(t *testing.T, instanceName, jar, toml string) {
	t.Helper()
	path := filepath.Join(instance.Dir(instanceName), "mods", jar)
	os.MkdirAll(filepath.Dir(path), 0755)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	entry, _ := writer.Create("META-INF/mods.toml")
	entry.Write([]byte(toml))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func addWorld(instanceName string) {
	path := filepath.Join(instance.Dir(instanceName), "world", "level.dat")
	os.MkdirAll(filepath.Dir(path), 0755)
	os.WriteFile(path, nil, 0644)
}

const shinyToml = "[[mods]]\nmodId=\"shiny\"\n"

func modActive(instanceName, jar string) bool {
	_, err := os.Stat(filepath.Join(instance.Dir(instanceName), "mods", jar))
	return err == nil
}

func TestAClientModIsDisabledAndTheServerStarts(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "clientmod")
	h.sup.maxCrashes = 1
	addMod(t, "a", "shiny.jar", shinyToml)
	addMod(t, "a", "bloques.jar", "[[mods]]\nmodId=\"bloques\"\n")
	h.sup.Start("a", StartOptions{})
	if event := h.waitFor("a", CodeClientModDisabled); event.Params["mods"] != "shiny.jar" {
		t.Errorf("got %v", event.Params)
	}
	h.waitFor("a", CodeRunning)

	if modActive("a", "shiny.jar") || !modActive("a", "shiny.jar.disabled") || !modActive("a", "bloques.jar") {
		t.Error("deberia desactivar solo el culpable")
	}
	if crash := h.sup.Status("a").Crash; crash == nil || crash.Code != CodeClientModDisabled || len(crash.Suspects) != 0 {
		t.Errorf("got %+v", crash)
	}
	if !mods.MayHaveWorked(instance.Dir("a"), "bloques.jar") {
		t.Error("deberia anotar los mods con los que encendio")
	}
}

func TestADoubtfulClientModIsLeftForSomeoneToDecide(t *testing.T) {
	cases := map[string]struct {
		setup func(h *harness)
		want  string
	}{
		"mundo sin nada anotado": {func(*harness) { addWorld("a") }, SuspectWorked},
		"ya habia funcionado": {func(*harness) {
			addWorld("a")
			mods.RememberWorking(instance.Dir("a"), []string{"shiny"})
		}, SuspectWorked},
		"otro lo necesita": {func(h *harness) {
			addMod(h.t, "a", "otro.jar", "[[mods]]\nmodId=\"otro\"\n[[dependencies.otro]]\nmodId=\"shiny\"\nmandatory=true\n")
		}, SuspectNeeded},
		"protegido": {func(*harness) {
			os.WriteFile(filepath.Join(instance.Dir("a"), mods.WhitelistFileName), []byte("shiny.jar\n"), 0644)
		}, SuspectProtected},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.ready("a", 25565, "clientmod")
			addMod(t, "a", "shiny.jar", shinyToml)
			c.setup(h)
			h.sup.Start("a", StartOptions{})
			h.waitFor("a", CodeClientModSuspect)
			waitClosed(t, h.sup.Wait("a"))

			status := h.sup.Status("a")
			if status.State != StateCrashed || !status.Crash.Final || len(status.Crash.Suspects) != 1 || status.Crash.Suspects[0].Why != c.want {
				t.Fatalf("got %s %+v", status.State, status.Crash)
			}
			if !modActive("a", "shiny.jar") || slices.Contains(h.codes("a"), CodeRestarting) {
				t.Error("no deberia tocar el mod ni volver a intentar")
			}
		})
	}
}

func TestANewModInAnOldWorldIsDisabled(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "clientmod")
	addMod(t, "a", "shiny.jar", shinyToml)
	addWorld("a")
	mods.RememberWorking(instance.Dir("a"), []string{"bloques"})
	h.sup.Start("a", StartOptions{})
	h.waitFor("a", CodeClientModDisabled)
	h.waitFor("a", CodeRunning)
}
