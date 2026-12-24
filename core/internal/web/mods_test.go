package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/modsites"
	"minecraft-manager/internal/supervisor"
)

func modJar(id, version, environment string) []byte {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	entry, _ := writer.Create("fabric.mod.json")
	json.NewEncoder(entry).Encode(map[string]any{"id": id, "name": "Mod " + id, "version": version, "environment": environment})
	writer.Close()
	return data.Bytes()
}

type fakeMod struct {
	// en Modrinth, el ID; en CurseForge, el numero
	id, title   string
	environment string
	needs       []string
	corrupt     bool
	// solo se baja con el navegador
	external bool
	// el ID que declara el .jar, si no es el del titulo
	modID string
}

func (m fakeMod) jar(version string) []byte {
	id := m.modID
	if id == "" {
		id = strings.ToLower(m.title)
	}
	return modJar(id, version, m.environment)
}

func serveMods(t *testing.T, mods []fakeMod, routes func(mux *http.ServeMux, base func() string)) string {
	t.Helper()
	mux := http.NewServeMux()
	var server *httptest.Server
	routes(mux, func() string { return server.URL })
	mux.HandleFunc("GET /cdn/{id}/{version}", func(w http.ResponseWriter, r *http.Request) {
		for _, mod := range mods {
			if mod.id == r.PathValue("id") {
				w.Write(mod.jar(r.PathValue("version")))
			}
		}
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func reply(w http.ResponseWriter, body any) { json.NewEncoder(w).Encode(body) }

// fakeModrinthMods tiene de cada mod la version 2 y la 1, que es la que sale con
// otra version de Minecraft
func fakeModrinthMods(t *testing.T, panel *Server, asked *string, mods ...fakeMod) {
	t.Helper()
	url := serveMods(t, mods, func(mux *http.ServeMux, base func() string) {
		mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
			*asked = r.URL.Query().Get("facets")
			hits := []any{}
			for i, mod := range mods {
				hits = append(hits, map[string]any{"project_id": mod.id, "slug": strings.ToLower(mod.title), "title": mod.title, "downloads": 1000 - i, "icon_url": "https://otro.sitio/x.png"})
			}
			reply(w, map[string]any{"hits": hits, "total_hits": len(hits)})
		})
		for _, mod := range mods {
			mux.HandleFunc("GET /project/"+mod.id, func(w http.ResponseWriter, _ *http.Request) {
				reply(w, map[string]any{"id": mod.id, "slug": strings.ToLower(mod.title), "title": mod.title})
			})
			version := func(number string) map[string]any {
				sum := sha512.Sum512(mod.jar(number))
				hash := hex.EncodeToString(sum[:])
				if mod.corrupt {
					hash = strings.Repeat("0", 128)
				}
				needs := []any{map[string]any{"project_id": "opcional", "dependency_type": "optional"}}
				for _, id := range mod.needs {
					needs = append(needs, map[string]any{"project_id": id, "dependency_type": "required"})
				}
				minecraft := "1.21.1"
				if number == "1" {
					minecraft = "1.20"
				}
				return map[string]any{
					"id": mod.id + "v" + number, "version_number": number, "version_type": "release", "date_published": "2026-01-0" + number + "T00:00:00Z",
					"game_versions": []string{minecraft}, "loaders": []string{"fabric"}, "dependencies": needs,
					"files": []any{
						map[string]any{"filename": "fuentes.jar", "url": "x"},
						map[string]any{"primary": true, "filename": mod.title + "-" + number + "+1.jar", "url": base() + "/cdn/" + mod.id + "/" + number, "hashes": map[string]any{"sha512": hash}},
					},
				}
			}
			mux.HandleFunc("GET /project/"+mod.id+"/version", func(w http.ResponseWriter, r *http.Request) {
				versions := []any{version("2")}
				if r.URL.Query().Get("game_versions") == "" {
					versions = append(versions, version("1"))
				}
				reply(w, versions)
			})
			mux.HandleFunc("GET /project/"+mod.id+"/version/{id}", func(w http.ResponseWriter, r *http.Request) {
				reply(w, version(strings.TrimPrefix(r.PathValue("id"), mod.id+"v")))
			})
		}
	})
	site := modsites.NewModrinth()
	site.API, site.CDN = url, url+"/cdn/"
	panel.modSites[siteModrinth] = site
}

func fakeCurseForge(t *testing.T, panel *Server, mods ...fakeMod) {
	t.Helper()
	url := serveMods(t, mods, func(mux *http.ServeMux, base func() string) {
		handle := func(pattern string, handler http.HandlerFunc) {
			mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("x-api-key") != "clave" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				handler(w, r)
			})
		}
		page := map[string]any{"index": 0, "resultCount": 1, "totalCount": 1}
		about := func(mod fakeMod) map[string]any {
			return map[string]any{"id": json.Number(mod.id), "name": mod.title, "slug": strings.ToLower(mod.title), "downloadCount": 5000, "allowModDistribution": !mod.external}
		}
		handle("GET /mods/search", func(w http.ResponseWriter, r *http.Request) {
			if query := r.URL.Query(); query.Get("gameVersion") != "1.21.1" || query.Get("modLoaderType") != "4" || query.Get("classId") != "6" {
				t.Errorf("got %v", query)
			}
			all := []any{}
			for _, mod := range mods {
				all = append(all, about(mod))
			}
			reply(w, map[string]any{"data": all, "pagination": page})
		})
		for _, mod := range mods {
			sum := sha1.Sum(mod.jar("9"))
			file := func(id int, tags ...string) map[string]any {
				address := any(base() + "/cdn/" + mod.id + "/9")
				if mod.external {
					address = nil
				}
				needs := []any{map[string]any{"modId": 999, "relationType": 2}}
				for _, id := range mod.needs {
					needs = append(needs, map[string]any{"modId": json.Number(id), "relationType": 3})
				}
				return map[string]any{
					"id": id, "displayName": mod.title + " 9", "fileName": mod.title + "-9.jar", "releaseType": 1, "fileDate": "2026-01-01T00:00:00Z", "downloadUrl": address,
					"hashes": []any{map[string]any{"algo": 2, "value": "md5"}, map[string]any{"algo": 1, "value": hex.EncodeToString(sum[:])}}, "gameVersions": tags, "dependencies": needs,
				}
			}
			handle("GET /mods/"+mod.id, func(w http.ResponseWriter, _ *http.Request) { reply(w, map[string]any{"data": about(mod)}) })
			handle("GET /mods/"+mod.id+"/files", func(w http.ResponseWriter, _ *http.Request) {
				// el de NeoForge no sirve, y el que no dice nada es de Forge
				reply(w, map[string]any{"data": []any{file(71, "1.21.1", "NeoForge"), file(72, "1.21.1"), file(73, "1.21.1", "Server", "Fabric")}, "pagination": page})
			})
		}
	})
	site := modsites.NewCurseForge(panel.curseForgeKey)
	site.API, site.CDN = url, []string{url + "/cdn/"}
	panel.modSites[siteCurseForge] = site
}

