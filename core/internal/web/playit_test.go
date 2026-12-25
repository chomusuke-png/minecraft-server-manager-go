package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/playitapi"
	"minecraft-manager/internal/playitapi/playitapitest"
)

func withPlayit(t *testing.T) (*Server, *client, *playitapitest.Server) {
	t.Helper()
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	remote := &playitapitest.Server{}
	api := httptest.NewServer(remote)
	t.Cleanup(api.Close)
	panel.playit.API, panel.playitWait = api.URL, 50*time.Millisecond
	panel.ops.playitSecret = func() string { return playitapitest.Key }
	playitServer(t, c, "mia", 25565)
	return panel, c, remote
}

func playitServer(t *testing.T, c *client, name string, port int) {
	t.Helper()
	if status, body := c.do("POST", "/api/instances", map[string]any{"name": name, "tunnel": "playit"}); status != http.StatusCreated {
		t.Fatalf("got %d %v", status, body)
	}
	movePort(t, name, port)
}

func movePort(t *testing.T, name string, port int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(instance.Dir(name), "server.properties"), []byte("server-port="+strconv.Itoa(port)+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func expectTunnel(t *testing.T, c *client, method, name, state, address string) {
	t.Helper()
	status, body := c.do(method, "/api/instances/"+name+"/playit", nil)
	if got, _ := body["address"].(string); status != http.StatusOK || body["state"] != state || got != address {
		t.Errorf("%s %s: got %d %v, want %s %s", method, name, status, body, state, address)
	}
}

const firstAddress = "tunel-1.gl.joinmc.link"

func TestPlayitTunnelOfAServer(t *testing.T) {
	_, c, remote := withPlayit(t)
	expectTunnel(t, c, "GET", "mia", "none", "")
	expectTunnel(t, c, "POST", "mia", "ready", firstAddress)
	expectTunnel(t, c, "POST", "mia", "ready", firstAddress)
	if got := remote.List(); len(got) != 1 || got[0].Port != 25565 || got[0].Agent != playitapitest.Agent {
		t.Fatalf("apretar dos veces no crea dos: %+v", got)
	}
	if _, body := c.do("GET", "/api/instances/mia", nil); body["tunnelAddress"] != firstAddress {
		t.Errorf("got %v", body["tunnelAddress"])
	}
	// el dominio propio ya no necesita que se pegue la direccion
	if status, body := c.do("PATCH", "/api/instances/mia/settings", map[string]any{"tunnel": "playit", "domain": "mc.ejemplo.com"}); status != http.StatusOK || body["domainReady"] != true {
		t.Errorf("got %d %v", status, body)
	}

	movePort(t, "mia", 25570)
	expectTunnel(t, c, "GET", "mia", "port", firstAddress)
	expectTunnel(t, c, "POST", "mia", "ready", firstAddress)
	if got := remote.List(); len(got) != 1 || got[0].Port != 25570 {
		t.Errorf("got %+v", got)
	}

	remote.Tunnels[0].Enabled = false
	expectTunnel(t, c, "GET", "mia", "disabled", firstAddress)
	expectTunnel(t, c, "POST", "mia", "ready", firstAddress)

	remote.Tunnels[0].Reasons = []string{"AgentOverLimit"}
	expectTunnel(t, c, "GET", "mia", "limit", firstAddress)
	if _, body := c.do("POST", "/api/instances/mia/playit", nil); errorCode(body) != codePlayitNothing {
		t.Errorf("got %v", body)
	}

	remote.Tunnels = nil
	expectTunnel(t, c, "GET", "mia", "none", "")
	if meta, err := instance.LoadMeta(instance.Dir("mia")); err != nil || meta.TunnelAddress != "" || meta.PlayitTunnel != "" {
		t.Errorf("el tunel ya no existe: %+v (%v)", meta, err)
	}
	remote.Refuse = "AccountTunnelLimitReached"
	if status, body := c.do("POST", "/api/instances/mia/playit", nil); status != http.StatusConflict || errorCode(body) != playitapi.CodeLimit {
		t.Errorf("got %d %v", status, body)
	}
}

func TestServersThatShareATunnel(t *testing.T) {
	_, c, remote := withPlayit(t)
	playitServer(t, c, "otra", 25565)
	expectTunnel(t, c, "POST", "mia", "ready", firstAddress)
	expectTunnel(t, c, "GET", "otra", "ready", firstAddress)

	// arreglarlo para una dejaria sin tunel a la otra
	movePort(t, "otra", 25570)
	expectTunnel(t, c, "GET", "otra", "none", "")
	expectTunnel(t, c, "POST", "otra", "ready", "tunel-2.gl.joinmc.link")
	if got := remote.List(); got[0].Port != 25565 || got[1].Port != 25570 {
		t.Errorf("got %+v", got)
	}
}

func TestPlayitAgentManagedOnTheWeb(t *testing.T) {
	_, c, remote := withPlayit(t)
	remote.WebOnly = true
	remote.Add(playitapitest.Tunnel{ID: "ajeno", Type: "minecraft-java", PortType: "tcp", Agent: "otra-pc", Port: 25565, Enabled: true})
	expectTunnel(t, c, "GET", "mia", "none", "")
	if status, body := c.do("POST", "/api/instances/mia/playit", nil); status != http.StatusOK || body["webOnly"] != true || remote.Called("/v1/tunnels/create") != 0 {
		t.Errorf("no se intenta lo que no deja: %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/instances/mia/playit/voice", map[string]any{"port": 24454}); status != http.StatusConflict || errorCode(body) != codePlayitNotFound {
		t.Errorf("got %d %v", status, body)
	}
	remote.Add(playitapitest.Tunnel{ID: "voz", Type: "simple-voice-chat", PortType: "udp", Agent: playitapitest.Agent, Port: 24454, Enabled: true})
	if status, body := c.do("POST", "/api/instances/mia/playit/voice", map[string]any{"port": 24454}); status != http.StatusOK || body["address"] != "voz.gl.at.ply.gg:41203" {
		t.Errorf("got %d %v", status, body)
	}
	// lo crean en la pagina y el panel lo encuentra
	remote.Add(playitapitest.Tunnel{ID: "tunel-1", Type: "minecraft-java", PortType: "tcp", Agent: playitapitest.Agent, Port: 25565, Enabled: true})
	expectTunnel(t, c, "GET", "mia", "ready", firstAddress)
	_, body := c.do("GET", "/api/tunnels/playit/list", nil)
	if tunnels := body["tunnels"].([]any); len(tunnels) != 2 || tunnels[1].(map[string]any)["server"] != "mia" {
		t.Errorf("got %v", body)
	}
}

func TestPlayitVoiceTunnel(t *testing.T) {
	_, c, remote := withPlayit(t)
	for range 2 {
		status, body := c.do("POST", "/api/instances/mia/playit/voice", map[string]any{"port": 24454})
		if status != http.StatusOK || body["address"] != "tunel-1.gl.at.ply.gg:41203" {
			t.Fatalf("got %d %v", status, body)
		}
	}
	if got := remote.List(); len(got) != 1 || got[0].PortType != "udp" || got[0].Port != 24454 {
		t.Errorf("got %+v", got)
	}
	// el de la voz no sirve para entrar al juego aunque comparta el puerto
	movePort(t, "mia", 24454)
	expectTunnel(t, c, "GET", "mia", "none", "")
	if status, _ := c.do("POST", "/api/instances/mia/playit/voice", map[string]any{"port": 0}); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}

func TestPlayitAccess(t *testing.T) {
	panel, c, remote := withPlayit(t)
	ana := c.user("ana", map[string]any{"mia": c.role("Copias", permBackups)})
	for _, method := range []string{"GET", "POST"} {
		if status, _ := ana.do(method, "/api/instances/mia/playit", nil); status != http.StatusForbidden {
			t.Errorf("%s: got %d", method, status)
		}
	}
	if status, _ := ana.do("GET", "/api/tunnels/playit/list", nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
	response, err := c.http.Get(c.base + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if data, _ := io.ReadAll(response.Body); strings.Contains(string(data), playitapitest.Key) || !strings.Contains(string(data), `"playitLinked":true`) {
		t.Errorf("la clave no sale del panel: %s", data)
	}

	c.do("PATCH", "/api/instances/mia/settings", map[string]any{"tunnel": "none"})
	expectTunnel(t, c, "GET", "mia", "unset", "")
	if _, body := c.do("POST", "/api/instances/mia/playit", nil); errorCode(body) != codePlayitNotUsed {
		t.Errorf("got %v", body)
	}

	calls := len(remote.Calls)
	panel.ops.playitSecret = func() string { return "" }
	c.do("PATCH", "/api/instances/mia/settings", map[string]any{"tunnel": "playit"})
	expectTunnel(t, c, "GET", "mia", "unset", "")
	if _, body := c.do("POST", "/api/instances/mia/playit", nil); errorCode(body) != playitapi.CodeUnlinked || len(remote.Calls) != calls {
		t.Errorf("got %v", body)
	}
}
