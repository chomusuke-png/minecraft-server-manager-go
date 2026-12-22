package web

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func TestFilesEndpoints(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	dir := instance.Dir("mia")
	os.MkdirAll(filepath.Join(dir, "config"), 0755)
	os.WriteFile(filepath.Join(dir, "config", "año nuevo.yml"), []byte("a: 1\n"), 0644)
	base := "/api/instances/mia/files"
	at := "?path=" + url.QueryEscape("config/año nuevo.yml")

	if list := c.list(base + "?path=config"); len(list) != 1 || list[0]["name"] != "año nuevo.yml" || list[0]["dir"] != false {
		t.Fatalf("got %v", list)
	}
	_, text := c.do("GET", base+"/content"+at, nil)
	if status, body := c.do("PUT", base+"/content"+at, map[string]any{"content": "a: 2\n", "modified": text["modified"]}); status != http.StatusOK || body["content"] != "a: 2\n" {
		t.Errorf("got %d %v", status, body)
	}

	resp, err := c.http.Get(c.base + base + "/download" + at)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(raw) != "a: 2\n" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || resp.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("descarga: %q %v", raw, resp.Header)
	}

	if status, body := c.upload(base+"?path=config", "file", "otro.txt", "1"); status != http.StatusOK {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.upload(base+"?path=config", "file", "otro.txt", "2"); status != http.StatusConflict || errorCode(body) != files.CodeExists {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.upload(base+"?path=config&overwrite=1", "file", "otro.txt", "2"); status != http.StatusOK {
		t.Errorf("got %d", status)
	}

	// con el servidor andando se puede editar pero no borrar
	fake.setState("mia", supervisor.StateRunning)
	if status, body := c.do("DELETE", base+"?path=config", nil); status != http.StatusConflict {
		t.Errorf("got %d %v", status, body)
	}
	fake.setState("mia", supervisor.StateStopped)
	if status, _ := c.do("DELETE", base+"?path=config", nil); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	for _, path := range []string{"../otra/instance.json", "..%2F..%2Fconfig.json"} {
		if status, body := c.do("GET", base+"/content?path="+path, nil); status != http.StatusBadRequest {
			t.Errorf("%s: got %d %v", path, status, body)
		}
	}
}
