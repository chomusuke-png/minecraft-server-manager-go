package web

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func (c *client) upload(path, field, filename, content string) (int, map[string]any) {
	c.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile(field, filename)
	part.Write([]byte(content))
	writer.Close()

	req, _ := http.NewRequest("POST", c.base+path, &body)
	req.Header.Set("X-Requested-With", "msm")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, decode(resp.Body)
}

func decode(reader io.Reader) map[string]any {
	raw, _ := io.ReadAll(reader)
	decoded := map[string]any{}
	if err := jsonUnmarshal(raw, &decoded); err != nil {
		decoded["raw"] = string(raw)
	}
	return decoded
}

func TestBackupsEndpoints(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	_, body := c.do("POST", "/api/instances/mi_server/backups?lang=en", nil)
	job := waitJob(t, c, body["id"].(string), "failed")
	if job["error"].(map[string]any)["code"] != "backup.no_world" {
		t.Errorf("sin mundo deberia avisar, got %v", job["error"])
	}

	world := filepath.Join(instance.Dir("mi_server"), "world", "level.dat")
	os.MkdirAll(filepath.Dir(world), 0755)
	os.WriteFile(world, []byte("original"), 0644)

	_, body = c.do("POST", "/api/instances/mi_server/backups", nil)
	waitJob(t, c, body["id"].(string), "succeeded")

	list := c.list("/api/instances/mi_server/backups")
	if len(list) != 1 {
		t.Fatalf("got %v", list)
	}
	name := list[0]["name"].(string)

	resp, err := c.http.Get(c.base + "/api/instances/mi_server/backups/" + name)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "mi_server-"+name) {
		t.Errorf("descarga: %d %v", resp.StatusCode, resp.Header)
	}

	os.WriteFile(world, []byte("roto"), 0644)
	_, body = c.do("POST", "/api/instances/mi_server/backups/"+name+"/restore", nil)
	waitJob(t, c, body["id"].(string), "succeeded")
	if got, _ := os.ReadFile(world); string(got) != "original" {
		t.Errorf("no restauro: %q", got)
	}
	if list := c.list("/api/instances/mi_server/backups"); len(list) != 2 {
		t.Errorf("deberia quedar tambien el backup de seguridad, got %v", list)
	}

	if status, body := c.do("POST", "/api/instances/mi_server/backups/..%2F..%2Fconfig.json/restore", nil); status == http.StatusAccepted {
		t.Errorf("no deberia aceptar un nombre raro: %v", body)
	}

	fake.states["mi_server"] = supervisor.StateRunning
	if status, body := c.do("POST", "/api/instances/mi_server/backups", nil); status != http.StatusConflict || errorCode(body) != codeInstanceBusy {
		t.Errorf("con el servidor corriendo no deberia respaldar: %d %v", status, body)
	}
	delete(fake.states, "mi_server")

	if status, _ := c.do("DELETE", "/api/instances/mi_server/backups/"+name, nil); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
}

func TestAddonsEndpoints(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})
	meta, _ := instance.LoadMeta(instance.Dir("mi_server"))
	meta.LoaderType = "paper"
	instance.SaveMeta(instance.Dir("mi_server"), *meta)

	_, body := c.do("GET", "/api/instances/mi_server/addons", nil)
	if kinds := body["kinds"].([]any); len(kinds) != 1 || kinds[0] != "plugins" {
		t.Fatalf("Paper solo usa plugins: %v", body)
	}

	// con el servidor andando se puede subir, se carga al reiniciar
	fake.states["mi_server"] = supervisor.StateRunning
	status, body := c.upload("/api/instances/mi_server/addons/plugins", "file", "essentials.jar", "jar")
	if status != http.StatusOK || len(body["plugins"].([]any)) != 1 {
		t.Fatalf("got %d %v", status, body)
	}
	if status, body := c.upload("/api/instances/mi_server/addons/plugins", "file", "virus.exe", "x"); status != http.StatusBadRequest || errorCode(body) != "addon.name_invalid" {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("PATCH", "/api/instances/mi_server/addons/plugins/essentials.jar", map[string]any{"enabled": false}); status != http.StatusConflict {
		t.Errorf("con el servidor andando no deberia desactivar: %d", status)
	}
	delete(fake.states, "mi_server")

	// Go ya recorta la ruta del nombre que manda el navegador: queda adentro
	c.upload("/api/instances/mi_server/addons/plugins", "file", "../afuera.jar", "x")
	if _, err := os.Stat(filepath.Join(instance.Dir("mi_server"), "afuera.jar")); err == nil {
		t.Error("no deberia escribir afuera de plugins/")
	}
	c.do("DELETE", "/api/instances/mi_server/addons/plugins/afuera.jar", nil)

	_, body = c.do("PATCH", "/api/instances/mi_server/addons/plugins/essentials.jar", map[string]any{"enabled": false})
	if plugin := body["plugins"].([]any)[0].(map[string]any); plugin["enabled"] != false {
		t.Errorf("got %v", plugin)
	}
	_, body = c.do("DELETE", "/api/instances/mi_server/addons/plugins/essentials.jar", nil)
	if len(body["plugins"].([]any)) != 0 {
		t.Errorf("got %v", body)
	}
	if status, _ := c.do("DELETE", "/api/instances/mi_server/addons/otra/x.jar", nil); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}

