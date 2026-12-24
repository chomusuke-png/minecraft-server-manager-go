package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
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

	panel.modrinth.API, panel.modrinth.CDN = server.URL+"/modrinth", server.URL+"/modrinth-cdn/"
	mux.HandleFunc("GET /modrinth/search", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"hits": [], "total_hits": 0}`)) })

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

	_, body := c.do("GET", "/api/instances/mia/plugins/search?source=hangar&q=uno&page=0", nil)
	hits := body["hits"].([]any)
	if first := hits[0].(map[string]any); len(hits) != 2 || body["more"] != false || first["installed"] != false || first["icon"] != nil || first["url"] != "https://hangar.papermc.io/yo/Uno" {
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
	_, body = c.do("GET", "/api/instances/mia/plugins/search?source=hangar", nil)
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
	if !fileExists(filepath.Join(dir, "plugins", "vault-de-spigot.jar")) {
		t.Error("sin activarlo, Uno no cargaria")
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

func TestEachSiteIsSearchedOnItsOwn(t *testing.T) {
	panel, c, _ := setupPlugins(t, "paper")
	fakeSpigot(t, panel)
	search := func(source string) (int, map[string]any) {
		return c.do("GET", "/api/instances/mia/plugins/search?q=a%2Fb&source="+source, nil)
	}
	for source, want := range map[string]string{
		"hangar": "ViaVersion:true",
		"spigot": "LuckPerms & m\u00e1s:false Tienda:true Vacio:true Malo:true Afuera:true ViaVersion:true",
	} {
		_, body := search(source)
		var got []string
		for _, item := range body["hits"].([]any) {
			hit := item.(map[string]any)
			if hit["source"] != source {
				t.Errorf("%s: got %v", source, hit)
			}
			got = append(got, fmt.Sprintf("%s:%v", hit["title"], hit["compatible"]))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v, want %v", source, got, want)
		}
	}
	for _, source := range []string{"", "otro"} {
		if status, _ := search(source); status != http.StatusBadRequest {
			t.Errorf("%q: got %d", source, status)
		}
	}

	// lo que se busco hace poco no se vuelve a pedir
	panel.spiget.API = "http://127.0.0.1:1"
	if status, body := search("spigot"); status != http.StatusOK || len(body["hits"].([]any)) != 6 {
		t.Errorf("got %d %v", status, body)
	}
	// si un sitio falla los demas siguen, y el error no queda guardado
	panel.searches = pluginCache{}
	if status, body := search("spigot"); status != http.StatusBadGateway || errorCode(body) != codePluginSearchFailed {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := search("hangar"); status != http.StatusOK {
		t.Errorf("got %d", status)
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
	if old := got[1].(map[string]any); len(got) != 2 || old["id"] != "101" || old["compatible"] != false || got[0].(map[string]any)["compatible"] != true {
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
	if origin, _ := plugin["origin"].(map[string]any); plugin["title"] != "Uno" || origin["source"] != "hangar" || origin["id"] != "1" {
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

// fakeModrinth publica Uno, que necesita Dos, y Mod, que no es un plugin
func fakeModrinth(t *testing.T, panel *Server) *[]string {
	t.Helper()
	fakeSpigot(t, panel)
	var asked []string
	var mu sync.Mutex
	mux := http.NewServeMux()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	panel.modrinth.API, panel.modrinth.CDN = server.URL, server.URL+"/cdn/"
	reply := func(w http.ResponseWriter, body any) { json.NewEncoder(w).Encode(body) }

	titles := map[string]string{"AAAAuno1": "Uno [Paper]", "BBBBdos2": "Dos", "CCCCmod3": "Mod"}
	jars := map[string][]byte{"AAAAuno1": pluginJar("Uno"), "BBBBdos2": pluginJar("Dos")}
	var empty bytes.Buffer
	zip.NewWriter(&empty).Close()
	jars["CCCCmod3"] = empty.Bytes()
	version := func(project, id, name, channel string) map[string]any {
		sum := sha512.Sum512(jars[project])
		body := map[string]any{
			"id": id, "project_id": project, "version_number": name, "version_type": channel, "date_published": "2026-12-10T20:31:06.157914Z",
			"game_versions": []string{"1.21.1"},
			"files": []any{
				map[string]any{"filename": "fuentes.zip", "url": server.URL + "/cdn/x.zip", "primary": true},
				map[string]any{"filename": titles[project][:3] + "-" + name + ".jar", "url": server.URL + "/cdn/" + project, "size": len(jars[project]), "hashes": map[string]string{"sha512": hex.EncodeToString(sum[:])}},
			},
		}
		if project == "AAAAuno1" {
			body["dependencies"] = []any{
				map[string]any{"project_id": "BBBBdos2", "dependency_type": "required"},
				map[string]any{"project_id": "CCCCmod3", "dependency_type": "optional"},
			}
		}
		return body
	}
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"total_hits": 21, "hits": []any{map[string]any{
			"project_id": "AAAAuno1", "slug": "uno", "title": "Afuera", "downloads": 9999999, "icon_url": "https://otro.sitio/x.png",
		}}})
	})
	mux.HandleFunc("GET /project/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]string{"id": r.PathValue("id"), "title": titles[r.PathValue("id")]})
	})
	mux.HandleFunc("GET /projects", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, []any{map[string]string{"id": "BBBBdos2", "title": "Dos"}})
	})
	mux.HandleFunc("GET /project/{id}/version", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		reply(w, []any{version(id, "beta0002", "2.0", "beta"), version(id, "esta0001", "1.0", "release")})
	})
	mux.HandleFunc("GET /version/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, version("AAAAuno1", r.PathValue("id"), "2.0", "beta"))
	})
	mux.HandleFunc("GET /cdn/{id}", func(w http.ResponseWriter, r *http.Request) { w.Write(jars[r.PathValue("id")]) })
	return &asked
}

func TestModrinth(t *testing.T) {
	panel, c, dir := setupPlugins(t, "paper")
	asked := fakeModrinth(t, panel)

	_, body := c.do("GET", "/api/instances/mia/plugins/search?q=a+b&source=modrinth", nil)
	hits := body["hits"].([]any)
	first := hits[0].(map[string]any)
	if len(hits) != 1 || first["source"] != "modrinth" || first["id"] != "AAAAuno1" || first["icon"] != nil || first["url"] != "https://modrinth.com/plugin/uno" || body["more"] != true {
		t.Errorf("got %v", hits)
	}
	if query, _ := url.QueryUnescape((*asked)[0]); !strings.Contains(query, `"project_type:plugin"`) || !strings.Contains(query, `"versions:1.21.1"`) || !strings.Contains(query, `"categories:paper"`) {
		t.Errorf("got %s", query)
	}

	const plugin = "/api/instances/mia/plugins/modrinth/"
	_, body = c.do("GET", plugin+"AAAAuno1/versions", nil)
	versions := body["versions"].([]any)
	if beta := versions[0].(map[string]any); len(versions) != 2 || beta["channel"] != "beta" || versions[1].(map[string]any)["channel"] != nil {
		t.Errorf("got %v", versions)
	}

	// la estable, con lo que necesita
	if job := c.installFrom(plugin + "AAAAuno1/install"); job["state"] != "succeeded" || installedFiles(dir) != "Dos-1.0.jar Uno-1.0.jar" {
		t.Fatalf("got %v %s", job, installedFiles(dir))
	}
	origin := mods.Origins(dir)["uno"]
	sum := sha256.Sum256(pluginJar("Uno"))
	if origin.Source != "modrinth" || origin.ID != "AAAAuno1" || origin.Version != "esta0001" || !origin.Downloadable(hex.EncodeToString(sum[:])) {
		t.Errorf("got %+v", origin)
	}
	if job := c.installFrom(plugin + "AAAAuno1/install?version=beta0002"); job["state"] != "succeeded" || installedFiles(dir) != "Dos-1.0.jar Uno-2.0.jar" {
		t.Errorf("got %v %s", job, installedFiles(dir))
	}
	if job := c.installFrom(plugin + "CCCCmod3/install"); jobError(job) != codePluginNotAPlugin {
		t.Errorf("got %v", job)
	}
	for _, path := range []string{"..%2Fx/install", "AAAAuno1/install?version=..%2Fx"} {
		if status, _ := c.do("POST", plugin+path, nil); status != http.StatusBadRequest {
			t.Errorf("%s: got %d", path, status)
		}
	}

	// un backup lo vuelve a bajar de ahi
	addon := backup.Addon{Details: mods.Details{File: "Uno-1.0.jar", SHA256: hex.EncodeToString(sum[:])}, Origin: &origin}
	path := filepath.Join(t.TempDir(), "x.jar")
	if err := panel.fetchBackupPlugin(addon, path); err != nil || !fileExists(path) {
		t.Errorf("got %v", err)
	}
	// un archivo de otro sitio no se acepta aunque Modrinth lo diga
	panel.modrinth.CDN = "https://cdn.modrinth.com/data/"
	if err := panel.fetchBackupPlugin(addon, path); err == nil {
		t.Error("deberia fallar")
	}
}

// antes de Modrinth los ID se guardaban como numeros
func TestOldOriginsStillWork(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "msm_plugins.json"), []byte(`{"chunky": {"source": "hangar", "id": 81, "version": 7}, "tab": {"source": "modrinth", "id": "gG7VFbG0"}}`), 0644)
	origins := mods.Origins(dir)
	if origins["chunky"].ID != "81" || origins["chunky"].Version != "7" || origins["tab"].ID != "gG7VFbG0" {
		t.Errorf("got %+v", origins)
	}
}

// el titulo de la pagina puede no ser el nombre del plugin, y en un mismo sitio
// hay varios con el mismo
func TestInstalledPluginsAreFoundByOrigin(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "plugins"), 0755)
	for _, name := range []string{"voicechat", "OnePlayerSleep", "Vault"} {
		os.WriteFile(filepath.Join(dir, "plugins", name+".jar"), pluginJar(name), 0644)
	}
	mods.RememberOrigins(dir, map[string]mods.Origin{
		"voicechat":      {Source: "modrinth", ID: "9eGKb6K1"},
		"OnePlayerSleep": {Source: "spigot", ID: "31585"},
		"borrado":        {Source: "spigot", ID: "7"},
	})
	installed := readInstalled(dir)
	cases := []struct {
		source, id, title string
		want              bool
	}{
		{"modrinth", "9eGKb6K1", "Simple Voice Chat", true},
		{"spigot", "31585", "One Player Sleep", true},
		// otro plugin que se llama igual
		{"spigot", "76534", "OnePlayerSleep", false},
		// el mismo nombre en otro sitio
		{"hangar", "5260", "OnePlayerSleep", true},
		// subido a mano: no se sabe de donde salio
		{"spigot", "34315", "vault", true},
		{"spigot", "7", "borrado", false},
	}
	for _, each := range cases {
		if _, got := installed.find(each.source, each.id, each.title); got != each.want {
			t.Errorf("%+v: got %v", each, got)
		}
	}
}
