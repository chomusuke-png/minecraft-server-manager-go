package supervisor

import (
	"slices"
	"strings"
	"testing"

	"minecraft-manager/internal/instance"
)

func TestColorsDoNotHideWhatALineSays(t *testing.T) {
	h := newHarness(t)
	h.ready("a", 25565, "colors")
	h.sup.maxCrashes = 1
	h.sup.Start("a", StartOptions{})
	h.waitFor("a", CodeRunning)
	if event := h.waitFor("a", CodePlayerJoined); event.Params["player"] != "Steve" {
		t.Errorf("got %v", event.Params)
	}
	waitClosed(t, h.sup.Wait("a"))

	// la consola los guarda para pintarlos, el registro de la caida no
	if !slices.ContainsFunc(h.sup.Logs("a", 0), func(line Line) bool { return line.Text == "\x1b[38;5;14mse cayo\x1b[m" }) {
		t.Error("la consola perdio los colores")
	}
	if _, text, _ := CrashLog(instance.Dir("a")); !strings.Contains(text, "\nse cayo") || strings.Contains(text, "\x1b") {
		t.Errorf("got %q", text)
	}
}