func TestPropertiesEndpoints(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	if status, body := c.do("GET", "/api/instances/mi_server/properties", nil); status != http.StatusConflict || errorCode(body) != "properties.missing" {
		t.Errorf("got %d %v", status, body)
	}
	os.WriteFile(filepath.Join(instance.Dir("mi_server"), "server.properties"), []byte("#comentario\nmotd=Hola\npvp=true\n"), 0644)

	list := c.list("/api/instances/mi_server/properties")
	if len(list) != 2 || list[0]["key"] != "motd" {
		t.Fatalf("got %v", list)
	}
	status, _ := c.do("PATCH", "/api/instances/mi_server/properties", map[string]any{"changes": map[string]string{"pvp": "false", "view-distance": "8"}})
	if status != http.StatusOK {
		t.Fatalf("got %d", status)
	}
	got, _ := os.ReadFile(filepath.Join(instance.Dir("mi_server"), "server.properties"))
	if string(got) != "#comentario\nmotd=Hola\npvp=false\nview-distance=8\n" {
		t.Errorf("got %q", got)
	}
	if status, body := c.do("PATCH", "/api/instances/mi_server/properties", map[string]any{"changes": map[string]string{"motd": "a\nb"}}); status != http.StatusBadRequest || errorCode(body) != "properties.value_invalid" {
		t.Errorf("got %d %v", status, body)
	}
}

func TestUpdateCheck(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	if _, body := c.do("GET", "/api/update", nil); body["newer"] != false {
		t.Errorf("una build de desarrollo no deberia avisar, got %v", body)
	}
	panel.version = "v1.8.0"
	_, body := c.do("GET", "/api/update", nil)
	if body["newer"] != true || body["latest"] != "v9.0.0" || body["url"] == "" {
		t.Errorf("got %v", body)
	}
}

func TestWatchDownloadsFiltersByFolder(t *testing.T) {
	dir := t.TempDir()
	var got []JobProgress
	stop := watchDownloads(func(p JobProgress) { got = append(got, p) }, dir)
	defer stop()

	read := func(path string) {
		reader := &httpx.ProgressReader{Reader: strings.NewReader("12345"), Total: 5, Path: path}
		io.ReadAll(reader)
	}
	read(filepath.Join(t.TempDir(), "otra.jar"))
	read(filepath.Join(dir, "server.jar"))

	if len(got) == 0 || got[len(got)-1].File != "server.jar" || got[len(got)-1].Total != 5 {
		t.Errorf("got %+v", got)
	}
	for _, p := range got {
		if p.File == "otra.jar" {
			t.Error("no deberia avisar descargas de otras carpetas")
		}
	}
}

func TestPanelRespectsTheConsoleLock(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})
	lockFile := filepath.Join(instance.Dir("mi_server"), "instance.lock")
	os.WriteFile(lockFile, []byte(fmt.Sprintf(`{"pid":%d,"owner":"cli"}`, os.Getppid())), 0644)

	if _, body := c.do("GET", "/api/instances/mi_server", nil); body["lockedBy"] != "cli" {
		t.Errorf("la vista deberia decir que la usa el menu de consola, got %v", body["lockedBy"])
	}
	for _, path := range []string{"/api/instances/mi_server/install", "/api/instances/mi_server/backups", "/api/instances/mi_server/java/repair"} {
		if status, body := c.do("POST", path+"?lang=en", map[string]any{"loaderType": "paper"}); status != http.StatusConflict || errorCode(body) != "instance.locked_cli" {
			t.Errorf("%s: got %d %v", path, status, body)
		}
	}
	if status, body := c.do("PATCH", "/api/instances/mi_server/settings", map[string]any{"ramGB": 8}); status != http.StatusConflict || errorCode(body) != "instance.locked_cli" {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("DELETE", "/api/instances/mi_server", map[string]any{"confirm": "mi_server"}); status != http.StatusConflict {
		t.Errorf("no deberia borrar una instancia en uso, got %d", status)
	}

	os.Remove(lockFile)
	_, body := c.do("POST", "/api/instances/mi_server/install", map[string]any{"loaderType": "paper"})
	waitJob(t, c, body["id"].(string), "succeeded")
	if _, err := os.Stat(lockFile); !os.IsNotExist(err) {
		t.Error("al terminar la tarea deberia soltar la instancia")
	}
}
