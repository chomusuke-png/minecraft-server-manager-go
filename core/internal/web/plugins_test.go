package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/instance"
)

func pluginJar(name string) []byte {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	entry, _ := writer.Create("plugin.yml")
	entry.Write([]byte("main: x.Y\nname: '" + name + "' # nombre\n"))
	writer.Close()
	return data.Bytes()
}

type fakePlugin struct {
	id       int
	name     string
	external bool
	// el checksum que publica no es el del archivo
	corrupt bool
	// solo hay version de prueba
	snapshot bool
	needs    []map[string]any
}

func fakeHangar(t *testing.T, panel *Server, plugins ...fakePlugin) *[]string {
	t.Helper()
	var asked []string
	mux := http.NewServeMux()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	panel.hangar.API, panel.hangar.CDN = server.URL, server.URL+"/cdn/"

	project := func(p fakePlugin) map[string]any {
		return map[string]any{"id": p.id, "name": p.name, "namespace": map[string]any{"owner": "yo", "slug": p.name}, "avatarUrl": "https://otro.sitio/x.png"}
	}
	reply := func(w http.ResponseWriter, body any) { json.NewEncoder(w).Encode(body) }
	mux.HandleFunc("GET /projects", func(w http.ResponseWriter, _ *http.Request) {
		var all []any
		for _, p := range plugins {
			all = append(all, project(p))
		}
		reply(w, map[string]any{"result": all, "pagination": map[string]any{"count": len(all)}})
	})
	for _, p := range plugins {
		jar := pluginJar(p.name)
		sum := sha256.Sum256(jar)
		hash := hex.EncodeToString(sum[:])
		if p.corrupt {
			hash = strings.Repeat("0", 64)
		}
		mux.HandleFunc(fmt.Sprintf("GET /projects/%d", p.id), func(w http.ResponseWriter, _ *http.Request) { reply(w, project(p)) })
		mux.HandleFunc(fmt.Sprintf("GET /cdn/%s.jar", p.name), func(w http.ResponseWriter, _ *http.Request) { w.Write(jar) })
		mux.HandleFunc(fmt.Sprintf("GET /projects/%d/versions", p.id), func(w http.ResponseWriter, r *http.Request) {
			download := map[string]any{"downloadUrl": server.URL + "/cdn/" + p.name + ".jar", "fileInfo": map[string]any{"name": p.name + "-1.0.jar", "sizeBytes": len(jar), "sha256Hash": hash}}
			if p.external {
				download = map[string]any{"downloadUrl": nil, "fileInfo": nil, "externalUrl": "https://otro.sitio/x.jar"}
			}
			versions := []any{map[string]any{"name": "1.0", "downloads": map[string]any{"PAPER": download}, "pluginDependencies": map[string]any{"PAPER": p.needs}}}
			if r.URL.Query().Get("platformVersion") != "1.21.1" || p.snapshot && r.URL.Query().Get("channel") == "Release" {
				versions = nil
			}
			reply(w, map[string]any{"result": versions})
		})
	}
	return &asked
}

func setupPlugins(t *testing.T, loader string) (*Server, *client, string) {
	t.Helper()
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	dir := instance.Dir("mia")
	meta, _ := instance.LoadMeta(dir)
	meta.LoaderType, meta.MCVersion = loader, "1.21.1"
	instance.SaveMeta(dir, *meta)
	return panel, c, dir
}

func (c *client) installPlugin(id int) map[string]any {
	c.t.Helper()
	status, job := c.do("POST", fmt.Sprintf("/api/instances/mia/plugins/%d/install?lang=es", id), nil)
	if status != http.StatusAccepted {
		c.t.Fatalf("got %d %v", status, job)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, job = c.do("GET", "/api/jobs/"+job["id"].(string), nil); job["state"] != "running" {
			return job
		}
	}
	c.t.Fatal("la instalacion no termino")
	return nil
}

func jobError(job map[string]any) string {
	if body, ok := job["error"].(map[string]any); ok {
		return body["code"].(string)
	}
	return ""
}

