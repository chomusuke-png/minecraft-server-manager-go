package web

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

type emptyDNS struct{}

func (emptyDNS) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("200.1.2.3")}, nil
}

func (emptyDNS) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	return "", nil, &net.DNSError{IsNotFound: true}
}

func TestOwnDomain(t *testing.T) {
	panel, servers, c := setup(t)
	c.loginAsAdmin(panel)
	internet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			w.Write([]byte("200.1.2.3"))
			return
		}
		w.Write([]byte(`{"online": true}`))
	}))
	t.Cleanup(internet.Close)
	panel.domains.IPServices, panel.domains.StatusAPI, panel.domains.Resolver = []string{internet.URL + "/ip"}, internet.URL+"/status/", emptyDNS{}

	if _, body := c.do("POST", "/api/instances", map[string]any{"name": "otra", "tunnel": "domain"}); errorCode(body) != "settings.domain_missing" {
		t.Errorf("got %v", body)
	}
	// el asistente muestra los registros antes de crearla
	if _, body := c.do("GET", "/api/catalog/domain?domain=nueva.ejemplo.com&port=25570", nil); len(body["records"].([]any)) != 2 {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("POST", "/api/catalog/domain/check?domain=nueva.ejemplo.com&port=25565", nil); body["reach"].(map[string]any)["state"] != "stopped" {
		t.Errorf("got %v", body)
	}
	for _, query := range []string{"domain=mal&port=25565", "domain=nueva.ejemplo.com&port=0", ""} {
		if status, body := c.do("GET", "/api/catalog/domain?"+query, nil); status != http.StatusBadRequest {
			t.Errorf("%s: got %d %v", query, status, body)
		}
	}
	if _, body := c.do("POST", "/api/instances", map[string]any{"name": "otra", "tunnel": "domain", "domain": "mal"}); errorCode(body) != "settings.domain_invalid" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("POST", "/api/instances", map[string]any{"name": "nueva", "tunnel": "domain", "domain": "Nueva.ejemplo.com"}); status != http.StatusCreated || body["domain"] != "nueva.ejemplo.com" {
		t.Errorf("got %d %v", status, body)
	}
	c.do("POST", "/api/instances", map[string]any{"name": "mia", "tunnel": "none"})
	os.WriteFile(filepath.Join(instance.Dir("mia"), "server.properties"), []byte("server-port=25570\n"), 0644)
	const settings, path = "/api/instances/mia/settings", "/api/instances/mia/domain"

	if _, body := c.do("GET", path, nil); errorCode(body) != "settings.domain_missing" {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("PATCH", settings, map[string]any{"tunnel": "domain"}); errorCode(body) != "settings.domain_missing" {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("PATCH", settings, map[string]any{"tunnel": "domain", "domain": "no es"}); errorCode(body) != "settings.domain_invalid" {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("PATCH", settings, map[string]any{"tunnel": "domain", "domain": "MC.Ejemplo.com"}); status != http.StatusOK || body["domain"] != "mc.ejemplo.com" || body["tunnel"] != "domain" {
		t.Fatalf("got %d %v", status, body)
	}

	_, body := c.do("GET", path, nil)
	records := body["records"].([]any)
	if len(records) != 2 || records[0].(map[string]any)["value"] != "200.1.2.3" || records[1].(map[string]any)["port"] != 25570.0 {
		t.Errorf("got %v", body)
	}
	state := func(result map[string]any, step string) any { return result[step].(map[string]any)["state"] }
	_, body = c.do("POST", path+"/check", nil)
	if state(body, "address") != "ok" || state(body, "service") != "missing" || state(body, "reach") != "stopped" {
		t.Errorf("got %v", body)
	}
	servers.setState("mia", supervisor.StateRunning)
	if _, body = c.do("POST", path+"/check", nil); state(body, "reach") != "ok" {
		t.Errorf("got %v", body)
	}
}