func modFiles(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "mods", "*"))
	for i := range files {
		files[i] = filepath.Base(files[i])
	}
	return strings.Join(files, " ")
}

func setCurseForgeKey(panel *Server, key string) {
	panel.store.Update(func(cfg *config.Config) error { cfg.CurseForgeAPIKey = key; return nil })
}

func modHits(body map[string]any) string {
	var got []string
	hits, _ := body["hits"].([]any)
	for _, item := range hits {
		hit := item.(map[string]any)
		got = append(got, fmt.Sprintf("%s:%s:%v", hit["source"], hit["title"], hit["installed"]))
	}
	return strings.Join(got, " ")
}

const modsPath = "/api/instances/mia/mods/"

func TestInstallingAModBringsWhatItNeeds(t *testing.T) {
	panel, c, dir := setupPlugins(t, "fabric")
	var facets string
	fakeModrinthMods(t, panel, &facets,
		fakeMod{id: "uno", title: "Uno", needs: []string{"dos", "tres"}},
		// se necesitan entre si
		fakeMod{id: "dos", title: "Dos", needs: []string{"uno"}},
		// su .jar se llama distinto que la pagina, y ya lo subieron a mano
		fakeMod{id: "tres", title: "Tres", modID: "biblioteca"},
	)
	os.MkdirAll(filepath.Join(dir, "mods"), 0755)
	os.WriteFile(filepath.Join(dir, "mods", "a-mano.jar"), modJar("biblioteca", "1", ""), 0644)

	_, body := c.do("GET", modsPath+"search?source=modrinth&q=uno", nil)
	if got := modHits(body); got != "modrinth:Uno:false modrinth:Dos:false modrinth:Tres:false" {
		t.Errorf("got %s %v", got, body)
	}
	if body["hits"].([]any)[0].(map[string]any)["icon"] != nil {
		t.Error("un icono de otro sitio no deberia mostrarse")
	}
	for _, want := range []string{`"categories:fabric"`, `"versions:1.21.1"`, `server_side!=unsupported`} {
		if !strings.Contains(facets, want) {
			t.Errorf("falta %s en %s", want, facets)
		}
	}

	if job := c.installFrom(modsPath + "modrinth/uno/install"); job["state"] != "succeeded" {
		t.Fatalf("got %v", job)
	}
	if got := modFiles(dir); got != "Dos-2+1.jar Uno-2+1.jar a-mano.jar" {
		t.Errorf("got %s", got)
	}
	_, body = c.do("GET", modsPath+"search?source=modrinth", nil)
	if got := modHits(body); got != "modrinth:Uno:true modrinth:Dos:true modrinth:Tres:false" {
		t.Errorf("got %s", got)
	}
	if job := c.installFrom(modsPath + "modrinth/uno/install"); jobError(job) != codeModInstalled {
		t.Errorf("got %v", job)
	}
	// se sabe recien al leer el .jar
	if job := c.installFrom(modsPath + "modrinth/tres/install"); jobError(job) != codeModInstalled {
		t.Errorf("got %v", job)
	}
}

