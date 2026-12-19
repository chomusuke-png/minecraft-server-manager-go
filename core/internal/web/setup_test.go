package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/instance"
)

// el asistente instala y deja el mundo y el EULA listos en una sola tarea
func TestInstallCanLeaveTheInstanceReady(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "nueva", "tunnel": "none"})

	status, world := c.do("GET", "/api/catalog/properties-defaults", nil)
	if status != http.StatusOK || world["port"].(float64) != 25565 || world["worldType"] != "normal" {
		t.Fatalf("got %d %v", status, world)
	}
	world["seed"] = " 12345 "

	_, body := c.do("POST", "/api/instances/nueva/install", map[string]any{"loaderType": "paper", "properties": world, "acceptEula": true})
	waitJob(t, c, body["id"].(string), "succeeded")

	_, view := c.do("GET", "/api/instances/nueva", nil)
	if view["installed"] != true || view["propertiesReady"] != true || view["eulaAccepted"] != true || view["port"].(float64) != 25565 {
		t.Fatalf("no quedo lista: %v", view)
	}
	content, _ := os.ReadFile(filepath.Join(instance.Dir("nueva"), "server.properties"))
	if !strings.Contains(string(content), "level-seed=12345\n") {
		t.Errorf("falta la semilla:\n%s", content)
	}

	// la siguiente instancia ya no recibe el puerto ocupado
	if _, again := c.do("GET", "/api/catalog/properties-defaults", nil); again["port"].(float64) != 25566 {
		t.Errorf("got %v", again["port"])
	}
	if _, own := c.do("GET", "/api/instances/nueva/properties/defaults", nil); own["port"].(float64) != 25565 {
		t.Errorf("su propio puerto no cuenta como ocupado: %v", own["port"])
	}

	// reinstalar no pisa el server.properties que ya tiene
	status, body = c.do("POST", "/api/instances/nueva/install", map[string]any{"loaderType": "paper", "properties": world})
	if status != http.StatusConflict || errorCode(body) != "properties.already_configured" {
		t.Errorf("got %d %v", status, body)
	}
}

func TestInstallChecksTheWorldBeforeDownloading(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "nueva", "tunnel": "none"})
	_, world := c.do("GET", "/api/catalog/properties-defaults", nil)

	broken := map[string]any{}
	for key, value := range world {
		broken[key] = value
	}
	broken["difficulty"] = "imposible"
	status, body := c.do("POST", "/api/instances/nueva/install", map[string]any{"loaderType": "paper", "properties": broken})
	if status != http.StatusBadRequest || errorCode(body) != "properties.difficulty_invalid" {
		t.Fatalf("got %d %v", status, body)
	}
	if _, view := c.do("GET", "/api/instances/nueva", nil); view["installed"] != false || view["job"] != nil {
		t.Errorf("no deberia haber empezado a instalar: %v", view)
	}

	// si la instalacion falla, el mundo y el EULA quedan para el reintento
	_, body = c.do("POST", "/api/instances/nueva/install", map[string]any{"loaderType": "falla", "properties": world, "acceptEula": true})
	waitJob(t, c, body["id"].(string), "failed")
	if _, view := c.do("GET", "/api/instances/nueva", nil); view["propertiesReady"] != false || view["eulaAccepted"] != false {
		t.Errorf("got %v", view)
	}
}
