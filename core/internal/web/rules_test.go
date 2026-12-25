package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func saveRules(dir, keep, speed string) {
	entry := func(name, value string) string {
		return "\x08\x00" + string(rune(len(name))) + name + "\x00" + string(rune(len(value))) + value
	}
	var out bytes.Buffer
	packed := gzip.NewWriter(&out)
	packed.Write([]byte("\x0a\x00\x00\x0a\x00\x04Data\x0a\x00\x09GameRules" + entry("keepInventory", keep) + entry("randomTickSpeed", speed) + "\x00\x00\x00"))
	packed.Close()
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "level.dat"), out.Bytes(), 0644)
}

func TestRules(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	dir := instance.Dir("mia")
	instance.SaveMeta(dir, instance.InstanceMeta{LoaderType: "paper", MCVersion: "1.21.1"})
	saveRules(filepath.Join(dir, "world"), "false", "3")
	path := "/api/instances/mia/rules"

	status, body := c.do("GET", path, nil)
	if rules, _ := body["rules"].([]any); status != http.StatusOK || body["running"] != false || len(rules) != 2 {
		t.Fatalf("got %d %v", status, body)
	}
	if status, body := c.do("PATCH", path, map[string]any{"keepInventory": true}); status != http.StatusConflict || errorCode(body) != supervisor.CodeNotRunning {
		t.Errorf("apagado: got %d %v", status, body)
	}

	fake.setState("mia", supervisor.StateRunning)
	if status, body := c.do("GET", path, nil); status != http.StatusBadGateway || errorCode(body) != codeRulesNoAnswer {
		t.Errorf("sin respuesta: got %d %v", status, body)
	}

	// un servidor que solo acepta velocidades de un digito
	fake.logs = func(commands []string) []supervisor.Line {
		var lines []supervisor.Line
		keep, speed := "false", "3"
		for i, command := range commands {
			command = strings.TrimPrefix(command, "mia: ")
			if value, ok := strings.CutPrefix(command, "gamerule keepInventory "); ok {
				keep = value
			}
			if value, ok := strings.CutPrefix(command, "gamerule randomTickSpeed "); ok && len(value) == 1 {
				speed = value
			}
			if command == "save-all" {
				saveRules(filepath.Join(dir, "world"), keep, speed)
				lines = append(lines, supervisor.Line{Seq: uint64(10 + i), Text: "[12:00:00 INFO]: System chat: Saved the game"})
			}
		}
		return lines
	}
	fake.commands = nil
	if status, body := c.do("PATCH", path, map[string]any{"keepInventory": true}); status != http.StatusOK || body["running"] != true {
		t.Errorf("got %d %v", status, body)
	}
	want := []string{
		"mia: gamerule keepInventory true",
		"mia: execute in minecraft:the_nether run gamerule keepInventory true",
		"mia: execute in minecraft:the_end run gamerule keepInventory true",
		"mia: save-all",
	}
	if !slices.Equal(fake.commands, want) {
		t.Errorf("got %q", fake.commands)
	}
	if status, body := c.do("PATCH", path, map[string]any{"randomTickSpeed": 99}); status != http.StatusConflict || errorCode(body) != codeRulesNotApplied {
		t.Errorf("got %d %v", status, body)
	}

	sent := len(fake.commands)
	for _, wrong := range []map[string]any{{"keepInventory": 1}, {"randomTickSpeed": "3"}, {"randomTickSpeed": 1.5}, {"keepInventory": nil}, {"otra true": true}} {
		if status, body := c.do("PATCH", path, wrong); status != http.StatusBadRequest || errorCode(body) != codeRulesInvalid {
			t.Errorf("%v: got %d %v", wrong, status, body)
		}
	}
	if len(fake.commands) != sent {
		t.Errorf("se mandaron %q", fake.commands[sent:])
	}
}
