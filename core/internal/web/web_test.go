package web

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/playit"
	"minecraft-manager/internal/selfupdate"
	"minecraft-manager/internal/service"
	"minecraft-manager/internal/skins"
	"minecraft-manager/internal/supervisor"
)

type fakeServers struct {
	logs     func(commands []string) []supervisor.Line
	mu       sync.Mutex
	states   map[string]supervisor.State
	commands []string
	players  map[string][]string
	startErr error
	tunnels  map[string]string
	notes    []string
	crash    *supervisor.Crash
	notices  chan supervisor.Notice
}

func newFakeServers() *fakeServers {
	return &fakeServers{states: map[string]supervisor.State{}, notices: make(chan supervisor.Notice, 16)}
}

func (f *fakeServers) Start(name string, _ supervisor.StartOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.states[name] = supervisor.StateRunning
	return nil
}

func (f *fakeServers) Stop(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.states[name] != supervisor.StateRunning {
		return i18n.NewError(supervisor.CodeNotRunning, i18n.Params{"name": name})
	}
	f.states[name] = supervisor.StateStopped
	return nil
}

func (f *fakeServers) Restart(name string, opts supervisor.StartOptions) error {
	return f.Start(name, opts)
}

func (f *fakeServers) Send(name, command string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, name+": "+command)
	return nil
}

func (f *fakeServers) Status(name string) supervisor.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := f.states[name]
	if state == "" {
		state = supervisor.StateStopped
	}
	return supervisor.Status{Name: name, State: state, Players: f.players[name], Crash: f.crash, Tunnel: supervisor.TunnelStatus{Address: f.tunnels[name]}}
}

func (f *fakeServers) Logs(name string, after uint64) []supervisor.Line {
	lines := []supervisor.Line{{Seq: 1, Text: "uno"}, {Seq: 2, Text: "dos"}}
	if f.logs != nil {
		f.mu.Lock()
		lines = append(lines, f.logs(f.commands)...)
		f.mu.Unlock()
	}
	var result []supervisor.Line
	for _, line := range lines {
		if line.Seq > after {
			result = append(result, line)
		}
	}
	return result
}

func (f *fakeServers) Events(name string) []supervisor.Event {
	return []supervisor.Event{{Instance: name, Code: supervisor.CodeStopped}}
}

func (f *fakeServers) Statuses() []supervisor.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	statuses := []supervisor.Status{}
	for name, state := range f.states {
		statuses = append(statuses, supervisor.Status{Name: name, State: state, Players: f.players[name], Tunnel: supervisor.TunnelStatus{Address: f.tunnels[name]}})
	}
	return statuses
}

