package web

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func write(t *testing.T, content string, path ...string) string {
	t.Helper()
	file := filepath.Join(path...)
	os.MkdirAll(filepath.Dir(file), 0755)
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestVoiceChat(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	for name, port := range map[string]string{"mia": "25565", "otra": "25570"} {
		c.do("POST", "/api/instances", map[string]any{"name": name})
		write(t, "server-port="+port+"\n", instance.Dir(name), "server.properties")
		putPluginJar(t, instance.Dir(name), "voicechat")
	}
	const path = "/api/instances/mia/integrations/voicechat"
	settings := map[string]any{"distance": 60, "whisper": 10, "groups": false, "recording": false, "required": true}

	_, body := c.do("GET", path, nil)
	if body["configured"] != false || body["port"] != 24454.0 || body["clash"] != "otra" || body["freePort"] != 24455.0 {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("POST", path+"/save", map[string]any{"port": 24455, "settings": settings}); errorCode(body) != "voicechat.never_started" {
		t.Errorf("got %v", body)
	}

	config := write(t, "# The port\nport=24454\nvoice_host=\nmax_voice_distance=48.0\n", instance.Dir("mia"), "plugins", "voicechat", "voicechat-server.properties")
	for name, input := range map[string]map[string]any{
		"puerto":    {"port": 0, "settings": settings},
		"direccion": {"port": 24455, "address": "mal\nport=1", "settings": settings},
		"susurro":   {"port": 24455, "settings": map[string]any{"distance": 10, "whisper": 20}},
	} {
		if status, body := c.do("POST", path+"/save", input); status != http.StatusBadRequest || errorCode(body) != "voicechat.invalid" {
			t.Errorf("%s: got %d %v", name, status, body)
		}
	}
	_, body = c.do("POST", path+"/save", map[string]any{"port": 24455, "address": "147.185.221.1:25732", "settings": settings})
	if body["port"] != 24455.0 || body["address"] != "147.185.221.1:25732" || body["clash"] != nil || body["settings"].(map[string]any)["distance"] != 60.0 {
		t.Errorf("got %v", body)
	}
	if data, _ := os.ReadFile(config); !strings.HasPrefix(string(data), "# The port\nport=24455\n") || !strings.Contains(string(data), "force_voice_chat=true") {
		t.Errorf("got %s", data)
	}

	if got := panel.ExtraPorts(instance.Dir("mia")); !slices.Equal(got, []supervisor.Port{{Number: 24455, Protocol: supervisor.UDP}}) {
		t.Errorf("got %v", got)
	}
	c.do("PATCH", "/api/settings", map[string]any{"disabledIntegrations": []string{"voicechat"}})
	if got := panel.ExtraPorts(instance.Dir("mia")); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	c.do("PATCH", "/api/settings", map[string]any{"disabledIntegrations": []string{}})

	fake.setState("mia", supervisor.StateRunning)
	fake.logs = func([]string) []supervisor.Line {
		return []supervisor.Line{{Seq: 3, Time: time.Now(), Text: "[12:38:15 ERROR]: [voicechat] Failed to run voice chat at UDP port 24455, make sure no other application is running at that port"}}
	}
	if _, body := c.do("GET", path, nil); body["voice"] != "failed" {
		t.Errorf("got %v", body)
	}
}

func TestPlasmoVoice(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	write(t, "server-port=25570\n", instance.Dir("mia"), "server.properties")
	putPluginJar(t, instance.Dir("mia"), "PlasmoVoice")
	write(t, "[host]\nip = \"0.0.0.0\"\nport = 0\n\n[voice]\nclient_mod_required = false\n\n[voice.proximity]\ndistances = [8, 16, 32]\ndefault_distance = 16\n", instance.Dir("mia"), "plugins", "PlasmoVoice", "config.toml")
	const path = "/api/instances/mia/integrations/plasmovoice"

	if _, body := c.do("GET", path, nil); body["port"] != 25570.0 || body["ownPort"] != false {
		t.Errorf("got %v", body)
	}
	save := map[string]any{"samePort": true, "address": "voz.ejemplo.com", "settings": map[string]any{"distances": []int{32, 8, 8}, "default": 8, "required": true}}
	_, body := c.do("POST", path+"/save", save)
	if got := body["settings"].(map[string]any); body["address"] != "voz.ejemplo.com" || len(got["distances"].([]any)) != 2 || got["required"] != true {
		t.Errorf("got %v", body)
	}

	fake.setState("mia", supervisor.StateRunning)
	answers := map[string][]string{
		"vlist":           {"Clients (1/2): Steve"},
		"vmutelist":       {"Muted players:", "Alex, expires: never. Reason: not specified", ".Bea_1 muted by Steve, expires: 2026.12.24 at 10:00:00. Reason: ruido"},
		"vmute Alex 1h":   {"Muted Alex for 1 h. Reason: not specified"},
		"vmute Nadie 1h":  {"Player not found"},
		"vreload":         {"Config reloaded"},
		"vmute Alex 1h; ": {},
	}
	fake.logs = func(commands []string) []supervisor.Line {
		lines := []supervisor.Line{}
		for _, command := range commands {
			for _, answer := range answers[strings.TrimPrefix(command, "mia: ")] {
				lines = append(lines, supervisor.Line{Seq: uint64(3 + len(lines)), Time: time.Now(), Text: "[12:00:00 INFO]: " + answer})
			}
		}
		return lines
	}
	_, body = c.do("POST", path+"/mute", map[string]any{"player": "Alex", "duration": "1h"})
	muted, _ := body["muted"].([]any)
	if len(muted) != 2 || muted[1].(map[string]any)["player"] != ".Bea_1" || muted[1].(map[string]any)["until"] != "2026.12.24 at 10:00:00" || body["voice"].([]any)[0] != "Steve" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("POST", path+"/mute", map[string]any{"player": "Nadie", "duration": "1h"}); status != http.StatusNotFound || errorCode(body) != "plasmovoice.no_player" {
		t.Errorf("got %d %v", status, body)
	}
	for _, input := range []map[string]any{{"player": "a b", "duration": "1h"}, {"player": "Alex", "duration": "1h; stop"}} {
		if _, body := c.do("POST", path+"/mute", input); errorCode(body) != "plasmovoice.invalid" {
			t.Errorf("got %v", body)
		}
	}
	if _, body := c.do("POST", path+"/save", save); body["pending"] != false || !slices.Contains(fake.commands, "mia: vreload") {
		t.Errorf("got %v %v", body, fake.commands)
	}
}
