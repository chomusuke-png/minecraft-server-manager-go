package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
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
	// una version anterior, con ID 100 + el del proyecto
	old bool
}

func fakeHangar(t *testing.T, panel *Server, plugins ...fakePlugin) *[]string {
	t.Helper()
	var asked []string
	var mu sync.Mutex
	mux := http.NewServeMux()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.String())
		mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	panel.hangar.API, panel.hangar.CDN = server.URL, server.URL+"/cdn/"
	// SpigotMC sin resultados responde 404
	panel.spiget.API, panel.spiget.CDN = server.URL+"/spiget", server.URL+"/spiget-cdn/"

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
			versions := []any{map[string]any{"id": p.id, "name": "1.0", "platformDependencies": map[string]any{"PAPER": []string{"1.21.1"}}, "downloads": map[string]any{"PAPER": download}, "pluginDependencies": map[string]any{"PAPER": p.needs}}}
			if p.old && r.URL.Query().Get("platformVersion") == "" {
				versions = append(versions, map[string]any{"id": 100 + p.id, "name": "0.9"})
			}
			if version := r.URL.Query().Get("platformVersion"); version != "1.21.1" && version != "" || p.snapshot && r.URL.Query().Get("channel") == "Release" {
				versions = nil
			}
			reply(w, map[string]any{"result": versions})
		})
		oldJar := pluginJar(p.name)
		oldSum := sha256.Sum256(oldJar)
		mux.HandleFunc(fmt.Sprintf("GET /cdn/%s-viejo.jar", p.name), func(w http.ResponseWriter, _ *http.Request) { w.Write(oldJar) })
		mux.HandleFunc(fmt.Sprintf("GET /projects/%d/versions/%d", p.id, 100+p.id), func(w http.ResponseWriter, _ *http.Request) {
			reply(w, map[string]any{"id": 100 + p.id, "name": "0.9", "downloads": map[string]any{"PAPER": map[string]any{
				"downloadUrl": server.URL + "/cdn/" + p.name + "-viejo.jar",
				"fileInfo":    map[string]any{"name": p.name + "-0.9.jar", "sizeBytes": len(oldJar), "sha256Hash": hex.EncodeToString(oldSum[:])},
			}}})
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
	return c.installFrom(fmt.Sprintf("/api/instances/mia/plugins/hangar/%d/install?lang=es", id))
}

func (c *client) installFrom(path string) map[string]any {
	c.t.Helper()
	status, job := c.do("POST", path, nil)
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

	_, body := c.do("GET", "/api/instances/mia/plugins/search?q=uno&page=0", nil)
	hits := body["hits"].([]any)
	if first := hits[0].(map[string]any); len(hits) != 2 || body["more"] != false || len(body["failed"].([]any)) != 0 || first["installed"] != false || first["icon"] != nil || first["url"] != "https://hangar.papermc.io/yo/Uno" {
		t.Errorf("got %v", body)
	}
	if query := strings.Join(*asked, " "); !strings.Contains(query, "platform=PAPER") || !strings.Contains(query, "version=1.21.1") || !strings.Contains(query, "query=uno") {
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

func fakeSpigot(t *testing.T, panel *Server) {
	t.Helper()
	fakeHangar(t, panel, fakePlugin{id: 1, name: "ViaVersion"})
	jar := func(name, extra string) []byte {
		var data bytes.Buffer
		writer := zip.NewWriter(&data)
		if name != "" {
			entry, _ := writer.Create("plugin.yml")
			entry.Write([]byte("name: " + name + "\n" + extra))
		}
		writer.Close()
		return data.Bytes()
	}
	jars := map[string][]byte{
		"28140": jar("LuckPerms", "depend: []\n"),
		"2":     jar("Tienda", "depend: [Vault, 'LuckPerms']\nsoftdepend: [Otro]\n"),
		"3":     jar("", ""),
		"4":     jar("../../Malo", ""),
	}
	resource := func(id int, name, kind string, extra map[string]any) map[string]any {
		all := map[string]any{"id": id, "name": name, "version": map[string]any{"id": 50}, "testedVersions": []string{"1.21"}, "file": map[string]any{"type": kind}, "downloads": 1000 - id%1000, "category": map[string]any{"id": 4}}
		maps.Copy(all, extra)
		return all
	}
	resources := []map[string]any{
		resource(28140, "LuckPerms &amp; m\u00e1s", ".jar", map[string]any{"testedVersions": []string{"1.8"}, "downloads": 9000}),
		resource(2, "Tienda", ".jar", nil),
		resource(3, "Vacio", ".jar", nil),
		resource(4, "Malo", ".jar", nil),
		resource(5, "Afuera", "external", map[string]any{"external": true}),
		resource(6, "ViaVersion", "external", map[string]any{"external": true}),
		resource(7, "Pago", ".jar", map[string]any{"premium": true}),
		resource(8, "Guion", ".sk", nil),
		resource(9, "Proxy", ".jar", map[string]any{"category": map[string]any{"id": 3}}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search/resources/{text}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("text") != "a b" {
			t.Errorf("got %q", r.PathValue("text"))
		}
		json.NewEncoder(w).Encode(resources)
	})
	mux.HandleFunc("GET /resources/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, resource := range resources {
			if fmt.Sprint(resource["id"]) == r.PathValue("id") {
				json.NewEncoder(w).Encode(resource)
			}
		}
	})
	mux.HandleFunc("GET /resources/{id}/versions", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{"id": 50, "name": "2.0", "releaseDate": 1786048680}, {"id": 40, "name": "1.0", "releaseDate": 1717934460}})
	})
	mux.HandleFunc("GET /cdn/{file}", func(w http.ResponseWriter, r *http.Request) {
		w.Write(jars[strings.TrimSuffix(r.PathValue("file"), ".jar")])
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	panel.spiget.API, panel.spiget.CDN = server.URL, server.URL+"/cdn/"
}

func TestSearchJoinsHangarAndSpigot(t *testing.T) {
	panel, c, _ := setupPlugins(t, "paper")
	fakeSpigot(t, panel)
	_, body := c.do("GET", "/api/instances/mia/plugins/search?q=a%2Fb", nil)
	var got []string
	for _, item := range body["hits"].([]any) {
		hit := item.(map[string]any)
		got = append(got, fmt.Sprintf("%s:%s:%v", hit["source"], hit["title"], hit["compatible"]))
	}
	want := "spigot:LuckPerms & m\u00e1s:false spigot:Tienda:true spigot:Vacio:true spigot:Malo:true spigot:Afuera:true hangar:ViaVersion:true"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %v\nwant %v", strings.Join(got, " "), want)
	}

	// si un sitio falla se ve lo del otro
	panel.spiget.API = "http://127.0.0.1:1"
	status, body := c.do("GET", "/api/instances/mia/plugins/search", nil)
	if status != http.StatusOK || len(body["hits"].([]any)) != 1 || body["failed"].([]any)[0] != "spigot" {
		t.Errorf("got %d %v", status, body)
	}
	panel.hangar.API = "http://127.0.0.1:1"
	if status, body := c.do("GET", "/api/instances/mia/plugins/search", nil); status != http.StatusBadGateway || errorCode(body) != codePluginSearchFailed {
		t.Errorf("got %d %v", status, body)
	}
}

