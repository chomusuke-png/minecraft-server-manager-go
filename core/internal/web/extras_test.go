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

func TestPropertiesThatGiveTheConsoleNeedItsPermission(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	path := filepath.Join(instance.Dir("mia"), "server.properties")
	content := "motd=Hola\nenable-rcon=true\nrcon.password=secreta\nmanagement-server-secret=otra\n"
	os.WriteFile(path, []byte(content), 0644)
	editor := c.user("editor", map[string]any{"mia": c.role("editor", permProperties)})
	operator := c.user("operador", map[string]any{"mia": c.role("operador", permProperties, permConsoleSend)})

	if got := editor.list("/api/instances/mia/properties"); len(got) != 1 || got[0]["key"] != "motd" {
		t.Errorf("no deberia ver las claves: %v", got)
	}
	if got := operator.list("/api/instances/mia/properties"); len(got) != 4 {
		t.Errorf("got %v", got)
	}
	for _, key := range []string{"enable-rcon", "rcon.password", "rcon.port", "management-server-enabled", "op-permission-level", "function-permission-level"} {
		change := map[string]any{"changes": map[string]string{"motd": "Chau", key: "1"}}
		if status, body := editor.do("PATCH", "/api/instances/mia/properties", change); status != http.StatusForbidden || errorCode(body) != codePropertyNeedsConsole {
			t.Errorf("%s: got %d %v", key, status, body)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != content {
		t.Errorf("no deberia cambiar nada: %q", got)
	}
	if status, _ := editor.do("PATCH", "/api/instances/mia/properties", map[string]any{"changes": map[string]string{"motd": "Chau"}}); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, _ := operator.do("PATCH", "/api/instances/mia/properties", map[string]any{"changes": map[string]string{"enable-rcon": "false"}}); status != http.StatusOK {
		t.Errorf("got %d", status)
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
	for _, path := range []string{"/api/instances/mi_server/install", "/api/instances/mi_server/java/repair"} {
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

func TestBulkAddons(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	for _, name := range []string{"a.jar", "b.jar", "c.jar"} {
		c.upload("/api/instances/mia/addons/mods", "file", name, "jar")
	}
	bulk := func(action string, files ...string) (int, map[string]any) {
		return c.do("POST", "/api/instances/mia/addons/mods/bulk", map[string]any{"action": action, "files": files})
	}
	state := func() string {
		_, body := c.do("GET", "/api/instances/mia/addons", nil)
		got := ""
		for _, item := range body["mods"].([]any) {
			addon := item.(map[string]any)
			got += fmt.Sprintf("%s:%v ", addon["name"], addon["enabled"])
		}
		return got
	}

	if status, body := bulk("disable", "a.jar", "b.jar"); status != http.StatusOK || state() != "a.jar:false b.jar:false c.jar:true " {
		t.Errorf("got %d %v %s", status, body, state())
	}
	bulk("enable", "a.jar")
	if got := state(); got != "a.jar:true b.jar:false c.jar:true " {
		t.Errorf("got %s", got)
	}

	fake.setState("mia", supervisor.StateRunning)
	if status, _ := bulk("delete", "a.jar"); status != http.StatusConflict {
		t.Errorf("con el servidor andando no deberia borrar: %d", status)
	}
	fake.setState("mia", supervisor.StateStopped)

	status, body := bulk("delete", "no-esta.jar", "../../server.jar", "a.jar", "b.jar")
	if status == http.StatusOK || errorCode(body) != codeAddonBulkFailed || body["error"].(map[string]any)["params"].(map[string]any)["files"] != "no-esta.jar, ../../server.jar" {
		t.Errorf("got %d %v", status, body)
	}
	if got := state(); got != "c.jar:true " {
		t.Errorf("got %s", got)
	}
	if status, _ := bulk("otra", "c.jar"); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}
