package web

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
)

func TestInstanceSize(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	size := func() float64 {
		t.Helper()
		status, body := c.do("GET", "/api/instances/mia/size", nil)
		if status != http.StatusOK {
			t.Fatalf("got %d %v", status, body)
		}
		return body["bytes"].(float64)
	}

	before := size()
	os.WriteFile(filepath.Join(instance.Dir("mia"), "mundo.dat"), make([]byte, 5000), 0644)
	if got := size(); got != before {
		t.Errorf("recien medida no deberia recorrerla otra vez: %v", got)
	}
	// un cambio desde el panel se ve al toque
	if status, body := c.do("DELETE", "/api/instances/mia/files?path=mundo.dat", nil); status != http.StatusNoContent {
		t.Fatalf("got %d %v", status, body)
	}
	c.upload("/api/instances/mia/files", "file", "otro.dat", "12345")
	if got := size(); got != before+5 {
		t.Errorf("got %v, quiero %v", got, before+5)
	}
}
