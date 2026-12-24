package web

import (
	"archive/zip"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func TestIntegrationErrorsAreTranslated(t *testing.T) {
	seen := map[string]bool{}
	for _, item := range newIntegrations() {
		if seen[item.ID()] {
			t.Errorf("%s esta dos veces", item.ID())
		}
		seen[item.ID()] = true
		for code := range item.Errors() {
			if !strings.HasPrefix(code, item.ID()+".") || !i18n.Has(code) {
				t.Errorf("%s: el codigo %q no es suyo o no tiene texto", item.ID(), code)
			}
		}
	}
}

func TestIntegrations(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	path := "/api/instances/mia/integrations/chunky"
	available := func(want int) {
		t.Helper()
		status, body := c.do("GET", "/api/instances/mia/integrations", nil)
		if list, ok := body["integrations"].([]any); status != http.StatusOK || !ok || len(list) != want || want == 1 && list[0] != "chunky" {
			t.Errorf("got %d %v", status, body)
		}
	}
	available(0)

	if status, body := c.do("GET", path, nil); status != http.StatusConflict || errorCode(body) != codeIntegrationMissing {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("GET", "/api/instances/mia/integrations/nada", nil); status != http.StatusNotFound || errorCode(body) != codeIntegrationNotFound {
		t.Errorf("got %d %v", status, body)
	}

	putPluginJar(t, instance.Dir("mia"), "Chunky")

	available(1)
	fake.setState("mia", supervisor.StateRunning)
	if status, body := c.do("GET", path, nil); status != http.StatusOK || body["running"] != true || len(body["worlds"].([]any)) != 3 {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("POST", path+"/nada", map[string]any{"world": "world"}); status != http.StatusBadRequest {
		t.Errorf("got %d %v", status, body)
	}
	if _, body := c.do("GET", "/api/instances/mia/addons", nil); body["integrations"].(map[string]any)["Chunky.jar"] != "chunky" {
		t.Errorf("got %v", body)
	}

	turnOff := func(ids ...string) map[string]any {
		_, body := c.do("PATCH", "/api/settings", map[string]any{"disabledIntegrations": append([]string{}, ids...)})
		return body
	}
	if body := turnOff("nada"); errorCode(body) != codeIntegrationNotFound {
		t.Errorf("got %v", body)
	}
	if body := turnOff("chunky"); body["integrations"].([]any)[0].(map[string]any)["enabled"] != false {
		t.Errorf("got %v", body)
	}
	available(0)
	if status, body := c.do("GET", path, nil); status != http.StatusConflict || errorCode(body) != codeIntegrationOff {
		t.Errorf("got %d %v", status, body)
	}
	if _, body := c.do("GET", "/api/instances/mia/addons", nil); len(body["integrations"].(map[string]any)) != 0 {
		t.Errorf("got %v", body)
	}
	turnOff()
	available(1)

	fake.setState("mia", supervisor.StateStopped)
	c.do("PATCH", "/api/instances/mia/addons/plugins/Chunky.jar", map[string]any{"enabled": false})
	available(0)
}

func putPluginJar(t *testing.T, instanceDir, name string) {
	t.Helper()
	os.MkdirAll(filepath.Join(instanceDir, "plugins"), 0755)
	file, err := os.Create(filepath.Join(instanceDir, "plugins", name+".jar"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	jar := zip.NewWriter(file)
	defer jar.Close()
	entry, _ := jar.Create("plugin.yml")
	entry.Write([]byte("name: " + name + "\n"))
}