func (f *fakeServers) Subscribe() (<-chan supervisor.Notice, func()) {
	return f.notices, func() {}
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func setup(t *testing.T) (*Server, *fakeServers, *client) {
	t.Helper()
	t.Chdir(t.TempDir())

	fake := newFakeServers()
	cfg := &config.Config{
		JavaPath: "java", JarName: "server.jar", RAMGB: 4,
		PlayitPath: filepath.Join(t.TempDir(), "playit.exe"), NgrokPath: filepath.Join(t.TempDir(), "ngrok.exe"),
	}
	panel, err := NewServer(config.NewStore(cfg, ""), "v-test", fake, filepath.Join(t.TempDir(), "panel_users.json"))
	if err != nil {
		t.Fatal(err)
	}
	panel.saveTimeout = 50 * time.Millisecond
	panel.ops = operations{
		install: func(dir string, req service.InstallRequest, _ string) (*instance.InstanceMeta, error) {
			if req.LoaderType == "falla" {
				return nil, i18n.NewError("loader.unknown", i18n.Params{"loader": req.LoaderType})
			}
			return &instance.InstanceMeta{LoaderType: req.LoaderType}, os.WriteFile(filepath.Join(dir, "server.jar"), nil, 0644)
		},
		resolveJava: func(java.Requirement, string) (string, error) { return "runtimes/jdk-21/bin/java", nil },
		mcVersions: func(string) (downloader.MCVersionList, error) {
			return downloader.MCVersionList{Stable: []string{"1.21.1"}, Known: []string{"1.21.1"}}, nil
		},
		loaderVersions: func(string, string) (downloader.LoaderVersionList, error) {
			return downloader.LoaderVersionList{Latest: "2", Stable: "1"}, nil
		},
		arclightBases: func(string) ([]string, error) { return []string{"neoforge"}, nil },
		arclightVersions: func(string, base string) (downloader.LoaderVersionList, error) {
			return downloader.LoaderVersionList{Latest: base + "-2"}, nil
		},
		playitStatus: func(*config.Config) playit.Status {
			return playit.Status{Installed: true, Running: true, ClaimURL: "https://playit.gg/claim/abc", Tunnels: -1}
		},
		// la de verdad manejaria la cuenta de quien corre los tests
		playitSecret:      func() string { return "" },
		canUpdate:         func(*selfupdate.Release) bool { return true },
		downloadUpdate:    func(*selfupdate.Release) (string, error) { return "nuevo", nil },
		installUpdate:     func(string) (string, error) { return "viejo", nil },
		downloadPlayit:    func(path string) error { return os.WriteFile(path, []byte("playit"), 0755) },
		downloadNgrok:     func(string) error { return errors.New("sin internet") },
		installBackupTool: func(string) error { return nil },
		portBusy:          func(int) bool { return false },
		playerHead: func(_, name string) ([]byte, error) {
			if name != "Steve" {
				return nil, skins.ErrNoHead
			}
			return []byte("cara"), nil
		},
		playerName: func(string) (string, error) { return "Steve", nil },
		gameNames:  func(string) map[string]string { return map[string]string{"block.minecraft.dirt": "Tierra"} },
		backups:    func(store backup.Store) backups { return newFakeBackups(store) },
		latestRelease: func() (*selfupdate.Release, error) {
			return &selfupdate.Release{Tag: "v9.0.0", URL: "https://github.com/x/y/releases/tag/v9.0.0"}, nil
		},
	}

	httpServer := httptest.NewServer(panel)
	t.Cleanup(httpServer.Close)
	jar, _ := cookiejar.New(nil)
	return panel, fake, &client{t: t, base: httpServer.URL, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	return c.doFrom("", method, path, body)
}

func (c *client) doFrom(ip, method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = strings.NewReader(string(data))
	}
	req, _ := http.NewRequest(method, c.base+path, reader)
	req.Header.Set("X-Requested-With", "msm")
	req.Header.Set("Content-Type", "application/json")
	if ip != "" {
		req.Header.Set(forwardedFor, ip)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	if decoded == nil {
		decoded = map[string]any{"raw": string(raw)}
	}
	return resp.StatusCode, decoded
}

func errorCode(body map[string]any) string {
	if e, ok := body["error"].(map[string]any); ok {
		code, _ := e["code"].(string)
		return code
	}
	return ""
}

func (c *client) loginAsAdmin(panel *Server) {
	c.t.Helper()
	if status, body := c.do("POST", "/api/setup", map[string]any{"token": panel.SetupToken(), "username": "admin", "password": "una-clave-larga"}); status != http.StatusCreated {
		c.t.Fatalf("setup: %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/login", map[string]any{"username": "admin", "password": "una-clave-larga"}); status != http.StatusOK {
		c.t.Fatalf("login: %d %v", status, body)
	}
}

func TestEveryWebCodeIsTranslated(t *testing.T) {
	extra := []string{
		"loader_version.unavailable", "settings.java_empty", "settings.global_ram_invalid",
		"settings.language_invalid", "settings.save_failed", "settings.backups_path_inside", "settings.domain_invalid", "settings.domain_missing", "tool.unknown", "tool.download_failed",
	}
	for _, code := range append(webCodes, extra...) {
		if !i18n.Has(code) {
			t.Errorf("falta la traduccion de %q", code)
		}
	}
}

func TestSetupNeedsTheConsoleToken(t *testing.T) {
	panel, _, c := setup(t)

	_, body := c.do("GET", "/api/setup", nil)
	if body["needsSetup"] != true {
		t.Fatalf("got %v", body)
	}

	status, body := c.do("POST", "/api/setup", map[string]any{"token": "adivinado", "username": "admin", "password": "una-clave-larga"})
	if status != http.StatusForbidden || errorCode(body) != codeSetupTokenInvalid {
		t.Errorf("got %d %v", status, body)
	}
	status, body = c.do("POST", "/api/setup", map[string]any{"token": panel.SetupToken(), "username": "admin", "password": "corta"})
	if errorCode(body) != codePasswordWeak {
		t.Errorf("got %d %v", status, body)
	}

	token := panel.SetupToken()
	if status, _ := c.do("POST", "/api/setup", map[string]any{"token": token, "username": "admin", "password": "una-clave-larga"}); status != http.StatusCreated {
		t.Fatalf("got %d", status)
	}
	if panel.SetupToken() != "" {
		t.Error("el codigo deberia ser de un solo uso")
	}
	status, body = c.do("POST", "/api/setup", map[string]any{"token": token, "username": "otro", "password": "una-clave-larga"})
	if status != http.StatusConflict || errorCode(body) != codeSetupDone {
		t.Errorf("no deberia poder crear un segundo administrador: %d %v", status, body)
	}
}

func TestCredentialsPersistAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "panel_users.json")
	first, err := newAuth(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.setup(first.SetupToken(), "admin", "una-clave-larga"); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "una-clave-larga") {
		t.Fatal("la contraseña no deberia guardarse en texto plano")
	}

	second, err := newAuth(path)
	if err != nil {
		t.Fatal(err)
	}
	if second.needsSetup() || second.SetupToken() != "" {
		t.Error("despues de reiniciar ya no deberia pedir setup")
	}
	if _, _, err := second.login(httptest.NewRequest("POST", "/", nil), loginRequest{Username: "admin", Password: "una-clave-larga", Remember: false}); err != nil {
		t.Errorf("deberia poder entrar despues de reiniciar: %v", err)
	}
}

func TestLoginRequiredAndLockout(t *testing.T) {
	panel, _, c := setup(t)

	if status, body := c.do("GET", "/api/instances", nil); status != http.StatusUnauthorized || errorCode(body) != codeAuthRequired {
		t.Fatalf("sin sesion deberia pedir login: %d %v", status, body)
	}

	token := panel.SetupToken()
	c.do("POST", "/api/setup", map[string]any{"token": token, "username": "admin", "password": "una-clave-larga"})

	for i := 0; i < maxLoginFailures; i++ {
		if status, _ := c.do("POST", "/api/login", map[string]any{"username": "admin", "password": "mala"}); status != http.StatusUnauthorized {
			t.Fatalf("intento %d: got %d", i, status)
		}
	}
	status, body := c.do("POST", "/api/login", map[string]any{"username": "admin", "password": "una-clave-larga"})
	if status != http.StatusTooManyRequests || errorCode(body) != codeTooManyAttempts {
		t.Fatalf("despues de %d fallos deberia bloquear aunque la clave sea correcta: %d %v", maxLoginFailures, status, body)
	}

	panel.auth.mu.Lock()
	panel.auth.now = func() time.Time { return time.Now().Add(loginFailuresWindow + time.Minute) }
	panel.auth.mu.Unlock()
	if status, _ := c.do("POST", "/api/login", map[string]any{"username": "admin", "password": "una-clave-larga"}); status != http.StatusOK {
		t.Fatalf("despues del bloqueo deberia poder entrar: %d", status)
	}
	if status, body := c.do("GET", "/api/me", nil); status != http.StatusOK || body["username"] != "admin" {
		t.Errorf("got %d %v", status, body)
	}

	c.do("POST", "/api/logout", nil)
	if status, _ := c.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("despues de salir la sesion no deberia servir: %d", status)
	}
}

