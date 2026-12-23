package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
)

func TestPlayersEndpoints(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	// sin las listas, porque el servidor nunca arranco, todo viene vacio
	status, body := c.do("GET", "/api/instances/mi_server/players", nil)
	if status != http.StatusOK {
		t.Fatalf("got %d %v", status, body)
	}
	for _, key := range []string{"online", "ops", "banned", "whitelist"} {
		if list, ok := body[key].([]any); !ok || len(list) != 0 {
			t.Errorf("%s = %v, deberia ser una lista vacia", key, body[key])
		}
	}

	dir := instance.Dir("mi_server")
	os.WriteFile(filepath.Join(dir, "ops.json"), []byte(`[{"uuid":"u1","name":"Steve","level":4,"bypassesPlayerLimit":false}]`), 0644)
	os.WriteFile(filepath.Join(dir, "banned-players.json"), []byte(`[{"uuid":"u2","name":"Griefer","source":"Server","expires":"forever","reason":"rompio todo"}]`), 0644)
	os.WriteFile(filepath.Join(dir, "whitelist.json"), []byte(""), 0644)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("white-list=true\n"), 0644)
	fake.mu.Lock()
	fake.players = map[string][]string{"mi_server": {"Steve", "Alex"}}
	fake.mu.Unlock()

	_, body = c.do("GET", "/api/instances/mi_server/players", nil)
	if online := body["online"].([]any); len(online) != 2 || online[1] != "Alex" {
		t.Errorf("online = %v", online)
	}
	if ops := body["ops"].([]any); len(ops) != 1 || ops[0].(map[string]any)["level"] != float64(4) {
		t.Errorf("ops = %v", ops)
	}
	if banned := body["banned"].([]any); len(banned) != 1 || banned[0].(map[string]any)["reason"] != "rompio todo" {
		t.Errorf("banned = %v", banned)
	}
	if body["whitelistEnabled"] != true {
		t.Errorf("whitelistEnabled = %v", body["whitelistEnabled"])
	}

	if status, _ := c.do("POST", "/api/instances/mi_server/players/Alex/ban", map[string]any{"reason": "  hizo trampa "}); status != http.StatusNoContent {
		t.Fatalf("ban: got %d", status)
	}
	if status, _ := c.do("POST", "/api/instances/mi_server/players/Steve/deop", nil); status != http.StatusNoContent {
		t.Fatalf("deop: got %d", status)
	}
	fake.mu.Lock()
	commands := append([]string{}, fake.commands...)
	fake.mu.Unlock()
	want := []string{"mi_server: ban Alex hizo trampa", "mi_server: deop Steve"}
	if len(commands) != len(want) || commands[0] != want[0] || commands[1] != want[1] {
		t.Errorf("comandos = %v, want %v", commands, want)
	}

	if status, body := c.do("POST", "/api/instances/mi_server/players/Alex/borrar", nil); status != http.StatusBadRequest || errorCode(body) != codePlayerActionInvalid {
		t.Errorf("accion desconocida: got %d %v", status, body)
	}
}

func TestPlayerHead(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	response, err := c.http.Get(c.base + "/api/instances/mia/players/Steve/head")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" || response.Header.Get("Cache-Control") != "private, max-age=300" {
		t.Errorf("got %d %v", response.StatusCode, response.Header)
	}
	if status, body := c.do("GET", "/api/instances/mia/players/.Bedrock/head", nil); status != http.StatusNotFound || errorCode(body) != codePlayerNoHead {
		t.Errorf("got %d %v", status, body)
	}
}

func TestPlayerCommand(t *testing.T) {
	cases := []struct {
		name, action, player, reason string
		want                         string
		wantErr                      string
	}{
		{"kick sin motivo", "kick", "Steve", "", "kick Steve", ""},
		{"kick con motivo", "kick", "Steve", "afk", "kick Steve afk", ""},
		{"op ignora el motivo", "op", "Steve", "porque si", "op Steve", ""},
		{"whitelist", "whitelist-add", "Alex_2", "", "whitelist add Alex_2", ""},
		{"bedrock con prefijo de floodgate", "kick", ".Steve", "", "kick .Steve", ""},
		{"un nombre no puede colar otro comando", "kick", "Steve;stop", "", "", codePlayerInvalid},
		{"ni espacios", "ban", "Steve stop", "", "", codePlayerInvalid},
		{"nombre demasiado largo", "op", "UnNombreDeMasDeDieciseis", "", "", codePlayerInvalid},
		{"motivo con salto de linea", "ban", "Steve", "uno\nstop", "", codePlayerReasonInvalid},
		{"accion desconocida", "stop", "Steve", "", "", codePlayerActionInvalid},
	}

	for _, c := range cases {
		got, err := playerCommand(c.action, c.player, c.reason)
		if c.wantErr != "" {
			if code := errorCodeOf(err); code != c.wantErr {
				t.Errorf("%s: error %v, want %s", c.name, err, c.wantErr)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %q %v, want %q", c.name, got, err, c.want)
		}
	}
}

func errorCodeOf(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}