func TestInstallingFromSpigot(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	fakeSpigot(t, panel)
	install := func(id int) map[string]any {
		return c.installFrom(fmt.Sprintf("/api/instances/mia/plugins/spigot/%d/install", id))
	}
	if job := install(28140); job["state"] != "succeeded" {
		t.Fatalf("got %v", job)
	}
	if job := install(28140); jobError(job) != codePluginInstalled {
		t.Errorf("got %v", job)
	}
	job := install(2)
	if jobError(job) != codePluginNeeds || job["error"].(map[string]any)["params"].(map[string]any)["needed"] != "Vault" {
		t.Errorf("got %v", job)
	}
	for id, want := range map[int]string{3: codePluginNotAPlugin, 5: codePluginExternal} {
		if job := install(id); jobError(job) != want {
			t.Errorf("%d: got %v", id, job)
		}
	}
	// el nombre sale del archivo: no puede escribir afuera de plugins/
	if job := install(4); job["state"] != "succeeded" {
		t.Errorf("got %v", job)
	}
	if got := installedFiles(dir); got != "LuckPerms.jar Malo.jar" {
		t.Errorf("got %s", got)
	}
	if status, _ := c.do("POST", "/api/instances/mia/plugins/otro/1/install", nil); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}

func TestChoosingAPluginVersion(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	fakeHangar(t, panel, fakePlugin{id: 1, name: "Uno", old: true})
	list := func(query string) []any {
		_, body := c.do("GET", "/api/instances/mia/plugins/hangar/1/versions"+query, nil)
		return body["versions"].([]any)
	}
	if got := list(""); len(got) != 1 {
		t.Errorf("sin pedir todas solo van las que sirven: %v", got)
	}
	got := list("?all=1")
	if old := got[1].(map[string]any); len(got) != 2 || old["id"] != 101.0 || old["compatible"] != false || got[0].(map[string]any)["compatible"] != true {
		t.Errorf("got %v", got)
	}

	c.installPlugin(1)
	c.do("PATCH", "/api/instances/mia/addons/plugins/Uno-1.0.jar", map[string]any{"enabled": false})
	older := func() map[string]any { return c.installFrom("/api/instances/mia/plugins/hangar/1/install?version=101") }

	fake := panel.servers.(*fakeServers)
	fake.setState("mia", supervisor.StateRunning)
	if job := older(); jobError(job) != codePluginStopFirst || installedFiles(dir) != "Uno-1.0.jar.disabled" {
		t.Errorf("con el servidor andando no deberia cambiarlo: %v %s", job, installedFiles(dir))
	}
	fake.setState("mia", supervisor.StateStopped)
	if job := older(); job["state"] != "succeeded" || installedFiles(dir) != "Uno-0.9.jar.disabled" {
		t.Errorf("deberia reemplazarlo y dejarlo desactivado: %v %s", job, installedFiles(dir))
	}

	_, body := c.do("GET", "/api/instances/mia/addons", nil)
	plugin := body["plugins"].([]any)[0].(map[string]any)
	if origin, _ := plugin["origin"].(map[string]any); plugin["title"] != "Uno" || origin["source"] != "hangar" || origin["id"] != 1.0 {
		t.Errorf("got %v", plugin)
	}
	if status, _ := c.do("POST", "/api/instances/mia/plugins/hangar/1/install?version=x", nil); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}