func TestSessionCookieIsLockedDown(t *testing.T) {
	panel, _, _ := setup(t)
	if err := panel.auth.setup(panel.SetupToken(), "admin", "una-clave-larga"); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"admin","password":"una-clave-larga"}`))
	req.Header.Set("X-Requested-With", "msm")
	recorder := httptest.NewRecorder()
	panel.ServeHTTP(recorder, req)

	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %v", cookies)
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 0 {
		t.Errorf("got %+v", cookie)
	}
}

func TestMutationsNeedToComeFromThePanel(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	req, _ := http.NewRequest("POST", c.base+"/api/instances", strings.NewReader(`{"name":"x"}`))
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("sin X-Requested-With deberia rechazar: %d", resp.StatusCode)
	}

	req, _ = http.NewRequest("POST", c.base+"/api/instances", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("X-Requested-With", "msm")
	req.Header.Set("Origin", "https://otro-sitio.example")
	resp, err = c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("con Origin de otro sitio deberia rechazar: %d", resp.StatusCode)
	}

	if _, err := os.Stat(instance.Dir("x")); err == nil {
		t.Error("no deberia haber creado nada")
	}
}

func TestInstanceLifecycle(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)

	status, body := c.do("POST", "/api/instances", map[string]any{"name": "mi_server", "ramGB": 6, "tunnel": "none"})
	if status != http.StatusCreated || body["effectiveRamGB"].(float64) != 6 || body["installed"] != false {
		t.Fatalf("got %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/instances", map[string]any{"name": "mi_server"}); status != http.StatusConflict || errorCode(body) != "instance.exists" {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/instances", map[string]any{"name": "../fuera"}); status != http.StatusBadRequest || errorCode(body) != "instance.name_invalid" {
		t.Errorf("got %d %v", status, body)
	}

	status, body = c.do("POST", "/api/instances/mi_server/install", map[string]any{"loaderType": "paper"})
	if status != http.StatusAccepted || body["state"] != "running" {
		t.Fatalf("got %d %v", status, body)
	}
	jobID := body["id"].(string)
	waitJob(t, c, jobID, "succeeded")

	_, defaults := c.do("GET", "/api/instances/mi_server/properties/defaults", nil)
	defaults["port"] = 25570
	if status, body := c.do("POST", "/api/instances/mi_server/properties", defaults); status != http.StatusOK || body["propertiesReady"] != true {
		t.Fatalf("got %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/instances/mi_server/eula", map[string]any{"accepted": false}); errorCode(body) != codeEULARequired {
		t.Errorf("got %d %v", status, body)
	}
	_, body = c.do("POST", "/api/instances/mi_server/eula", map[string]any{"accepted": true})
	if body["eulaAccepted"] != true || body["installed"] != true || body["port"].(float64) != 25570 {
		t.Fatalf("got %v", body)
	}

	if status, _ := c.do("POST", "/api/instances/mi_server/start", nil); status != http.StatusAccepted {
		t.Fatalf("got %d", status)
	}
	if status, body := c.do("PATCH", "/api/instances/mi_server/settings", map[string]any{"ramGB": 8}); status != http.StatusConflict || errorCode(body) != codeInstanceBusy {
		t.Errorf("no deberia tocar los archivos con el servidor corriendo: %d %v", status, body)
	}
	if status, _ := c.do("POST", "/api/instances/mi_server/command", map[string]any{"command": "say hola"}); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	if len(fake.commands) != 1 || fake.commands[0] != "mi_server: say hola" {
		t.Errorf("got %v", fake.commands)
	}
	if status, body := c.do("DELETE", "/api/instances/mi_server", map[string]any{"confirm": "mi_server"}); status != http.StatusConflict {
		t.Errorf("no deberia borrar una instancia corriendo: %d %v", status, body)
	}
	if status, _ := c.do("POST", "/api/instances/mi_server/stop", nil); status != http.StatusAccepted {
		t.Errorf("got %d", status)
	}

	if status, body := c.do("PATCH", "/api/instances/mi_server/settings", map[string]any{"ramGB": 8, "tunnel": "ngrok"}); status != http.StatusOK || body["ramGB"].(float64) != 8 || body["tunnel"] != "ngrok" {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("PATCH", "/api/instances/mi_server/settings", map[string]any{"ramGB": 8, "nuevo": 1}); status != http.StatusBadRequest || errorCode(body) != codeBadRequest {
		t.Errorf("un campo desconocido deberia rechazarse: %d %v", status, body)
	}

	if status, body := c.do("DELETE", "/api/instances/mi_server", map[string]any{"confirm": "otro"}); errorCode(body) != codeConfirmMismatch {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("DELETE", "/api/instances/mi_server", map[string]any{"confirm": "mi_server"}); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	if status, _ := c.do("GET", "/api/instances/mi_server", nil); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}
}

func waitJob(t *testing.T, c *client, id, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, body := c.do("GET", "/api/jobs/"+id, nil)
		if body["state"] == want {
			return body
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("la tarea %s no llego a %s", id, want)
	return nil
}

func TestFailedJobKeepsTranslatedError(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	_, body := c.do("POST", "/api/instances/mi_server/install?lang=en", map[string]any{"loaderType": "falla"})
	job := waitJob(t, c, body["id"].(string), "failed")
	jobError := job["error"].(map[string]any)
	if jobError["code"] != "loader.unknown" || jobError["message"] != "Unknown loader type: falla." {
		t.Errorf("got %v", jobError)
	}
}

func TestRepairJavaSavesTheRuntime(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	_, body := c.do("POST", "/api/instances/mi_server/java/repair", nil)
	waitJob(t, c, body["id"].(string), "succeeded")
	_, body = c.do("GET", "/api/instances/mi_server", nil)
	if body["javaPath"] != "runtimes/jdk-21/bin/java" {
		t.Errorf("got %v", body["javaPath"])
	}
}

func TestSupervisorErrorsAreTranslated(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mi_server"})

	fake.startErr = i18n.NewError(supervisor.CodePortInUse, i18n.Params{"port": 25565, "other": "otro"})
	status, body := c.do("POST", "/api/instances/mi_server/start?lang=en", nil)
	apiErr := body["error"].(map[string]any)
	if status != http.StatusConflict || apiErr["message"] != "Port 25565 is already used by 'otro'." {
		t.Errorf("got %d %v", status, body)
	}

	fake.startErr = errors.New("algo raro")
	status, body = c.do("POST", "/api/instances/mi_server/start", nil)
	if status != http.StatusInternalServerError || errorCode(body) != codeInternal {
		t.Errorf("un error sin codigo deberia ser interno: %d %v", status, body)
	}
}

func TestLanguageFromHeader(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,es;q=0.8")
	if got := languageOf(req); got != "en" {
		t.Errorf("got %q", got)
	}
	req = httptest.NewRequest("GET", "/?lang=es", nil)
	req.Header.Set("Accept-Language", "en-US")
	if got := languageOf(req); got != "es" {
		t.Errorf("?lang= deberia ganarle al header, got %q", got)
	}
}

func TestCatalogEndpoints(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	req, _ := http.NewRequest("GET", c.base+"/api/catalog/loaders", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var loaders []map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&loaders)
	resp.Body.Close()
	if len(loaders) != len(downloader.Loaders) || loaders[0]["supports"] == "" {
		t.Errorf("got %v", loaders)
	}

	if _, body := c.do("GET", "/api/catalog/loaders/paper/mc-versions", nil); body["stable"] == nil {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("GET", "/api/catalog/loaders/bukkit/mc-versions", nil); status != http.StatusBadRequest || errorCode(body) != "loader.unknown" {
		t.Errorf("got %d %v", status, body)
	}
	if _, body := c.do("GET", "/api/catalog/loaders/fabric/mc-versions/1.21.1/versions", nil); body["default"] != "1" {
		t.Errorf("deberia ofrecer la estable por defecto: %v", body)
	}
	if _, body := c.do("GET", "/api/catalog/loaders/arclight/mc-versions/1.21.1/versions?base=neoforge", nil); body["latest"] != "neoforge-2" {
		t.Errorf("got %v", body)
	}
}

func TestStreamSendsEventsAndLines(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)

	req, _ := http.NewRequest("GET", c.base+"/api/stream?instance=mi_server&lang=en", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %s", resp.Header.Get("Content-Type"))
	}

	reader := bufio.NewReader(resp.Body)
	// espera el comentario inicial para saber que ya esta suscrito
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	fake.notices <- supervisor.Notice{Instance: "otro", Line: &supervisor.Line{Seq: 1, Text: "no deberia llegar"}}
	fake.notices <- supervisor.Notice{Instance: "mi_server", Line: &supervisor.Line{Seq: 7, Text: "hola"}}
	fake.notices <- supervisor.Notice{Instance: "mi_server", Event: &supervisor.Event{Instance: "mi_server", Code: supervisor.CodeStopped}}

	var got []string
	deadline := time.After(5 * time.Second)
	lines := make(chan string)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				close(lines)
				return
			}
			lines <- strings.TrimSpace(line)
		}
	}()
	for len(got) < 4 {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("se corto el stream: %v", got)
			}
			if line != "" {
				got = append(got, line)
			}
		case <-deadline:
			t.Fatalf("no llego todo: %v", got)
		}
	}

	joined := strings.Join(got, "\n")
	if strings.Contains(joined, "no deberia llegar") {
		t.Error("el filtro por instancia no funciono")
	}
	if !strings.Contains(joined, "event: line") || !strings.Contains(joined, `"text":"hola"`) {
		t.Errorf("got %s", joined)
	}
	if !strings.Contains(joined, "event: event") || !strings.Contains(joined, `"message":"Server stopped."`) {
		t.Errorf("got %s", joined)
	}
}

func TestGlobalSettings(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	_, body := c.do("GET", "/api/settings", nil)
	if body["ramGB"].(float64) != 4 || body["ngrokTokenSet"] != false {
		t.Fatalf("got %v", body)
	}
	if _, ok := body["ngrokAuthToken"]; ok {
		t.Error("el token nunca deberia devolverse")
	}
	if body["playit"].(map[string]any)["claimURL"] != "https://playit.gg/claim/abc" {
		t.Errorf("got %v", body["playit"])
	}

	status, body := c.do("PATCH", "/api/settings", map[string]any{"ramGB": 6, "ngrokAuthToken": " secreto ", "language": "en"})
	if status != http.StatusOK || body["ramGB"].(float64) != 6 || body["ngrokTokenSet"] != true || body["language"] != "en" {
		t.Fatalf("got %d %v", status, body)
	}
	if got := panel.store.Get(); got.NgrokAuthToken != "secreto" || got.RAMGB != 6 {
		t.Errorf("no quedo en la configuracion: %+v", got)
	}

	for code, patch := range map[string]map[string]any{
		"settings.global_ram_invalid": {"ramGB": 0},
		"settings.java_empty":         {"javaPath": "  "},
		"settings.language_invalid":   {"language": "fr"},
	} {
		if status, body := c.do("PATCH", "/api/settings", patch); status != http.StatusBadRequest || errorCode(body) != code {
			t.Errorf("%v: got %d %v", patch, status, body)
		}
	}
	if panel.store.Get().RAMGB != 6 {
		t.Error("un cambio invalido no deberia tocar nada")
	}

	c.do("PATCH", "/api/settings", map[string]any{"ngrokAuthToken": ""})
	if panel.store.Get().NgrokAuthToken != "" {
		t.Error("vacio deberia borrar el token")
	}
}

func TestDownloadTools(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	_, body := c.do("POST", "/api/tools/playit/download", nil)
	waitJob(t, c, body["id"].(string), "succeeded")
	if !fileExists(panel.store.Get().PlayitPath) {
		t.Error("deberia haber quedado playit donde dice config.json")
	}

	_, body = c.do("POST", "/api/tools/ngrok/download?lang=en", nil)
	job := waitJob(t, c, body["id"].(string), "failed")
	if job["error"].(map[string]any)["code"] != "tool.download_failed" {
		t.Errorf("got %v", job["error"])
	}

	if status, body := c.do("POST", "/api/tools/tor/download", nil); status != http.StatusBadRequest || errorCode(body) != "tool.unknown" {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := c.do("GET", "/api/tunnels/playit", nil); status != http.StatusOK || body["running"] != true {
		t.Errorf("got %d %v", status, body)
	}
}

func jsonUnmarshal(data []byte, target any) error {
	return json.Unmarshal(data, target)
}

func (c *client) list(path string) []map[string]any {
	c.t.Helper()
	resp, err := c.http.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		c.t.Fatalf("%s: %v", path, err)
	}
	return items
}

func (f *fakeServers) Note(name, code string, _ i18n.Params) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notes = append(f.notes, name+" "+code)
}

func (f *fakeServers) setTunnel(name, address string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tunnels = map[string]string{name: address}
}