func TestInstallingAModEnablesWhatItNeeds(t *testing.T) {
	panel, c, dir := setupPlugins(t, "fabric")
	var facets string
	fakeModrinthMods(t, panel, &facets, fakeMod{id: "uno", title: "Uno", needs: []string{"dos"}}, fakeMod{id: "dos", title: "Dos"})
	c.installFrom(modsPath + "modrinth/dos/install")
	toggle := func(file string) {
		c.do("PATCH", "/api/instances/mia/addons/mods/"+file, map[string]any{"enabled": false})
	}
	toggle("Dos-2+1.jar")
	if job := c.installFrom(modsPath + "modrinth/uno/install"); job["state"] != "succeeded" || modFiles(dir) != "Dos-2+1.jar Uno-2+1.jar" {
		t.Errorf("got %v %s", job, modFiles(dir))
	}

	// a uno desactivado se le cambia la version sin activar nada
	toggle("Dos-2+1.jar")
	toggle("Uno-2+1.jar")
	if job := c.installFrom(modsPath + "modrinth/uno/install?version=unov1"); job["state"] != "succeeded" || modFiles(dir) != "Dos-2+1.jar.disabled Uno-1+1.jar.disabled" {
		t.Errorf("got %v %s", job, modFiles(dir))
	}
}