func TestOldSpigotVersionsAreOnlyLinked(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	fakeSpigot(t, panel)
	_, body := c.do("GET", "/api/instances/mia/plugins/spigot/28140/versions", nil)
	versions := body["versions"].([]any)
	if last, old := versions[0].(map[string]any), versions[1].(map[string]any); last["url"] != nil || old["url"] != "https://www.spigotmc.org/resources/28140/download?version=40" {
		t.Errorf("got %v", versions)
	}
	path := "/api/instances/mia/plugins/spigot/28140/install?version="
	if job := c.installFrom(path + "40"); jobError(job) != codePluginOldVersion || installedFiles(dir) != "" {
		t.Errorf("got %v", job)
	}
	c.installFrom(path + "50")
	// elegir la misma la vuelve a poner
	if job := c.installFrom(path + "50"); job["state"] != "succeeded" || installedFiles(dir) != "LuckPerms.jar" {
		t.Errorf("got %v %s", job, installedFiles(dir))
	}
}

func TestPluginFilters(t *testing.T) {
	panel, c, _ := setupPlugins(t, "paper")
	fakeSpigot(t, panel)
	titles := func(filters string) string {
		_, body := c.do("GET", "/api/instances/mia/plugins/search?q=a+b"+filters, nil)
		var got []string
		for _, item := range body["hits"].([]any) {
			got = append(got, item.(map[string]any)["title"].(string))
		}
		return strings.Join(got, " ")
	}
	cases := map[string]string{
		"&source=hangar":            "ViaVersion",
		"&source=spigot&external=0": "LuckPerms & m\u00e1s Tienda Vacio Malo",
		"&compatible=1&external=0":  "Tienda Vacio Malo ViaVersion",
	}
	for filters, want := range cases {
		if got := titles(filters); got != want {
			t.Errorf("%s: got %s, want %s", filters, got, want)
		}
	}
	panel.spiget.API = "http://127.0.0.1:1"
	if status, _ := c.do("GET", "/api/instances/mia/plugins/search?source=spigot", nil); status != http.StatusBadGateway {
		t.Errorf("si falla el unico sitio pedido es un error: %d", status)
	}
}
