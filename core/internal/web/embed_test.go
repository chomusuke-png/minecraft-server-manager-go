package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func TestEmbed(t *testing.T) {
	var got http.Header
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Header().Set("Set-Cookie", "msm_session=otra")
		w.Header().Set("Cache-Control", "public, max-age=60")
		if r.URL.Path == "/" {
			io.WriteString(w, "<html><head><title>x</title></head></html>")
			return
		}
		io.WriteString(w, r.URL.String())
	}))
	defer site.Close()
	where, _ := url.Parse(site.URL)

	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	dir := instance.Dir("mia")
	put := func(content string, path ...string) {
		file := filepath.Join(append([]string{dir}, path...)...)
		os.MkdirAll(filepath.Dir(file), 0755)
		os.WriteFile(file, []byte(content), 0644)
	}
	putPluginJar(t, dir, "BlueMap")
	put("accept-download: true\n", "plugins", "BlueMap", "core.conf")
	put("port: "+where.Port()+"\n", "plugins", "BlueMap", "webserver.conf")

	if status, body := c.do("GET", "/api/instances/mia/tabs", nil); status != http.StatusOK || len(body["tabs"].([]any)) != 1 {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/instances/mia/tabs/bluemap/open", nil); status != http.StatusConflict || errorCode(body) != codeIntegrationNoPage {
		t.Errorf("apagado: got %d %v", status, body)
	}
	if status, _ := c.do("GET", "/api/instances/mia/tabs/chunky", nil); status == http.StatusOK {
		t.Error("chunky no tiene pestaña")
	}
	fake.setState("mia", supervisor.StateRunning)
	_, body := c.do("POST", "/api/instances/mia/tabs/bluemap/open", nil)
	address, _ := body["url"].(string)
	if _, again := c.do("POST", "/api/instances/mia/tabs/bluemap/open", nil); address == "" || again["url"] != address {
		t.Fatalf("got %q y %v", address, again)
	}

	// sin cookie, como lo pide un marco aislado
	fetch := func(path string) (*httptest.ResponseRecorder, string) {
		request := httptest.NewRequest("GET", path, nil)
		request.Header.Set("Cookie", "msm_session=secreta")
		request.Header.Set("Authorization", "secreta")
		answer := httptest.NewRecorder()
		panel.ServeHTTP(answer, request)
		return answer, answer.Body.String()
	}
	answer, text := fetch(address)
	header := answer.Header()
	if answer.Code != http.StatusOK || !strings.Contains(text, "localStorage") || !strings.Contains(text, "<title>x</title>") {
		t.Errorf("got %d %q", answer.Code, text)
	}
	if policy := header.Get("Content-Security-Policy"); !strings.HasPrefix(policy, "sandbox allow-scripts;") || strings.Contains(policy, "same-origin") {
		t.Errorf("tiene que quedar aislada: %q", policy)
	}
	if header.Get("Set-Cookie") != "" || header.Get("X-Frame-Options") != "" || header.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("got %v", header)
	}
	if got.Get("Cookie") != "" || got.Get("Authorization") != "" {
		t.Errorf("le llego la sesion: %v", got)
	}
	if answer, text := fetch(address + "maps/world/a.json?v=1"); text != "/maps/world/a.json?v=1" || answer.Header().Get("Cache-Control") != "private, max-age=60" {
		t.Errorf("got %q %v", text, answer.Header())
	}

	if answer, _ := fetch("/embed/inventada/"); answer.Code != http.StatusNotFound {
		t.Errorf("got %d", answer.Code)
	}
	// quien solo puede ver los jugadores ve el mapa, pero no lo maneja
	role := c.role("mirar", permStats)
	viewer := c.user("ana", map[string]any{"mia": role})
	_, body = viewer.do("POST", "/api/instances/mia/tabs/bluemap/open", nil)
	seen, _ := body["url"].(string)
	if answer, _ := fetch(seen); seen == "" || seen == address || answer.Code != http.StatusOK {
		t.Errorf("got %q %d", seen, answer.Code)
	}
	if status, _ := viewer.do("POST", "/api/instances/mia/integrations/bluemap/pause", nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
	// y si le quitan el permiso, lo que tenia abierto deja de servir
	c.do("PATCH", "/api/roles/"+role, map[string]any{"name": "mirar", "permissions": []string{string(permStart)}})
	if answer, _ := fetch(seen); answer.Code != http.StatusNotFound {
		t.Errorf("got %d", answer.Code)
	}

	// al cerrar la sesion deja de servir
	c.do("POST", "/api/logout", nil)
	if answer, _ := fetch(address); answer.Code != http.StatusNotFound {
		t.Errorf("got %d", answer.Code)
	}
}
