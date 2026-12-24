package web

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"minecraft-manager/internal/cloudflare/cloudflaretest"
	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/supervisor"
)

type playitDNS struct{ emptyDNS }

func (playitDNS) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	return "", []*net.SRV{{Target: "algo.gl.at.ply.gg.", Port: 32230}}, nil
}

func withCloudflare(t *testing.T) (*Server, *fakeServers, *client, *cloudflaretest.Server, *string) {
	t.Helper()
	panel, servers, c := setup(t)
	c.loginAsAdmin(panel)
	remote, ip := &cloudflaretest.Server{Zone: "ejemplo.com"}, "200.1.2.3"
	api := httptest.NewServer(remote)
	t.Cleanup(api.Close)
	internet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(ip)) }))
	t.Cleanup(internet.Close)
	panel.cloudflare.API = api.URL
	panel.domains.IPServices, panel.domains.Resolver = []string{internet.URL}, playitDNS{}
	if status, body := c.do("PATCH", "/api/settings", map[string]any{"cloudflareToken": cloudflaretest.Token}); status != http.StatusOK || body["cloudflareTokenSet"] != true {
		t.Fatalf("got %d %v", status, body)
	}
	return panel, servers, c, remote, &ip
}

func expect(t *testing.T, remote *cloudflaretest.Server, want ...string) {
	t.Helper()
	if got := remote.List(); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCloudflareToken(t *testing.T) {
	panel, _, c, _, _ := withCloudflare(t)
	if _, body := c.do("PATCH", "/api/settings", map[string]any{"cloudflareToken": "malo"}); errorCode(body) != "cloudflare.bad_token" {
		t.Errorf("got %v", body)
	}
	if panel.cloudflareToken() != cloudflaretest.Token {
		t.Error("un token malo no tiene que pisar al que servia")
	}
	if _, body := c.do("GET", "/api/cloudflare/zones", nil); body["zones"].([]any)[0] != "ejemplo.com" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("PATCH", "/api/settings", map[string]any{"cloudflareToken": ""}); status != http.StatusOK || body["cloudflareTokenSet"] != false {
		t.Errorf("got %d %v", status, body)
	}
}

func TestDomainRecordsFollowTheIP(t *testing.T) {
	panel, servers, c, remote, ip := withCloudflare(t)
	c.do("POST", "/api/instances", map[string]any{"name": "mia", "tunnel": "domain", "domain": "mc.ejemplo.com"})
	servers.setState("mia", supervisor.StateRunning)
	now := time.Now()

	// mientras nadie toque el boton, los registros los lleva la persona
	panel.dns.tick(t.Context(), now)
	expect(t, remote)

	const path = "/api/instances/mia/domain"
	state := func(body map[string]any) any { return body["cloudflare"].(map[string]any)["state"] }
	if _, body := c.do("GET", path, nil); state(body) != "missing" {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("POST", path+"/records", map[string]any{}); state(body) != "current" {
		t.Errorf("got %v", body)
	}
	expect(t, remote, "A mc.ejemplo.com 200.1.2.3 Block Machine: mia")

	*ip = "200.9.9.9"
	now = now.Add(time.Hour)
	// uno nuevo no tiene guardada la IP de antes
	again := domain.New()
	again.IPServices, again.Resolver = panel.domains.IPServices, panel.domains.Resolver
	panel.domains = again
	panel.dns.tick(t.Context(), now)
	expect(t, remote, "A mc.ejemplo.com 200.9.9.9 Block Machine: mia")
	batches := remote.Batches()
	panel.dns.tick(t.Context(), now.Add(time.Hour))
	if remote.Batches() != batches {
		t.Error("sin cambios no tiene que escribir")
	}
	if !slices.Equal(servers.notes, []string{"mia domain.updated"}) {
		t.Errorf("got %q", servers.notes)
	}

	servers.setState("mia", supervisor.StateStopped)
	c.do("DELETE", "/api/instances/mia", map[string]any{"confirm": "mia"})
	expect(t, remote)
}

func TestDomainConflictNeedsAnAdmin(t *testing.T) {
	_, _, c, remote, _ := withCloudflare(t)
	remote.Add(map[string]any{"type": "A", "name": "mc.ejemplo.com", "content": "9.9.9.9"})
	c.do("POST", "/api/instances", map[string]any{"name": "mia", "tunnel": "domain", "domain": "mc.ejemplo.com"})
	const path = "/api/instances/mia/domain/records"

	if status, body := c.do("POST", path, map[string]any{}); status != http.StatusConflict || errorCode(body) != "domain.conflict" {
		t.Errorf("got %d %v", status, body)
	}
	member := c.user("ana", map[string]any{"mia": c.role("Red", permTunnel)})
	if _, body := member.do("POST", path, map[string]any{"replace": true}); errorCode(body) != "auth.forbidden" {
		t.Errorf("got %v", body)
	}
	expect(t, remote, "A mc.ejemplo.com 9.9.9.9 <nil>")
	if status, body := c.do("POST", path, map[string]any{"replace": true}); status != http.StatusOK {
		t.Errorf("got %d %v", status, body)
	}
	expect(t, remote, "A mc.ejemplo.com 200.1.2.3 Block Machine: mia")
}

func TestDomainOverTunnels(t *testing.T) {
	panel, servers, c, remote, _ := withCloudflare(t)
	c.do("POST", "/api/instances", map[string]any{"name": "mia", "tunnel": "playit"})
	const settings = "/api/instances/mia/settings"
	if _, body := c.do("PATCH", settings, map[string]any{"tunnel": "playit", "domain": "mc.ejemplo.com", "tunnelAddress": ""}); errorCode(body) != "settings.tunnel_address_missing" {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("PATCH", settings, map[string]any{"tunnel": "playit", "domain": "mc.ejemplo.com", "tunnelAddress": "147.185.221.1:1234"}); errorCode(body) != "settings.tunnel_address_invalid" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("PATCH", settings, map[string]any{"tunnel": "playit", "domain": "mc.ejemplo.com", "tunnelAddress": "Algo.gl.joinmc.link"}); status != http.StatusOK || body["domainReady"] != true {
		t.Fatalf("got %d %v", status, body)
	}
	servers.setState("mia", supervisor.StateRunning)
	panel.dns.tick(t.Context(), time.Now())
	expect(t, remote, "SRV _minecraft._tcp.mc.ejemplo.com algo.gl.at.ply.gg:32230 Block Machine: mia")

	servers.setState("mia", supervisor.StateStopped)
	panel.dns.tick(t.Context(), time.Now())
	c.do("PATCH", settings, map[string]any{"tunnel": "ngrok", "domain": "mc.ejemplo.com"})
	expect(t, remote)
	if _, body := c.do("GET", "/api/instances/mia/domain", nil); len(body["records"].([]any)) != 0 {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("POST", "/api/instances/mia/domain/records", map[string]any{}); errorCode(body) != "domain.not_ready" {
		t.Errorf("got %v", body)
	}

	servers.setState("mia", supervisor.StateRunning)
	for _, address := range []string{"tcp://0.tcp.ngrok.io:11111", "tcp://4.tcp.ngrok.io:22222"} {
		servers.setTunnel("mia", address)
		if _, body := c.do("GET", "/api/instances/mia", nil); address == "tcp://0.tcp.ngrok.io:11111" && body["domainReady"] != false {
			t.Errorf("got %v", body)
		}
		panel.dns.tick(t.Context(), time.Now())
		expect(t, remote, "SRV _minecraft._tcp.mc.ejemplo.com "+address[len("tcp://"):]+" Block Machine: mia")
	}
	if _, body := c.do("GET", "/api/instances/mia", nil); body["domainReady"] != true {
		t.Errorf("got %v", body)
	}
}

func TestFailedUpdateIsNotedOnce(t *testing.T) {
	panel, servers, c, remote, _ := withCloudflare(t)
	c.do("POST", "/api/instances", map[string]any{"name": "mia", "tunnel": "ngrok"})
	c.do("PATCH", "/api/instances/mia/settings", map[string]any{"tunnel": "ngrok", "domain": "mc.ejemplo.com"})
	servers.setState("mia", supervisor.StateRunning)
	servers.setTunnel("mia", "tcp://0.tcp.ngrok.io:11111")
	remote.Refuse("no")
	now := time.Now()
	for i := range 3 {
		panel.dns.tick(t.Context(), now.Add(time.Duration(i)*2*time.Minute))
	}
	remote.Refuse("")
	panel.dns.tick(t.Context(), now.Add(10*time.Minute))
	if !slices.Equal(servers.notes, []string{"mia domain.update_failed", "mia domain.updated"}) {
		t.Errorf("got %q", servers.notes)
	}
}