func installedFiles(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "plugins", "*"))
	for i := range files {
		files[i] = filepath.Base(files[i])
	}
	return strings.Join(files, " ")
}

func need(id int, name string, required bool) map[string]any {
	return map[string]any{"name": name, "projectId": id, "required": required}
}

func TestInstallingAPluginBringsWhatItNeeds(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	asked := fakeHangar(t, panel,
		fakePlugin{id: 1, name: "Uno", needs: []map[string]any{need(2, "Dos", true), need(9, "Opcional", false)}},
		// se necesitan entre si
		fakePlugin{id: 2, name: "Dos", snapshot: true, needs: []map[string]any{need(1, "Uno", true)}},
	)

	_, body := c.do("GET", "/api/instances/mia/plugins/search?q=uno&offset=0", nil)
	hits := body["hits"].([]any)
	if first := hits[0].(map[string]any); len(hits) != 2 || body["total"] != 2.0 || first["installed"] != false || first["icon"] != nil || first["url"] != "https://hangar.papermc.io/yo/Uno" {
		t.Errorf("got %v", body)
	}
	if query := (*asked)[0]; !strings.Contains(query, "platform=PAPER") || !strings.Contains(query, "version=1.21.1") || !strings.Contains(query, "query=uno") {
		t.Errorf("got %s", query)
	}

	if job := c.installPlugin(1); job["state"] != "succeeded" {
		t.Fatalf("got %v", job)
	}
	if got := installedFiles(dir); got != "Dos-1.0.jar Uno-1.0.jar" {
		t.Errorf("got %s", got)
	}
	_, body = c.do("GET", "/api/instances/mia/plugins/search", nil)
	if first := body["hits"].([]any)[0].(map[string]any); first["installed"] != true {
		t.Errorf("deberia figurar instalado: %v", first)
	}
	if job := c.installPlugin(1); jobError(job) != codePluginInstalled {
		t.Errorf("got %v", job)
	}
}

func TestAPluginInstalledByHandCountsAsADependency(t *testing.T) {
	panel, c, dir := setupPlugins(t, "arclight")
	fakeHangar(t, panel, fakePlugin{id: 1, name: "Uno", needs: []map[string]any{{"name": "Vault", "projectId": nil, "required": true}}})
	if job := c.installPlugin(1); jobError(job) != codePluginDependency {
		t.Errorf("got %v", job)
	}
	os.MkdirAll(filepath.Join(dir, "plugins"), 0755)
	os.WriteFile(filepath.Join(dir, "plugins", "vault-de-spigot.jar.disabled"), pluginJar("Vault"), 0644)
	if job := c.installPlugin(1); job["state"] != "succeeded" {
		t.Errorf("got %v", job)
	}
}

func TestPluginsThatCannotBeInstalledLeaveNothingBehind(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	fakeHangar(t, panel,
		fakePlugin{id: 1, name: "Afuera", external: true},
		fakePlugin{id: 2, name: "Alterado", corrupt: true},
		fakePlugin{id: 3, name: "Pide", needs: []map[string]any{need(2, "Alterado", true)}},
	)
	for id, want := range map[int]string{1: codePluginExternal, 2: codePluginInstallFailed, 3: codePluginInstallFailed} {
		if job := c.installPlugin(id); jobError(job) != want {
			t.Errorf("%d: got %v", id, job)
		}
	}
	// de otro servidor no se baja nada aunque Hangar lo diga
	panel.hangar.CDN = "https://hangarcdn.papermc.io/"
	if job := c.installPlugin(3); jobError(job) != codePluginInstallFailed {
		t.Errorf("got %v", job)
	}
	if got := installedFiles(dir); got != "" {
		t.Errorf("quedo %s", got)
	}
}

func TestPluginSearchIsOnlyForPluginServers(t *testing.T) {
	_, c, _ := setupPlugins(t, "neoforge")
	if _, body := c.do("GET", "/api/instances/mia/addons", nil); body["pluginSearch"] != false {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("GET", "/api/instances/mia/plugins/search", nil); status != http.StatusBadRequest || errorCode(body) != codePluginsUnsupported {
		t.Errorf("got %d %v", status, body)
	}
}
