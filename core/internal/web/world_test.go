package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
)

func TestTheSeedNeedsPermission(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	viewer := c.user("mira", map[string]any{"mia": c.role("Mirar", permStats)})
	editor := c.user("edita", map[string]any{"mia": c.role("Editar", permStats, permProperties)})
	path := "/api/instances/mia/world"

	if status, body := viewer.do("GET", path, nil); status != http.StatusOK || body["days"] != nil {
		t.Errorf("sin mundo: got %d %v", status, body)
	}

	// un level.dat con dos dias y la semilla 7
	var level bytes.Buffer
	zip := gzip.NewWriter(&level)
	zip.Write([]byte("\x0a\x00\x00\x0a\x00\x04Data" +
		"\x04\x00\x07DayTime\x00\x00\x00\x00\x00\x00\xbb\x80" +
		"\x04\x00\x0aRandomSeed\x00\x00\x00\x00\x00\x00\x00\x07" +
		"\x00\x00"))
	zip.Close()
	world := filepath.Join(instance.Dir("mia"), "world")
	os.MkdirAll(world, 0755)
	os.WriteFile(filepath.Join(world, "level.dat"), level.Bytes(), 0644)

	if _, body := viewer.do("GET", path, nil); body["days"] != 2.0 || body["seed"] != nil {
		t.Errorf("deberia ver los dias y no la semilla: %v", body)
	}
	if _, body := editor.do("GET", path, nil); body["seed"] != "7" {
		t.Errorf("got %v", body)
	}
}