func TestChoosingAModVersion(t *testing.T) {
	panel, c, dir := setupPlugins(t, "fabric")
	var facets string
	fakeModrinthMods(t, panel, &facets, fakeMod{id: "uno", title: "Uno"})
	c.installFrom(modsPath + "modrinth/uno/install")

	_, body := c.do("GET", modsPath+"modrinth/uno/versions?all=1", nil)
	versions := body["versions"].([]any)
	if last, old := versions[0].(map[string]any), versions[1].(map[string]any); last["installed"] != true || last["compatible"] != true || old["installed"] != false || old["compatible"] != false {
		t.Errorf("got %v", versions)
	}

	c.do("PATCH", "/api/instances/mia/addons/mods/Uno-2+1.jar", map[string]any{"enabled": false})
	older := modsPath + "modrinth/uno/install?version=unov1"
	fake := panel.servers.(*fakeServers)
	fake.setState("mia", supervisor.StateRunning)
	if job := c.installFrom(older); jobError(job) != codeModStopFirst || modFiles(dir) != "Uno-2+1.jar.disabled" {
		t.Errorf("con el servidor andando no deberia cambiarlo: %v %s", job, modFiles(dir))
	}
	fake.setState("mia", supervisor.StateStopped)
	if job := c.installFrom(older); job["state"] != "succeeded" || modFiles(dir) != "Uno-1+1.jar.disabled" {
		t.Errorf("deberia reemplazarlo y dejarlo desactivado: %v %s", job, modFiles(dir))
	}

	mod := func() map[string]any {
		_, body := c.do("GET", "/api/instances/mia/addons", nil)
		if body["modSearch"] != true {
			t.Errorf("got %v", body)
		}
		return body["mods"].([]any)[0].(map[string]any)
	}
	if got := mod(); got["title"] != "Mod uno" || got["version"] != "1" || got["origin"].(map[string]any)["version"] != "unov1" {
		t.Errorf("got %v", got)
	}
	// uno subido encima ya no es el que se bajo
	c.upload("/api/instances/mia/addons/mods", "file", "Uno-1+1.jar", string(modJar("otro", "5", "")))
	if got := mod(); got["origin"] != nil {
		t.Errorf("got %v", got)
	}
}

func TestModsThatCannotBeInstalledLeaveNothingBehind(t *testing.T) {
	panel, c, dir := setupPlugins(t, "fabric")
	var facets string
	fakeModrinthMods(t, panel, &facets,
		fakeMod{id: "alterado", title: "Alterado", corrupt: true},
		fakeMod{id: "pide", title: "Pide", needs: []string{"alterado"}},
		fakeMod{id: "cliente", title: "Cliente", environment: "client"},
		fakeMod{id: "huerfano", title: "Huerfano", needs: []string{"noexiste"}},
	)
	for id, want := range map[string]string{"alterado": codeModInstallFailed, "pide": codeModInstallFailed, "cliente": codeModClientOnly, "huerfano": codeModInstallFailed} {
		if job := c.installFrom(modsPath + "modrinth/" + id + "/install"); jobError(job) != want {
			t.Errorf("%s: got %v", id, job)
		}
	}
	// de otro servidor no se baja nada aunque Modrinth lo diga
	panel.modSites[siteModrinth].(*modsites.Modrinth).CDN = "https://cdn.modrinth.com/data/"
	if job := c.installFrom(modsPath + "modrinth/cliente/install"); jobError(job) != codeModInstallFailed {
		t.Errorf("got %v", job)
	}
	if got := modFiles(dir); got != "" {
		t.Errorf("quedo %s", got)
	}
	for _, path := range []string{"otro/uno/install", "modrinth/a%2Fb/install", "modrinth/pide/install?version=..%2Fx", "curseforge/abc/install"} {
		if status, _ := c.do("POST", modsPath+path, nil); status != http.StatusBadRequest {
			t.Errorf("%s: got %d", path, status)
		}
	}
}

