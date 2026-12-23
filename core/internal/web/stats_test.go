package web

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
)

func TestPlayerStats(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	path := "/api/instances/mia/stats"

	if status, body := c.do("GET", path, nil); status != http.StatusOK || len(body["players"].([]any)) != 0 {
		t.Errorf("sin mundo: got %d %v", status, body)
	}

	const online, offline = "11111111-1111-4111-8111-111111111111", "22222222-2222-3222-8222-222222222222"
	dir := filepath.Join(instance.Dir("mia"), "world", "stats")
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, offline+".json"), []byte(`{"stats": {"minecraft:custom": {"minecraft:play_time": 20}}}`), 0644)
	os.WriteFile(filepath.Join(dir, online+".json"), []byte(`{"stats": {"minecraft:custom": {"minecraft:play_time": 40},
		"minecraft:mined": {"minecraft:dirt": 3}, "minecraft:killed_by": {"minecraft:cave_spider": 1}}}`), 0644)

	_, body := c.do("GET", path, nil)
	players := body["players"].([]any)
	if len(players) != 2 {
		t.Fatalf("got %v", body)
	}
	// solo las cuentas de Java se le preguntan a Mojang
	first, second := players[0].(map[string]any), players[1].(map[string]any)
	if first["name"] != "Steve" || first["playTime"] != 2.0 || second["uuid"] != offline || second["name"] != "" {
		t.Errorf("got %v", players)
	}

	_, body = c.do("GET", path+"/"+online+"?lang=es", nil)
	top := body["top"].(map[string]any)
	name := func(group string) any { return top[group].([]any)[0].(map[string]any)["name"] }
	if body["name"] != "Steve" || name("mined") != "Tierra" || name("killed_by") != "Cave spider" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("GET", path+"/nadie", nil); status != http.StatusNotFound || errorCode(body) != codePlayerNoStats {
		t.Errorf("got %d %v", status, body)
	}
}