func TestCurseForgeMods(t *testing.T) {
	panel, c, dir := setupPlugins(t, "fabric")
	var facets string
	fakeModrinthMods(t, panel, &facets, fakeMod{id: "uno", title: "Uno"})
	fakeCurseForge(t, panel, fakeMod{id: "10", title: "Diez", needs: []string{"11"}}, fakeMod{id: "11", title: "Once"},
		fakeMod{id: "12", title: "Afuera", external: true})
	search := func(query string) map[string]any {
		t.Helper()
		status, body := c.do("GET", modsPath+"search?source="+query, nil)
		if status != http.StatusOK {
			t.Fatalf("got %d %v", status, body)
		}
		return body
	}

	if body := search("curseforge"); body["curseforge"] != "no_key" || modHits(body) != "" {
		t.Errorf("got %v", body)
	}
	setCurseForgeKey(panel, "mala")
	if body := search("curseforge"); body["curseforge"] != "bad_key" || modHits(body) != "" {
		t.Errorf("got %v", body)
	}
	if body := search("modrinth"); body["curseforge"] != nil || modHits(body) != "modrinth:Uno:false" {
		t.Errorf("Modrinth no depende de la clave: %v", body)
	}
	setCurseForgeKey(panel, "clave")
	if body := search("curseforge"); body["curseforge"] != nil || modHits(body) != "curseforge:Diez:false curseforge:Once:false curseforge:Afuera:false" {
		t.Errorf("got %v", body)
	}
	if body := search("curseforge&q=once"); !strings.HasPrefix(modHits(body), "curseforge:Once") {
		t.Errorf("el que se llama asi va primero: %v", modHits(body))
	}

	_, body := c.do("GET", modsPath+"curseforge/10/versions", nil)
	if versions := body["versions"].([]any); len(versions) != 1 || versions[0].(map[string]any)["id"] != "73" {
		t.Errorf("solo va la de este loader: %v", versions)
	}
	if job := c.installFrom(modsPath + "curseforge/10/install"); job["state"] != "succeeded" || modFiles(dir) != "Diez-9.jar Once-9.jar" {
		t.Errorf("got %v %s", job, modFiles(dir))
	}
	if job := c.installFrom(modsPath + "curseforge/12/install"); jobError(job) != codeModExternal {
		t.Errorf("got %v", job)
	}
	if body := search("curseforge"); !strings.Contains(modHits(body), "Diez:true") {
		t.Errorf("got %v", body)
	}
	for source, want := range map[string]int{"": http.StatusBadRequest, "hangar": http.StatusBadRequest, "modrinth": http.StatusBadGateway} {
		panel.modSites[siteModrinth].(*modsites.Modrinth).API = "http://127.0.0.1:1"
		if status, _ := c.do("GET", modsPath+"search?source="+source, nil); status != want {
			t.Errorf("%q: got %d", source, status)
		}
	}
}

func TestModSearchFollowsTheLoader(t *testing.T) {
	for _, test := range []struct{ loader, mc, version, want string }{
		{"fabric", "1.21.1", "", "fabric"},
		{"quilt", "1.21.1", "", "quilt fabric"},
		{"neoforge", "1.21.1", "", "neoforge"},
		{"neoforge", "1.20.1", "", "neoforge forge"},
		{"arclight", "1.21.1", "fabric-1.0-abc", "fabric"},
		{"arclight", "1.21.1", "", ""},
		{"paper", "1.21.1", "", ""},
		{"fabric", "", "", ""},
	} {
		target, ok := modTarget(&instance.InstanceMeta{LoaderType: test.loader, MCVersion: test.mc, LoaderVersion: test.version})
		if got := strings.Join(target.Loaders, " "); got != test.want || ok != (test.want != "") {
			t.Errorf("%v: got %q %v", test, got, ok)
		}
	}
	_, c, _ := setupPlugins(t, "paper")
	if status, body := c.do("GET", modsPath+"search", nil); status != http.StatusBadRequest || errorCode(body) != codeModsUnsupported {
		t.Errorf("got %d %v", status, body)
	}
}

func TestTheCurseForgeKeyIsNeverReturned(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	_, body := c.do("PATCH", "/api/settings", map[string]any{"curseForgeKey": " secreta "})
	if data, _ := json.Marshal(body); body["curseForgeKeySet"] != true || strings.Contains(string(data), "secreta") || panel.curseForgeKey() != "secreta" {
		t.Errorf("got %v", body)
	}
	c.do("PATCH", "/api/settings", map[string]any{"curseForgeKey": ""})
	if panel.curseForgeKey() != "" {
		t.Error("vacia deberia borrarla")
	}
}
