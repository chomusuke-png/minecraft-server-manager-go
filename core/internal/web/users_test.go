package web

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

const adminPassword = "una-clave-larga"

func TestMain(m *testing.M) {
	bcryptCost = bcrypt.MinCost
	os.Exit(m.Run())
}

func (c *client) another() *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: c.t, base: c.base, http: &http.Client{Jar: jar}}
}

func (c *client) login(username, password string) (int, map[string]any) {
	c.t.Helper()
	return c.do("POST", "/api/login", map[string]any{"username": username, "password": password})
}

func (c *client) user(username string, instances map[string]any) *client {
	c.t.Helper()
	if status, body := c.do("POST", "/api/users", map[string]any{"username": username, "password": "temporal-123", "instances": instances}); status != http.StatusCreated {
		c.t.Fatalf("crear %s: %d %v", username, status, body)
	}
	other := c.another()
	if status, body := other.login(username, "temporal-123"); status != http.StatusOK {
		c.t.Fatalf("login de %s: %d %v", username, status, body)
	}
	if status, body := other.do("POST", "/api/me/password", map[string]any{"current": "temporal-123", "next": "definitiva-123"}); status != http.StatusNoContent {
		c.t.Fatalf("cambio de %s: %d %v", username, status, body)
	}
	return other
}

func (c *client) role(name string, permissions ...permission) string {
	c.t.Helper()
	status, body := c.do("POST", "/api/roles", map[string]any{"name": name, "permissions": permissions})
	if status != http.StatusCreated {
		c.t.Fatalf("rol %s: %d %v", name, status, body)
	}
	return body["id"].(string)
}

func TestEveryRouteChecksItsPermission(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	c.do("POST", "/api/instances", map[string]any{"name": "ajena"})

	anyone := c.another()
	type tester struct {
		*client
		has []permission
	}
	users := map[permission]tester{}
	for _, info := range append([]permissionInfo{{ID: permView}}, grantable...) {
		wanted, has := []permission{}, []permission{permView}
		if info.ID != permView {
			wanted = append(wanted, info.ID)
			has = append(has, info.ID, info.Requires)
		}
		name := strings.ReplaceAll(string(info.ID), ".", "_")
		users[info.ID] = tester{c.user(name, map[string]any{"mia": c.role(name, wanted...)}), has}
	}

	open := []string{"GET /", "GET /api/health", "GET /api/setup", "POST /api/setup", "POST /api/login", "POST /api/logout",
		"GET /api/textures/{block}", "GET /embed/{token}/{path...}"}

	for pattern, rule := range panel.rules {
		if slices.Contains(open, pattern) != (rule.level == accessPublic) {
			t.Errorf("%s: no deberia cambiar si es publica sin sumarla a este test", pattern)
		}
		if rule.level == accessPublic || pattern == "GET /api/stream" {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		url := func(name string) string {
			return strings.NewReplacer("{name}", name, "{id}", "x", "{user}", "nadie", "{role}", "nada", "{loader}", "paper", "{mc}", "1.21.1",
				"{tool}", "nada", "{kind}", "nada", "{file}", "x.jar", "{player}", "Steve", "{action}", "nada", "{integration}", "chunky", "{task}", "nada", "{backup}", "nada").Replace(path)
		}
		if strings.Contains(path, "{name}") != (rule.level == accessInstance) {
			t.Errorf("%s: una ruta de una instancia tiene que pedir un permiso sobre ella", pattern)
		}

		if status, body := anyone.do(method, url("mia"), nil); status != http.StatusUnauthorized || errorCode(body) != codeAuthRequired {
			t.Errorf("%s sin sesion: %d %v", pattern, status, body)
		}
		for name, user := range users {
			// encendida siempre: reiniciar una detenida pide ademas poder iniciarla
			fake.setState("mia", supervisor.StateRunning)
			_, body := user.do(method, url("mia"), nil)
			allowed := rule.level == accessSelf || rule.level == accessUser ||
				(rule.level == accessInstance && slices.Contains(user.has, rule.permission))
			if forbidden := errorCode(body) == codeForbidden; forbidden == allowed {
				t.Errorf("%s como %s: permitido deberia ser %v, got %v", pattern, name, allowed, body)
			}
			if rule.level == accessInstance {
				if status, body := user.do(method, url("ajena"), nil); status != http.StatusNotFound || errorCode(body) != "instance.not_found" {
					t.Errorf("%s como %s en una ajena: %d %v", pattern, name, status, body)
				}
			}
		}
	}
}

func (f *fakeServers) setState(name string, state supervisor.State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[name] = state
}

func TestRestartDoesNotStartAStoppedServer(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	ana := c.user("ana", map[string]any{"mia": c.role("Reiniciar", permRestart)})

	if status, body := ana.do("POST", "/api/instances/mia/restart", nil); status != http.StatusForbidden {
		t.Errorf("detenida: got %d %v", status, body)
	}
	fake.setState("mia", supervisor.StateRunning)
	if status, body := ana.do("POST", "/api/instances/mia/restart", nil); status != http.StatusAccepted {
		t.Errorf("encendida: got %d %v", status, body)
	}
}

func TestAUserThatCanOnlyStart(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	ana := c.user("ana", map[string]any{"mia": c.role("Solo prender", permStart)})
	fake.players = map[string][]string{"mia": {"Steve"}}

	if status, body := ana.do("POST", "/api/instances/mia/start", nil); status != http.StatusAccepted || len(body["players"].([]any)) != 0 {
		t.Fatalf("got %d %v", status, body)
	}
	for _, action := range []string{"stop", "restart", "command"} {
		if status, body := ana.do("POST", "/api/instances/mia/"+action, map[string]any{}); status != http.StatusForbidden && errorCode(body) != codeForbidden {
			t.Errorf("%s: got %d %v", action, status, body)
		}
	}
	_, body := ana.do("GET", "/api/instances/mia", nil)
	state := body["status"].(map[string]any)
	if state["state"] != string(supervisor.StateRunning) || len(state["players"].([]any)) != 0 {
		t.Errorf("got %v", state)
	}
	if status, _ := ana.do("GET", "/api/instances/mia/players", nil); status != http.StatusForbidden {
		t.Errorf("jugadores: got %d", status)
	}
}

func TestManageRoles(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})

	id := c.role("Consola", permConsoleSend)
	c.role("Otro")
	_, view := c.do("GET", "/api/roles", nil)
	roles := view["roles"].([]any)
	if perms := roles[0].(map[string]any)["permissions"].([]any); len(perms) != 2 || perms[0] != string(permConsoleRead) {
		t.Errorf("mandar comandos deberia incluir leer la consola, got %v", perms)
	}
	if len(view["permissions"].([]any)) != len(grantable) {
		t.Errorf("got %v", view["permissions"])
	}

	for code, body := range map[string]map[string]any{
		codeRoleExists:        {"name": "consola", "permissions": []string{}},
		codeRoleNameInvalid:   {"name": "   ", "permissions": []string{}},
		codePermissionInvalid: {"name": "Raro", "permissions": []string{"todo"}},
	} {
		if _, got := c.do("POST", "/api/roles", body); errorCode(got) != code {
			t.Errorf("%s: got %v", code, got)
		}
	}
	if _, got := c.do("POST", "/api/roles", map[string]any{"name": "Raro", "permissions": []string{string(permView)}}); errorCode(got) != codePermissionInvalid {
		t.Errorf("got %v", got)
	}

	ana := c.user("ana", map[string]any{"mia": id})
	if status, _ := ana.do("POST", "/api/instances/mia/start", nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
	if status, body := c.do("PATCH", "/api/roles/"+id, map[string]any{"name": "Prender", "permissions": []string{string(permStart)}}); status != http.StatusOK {
		t.Fatalf("got %d %v", status, body)
	}
	if status, _ := ana.do("POST", "/api/instances/mia/start", nil); status != http.StatusAccepted {
		t.Errorf("got %d", status)
	}
	if status, _ := ana.do("GET", "/api/instances/mia/logs", nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
	if status, body := c.do("PATCH", "/api/roles/nada", map[string]any{"name": "X", "permissions": []string{}}); status != http.StatusNotFound {
		t.Errorf("got %d %v", status, body)
	}

	again, err := newAuth(panel.auth.path)
	if err != nil || len(again.data.Roles) != 2 || len(again.data.Users) != 2 {
		t.Errorf("got %+v %v", again, err)
	}

	if status, _ := c.do("DELETE", "/api/roles/"+id, nil); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	if status, _ := ana.do("GET", "/api/instances/mia", nil); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}
	if user := c.list("/api/users")[1]; len(user["instances"].(map[string]any)) != 0 {
		t.Errorf("no deberia quedar asignado: %v", user)
	}
}

func TestUsersOnlySeeTheirInstances(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	c.do("POST", "/api/instances", map[string]any{"name": "ajena"})
	ana := c.user("ana", map[string]any{"mia": c.role("Visor"), "ajena": ""})

	list := ana.list("/api/instances")
	if len(list) != 1 || list[0]["name"] != "mia" {
		t.Fatalf("got %v", list)
	}
	if perms := list[0]["permissions"].([]any); len(perms) != 1 || perms[0] != string(permView) {
		t.Errorf("permisos: %v", perms)
	}
	if _, shown := list[0]["javaPath"]; shown {
		t.Error("un visor no deberia ver rutas de la maquina")
	}
	if len(c.list("/api/instances")) != 2 {
		t.Error("el administrador deberia ver las dos")
	}

	_, job := c.do("POST", "/api/instances/ajena/install", map[string]any{"loaderType": "paper"})
	if status, body := ana.do("GET", "/api/jobs/"+job["id"].(string), nil); status != http.StatusNotFound {
		t.Errorf("got %d %v", status, body)
	}
	waitJob(t, c, job["id"].(string), "succeeded")
	_, job = c.do("POST", "/api/tools/playit/download", nil)
	if status, _ := ana.do("GET", "/api/jobs/"+job["id"].(string), nil); status != http.StatusNotFound {
		t.Errorf("tarea de herramienta: got %d", status)
	}
	waitJob(t, c, job["id"].(string), "succeeded")
}

func TestModeratorCannotGiveOp(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	moderator := c.user("mod", map[string]any{"mia": c.role("Moderador", permPlayers)})
	operator := c.user("oper", map[string]any{"mia": c.role("Operador", permPlayers, permConsoleSend)})

	for _, action := range []string{"op", "deop"} {
		if status, body := moderator.do("POST", "/api/instances/mia/players/Steve/"+action, nil); status != http.StatusForbidden {
			t.Errorf("%s: got %d %v", action, status, body)
		}
	}
	if status, _ := moderator.do("POST", "/api/instances/mia/players/Steve/kick", nil); status != http.StatusNoContent {
		t.Errorf("kick: got %d", status)
	}
	if status, _ := operator.do("POST", "/api/instances/mia/players/Steve/op", nil); status != http.StatusNoContent {
		t.Errorf("op como operador: got %d", status)
	}
	if len(fake.commands) != 2 {
		t.Errorf("got %v", fake.commands)
	}
}

func TestEachSettingNeedsItsPermission(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	settings := c.user("ajustes", map[string]any{"mia": c.role("Ajustes", permSettings)})
	tunnel := c.user("tunel", map[string]any{"mia": c.role("Tunel", permTunnel)})

	for _, try := range []struct {
		user *client
		body map[string]any
		want int
	}{
		{settings, map[string]any{"ramGB": 6}, http.StatusOK},
		{settings, map[string]any{"ramGB": 6, "tunnel": "none"}, http.StatusForbidden},
		{tunnel, map[string]any{"tunnel": "none"}, http.StatusOK},
		{tunnel, map[string]any{"port": 25570}, http.StatusForbidden},
	} {
		if status, body := try.user.do("PATCH", "/api/instances/mia/settings", try.body); status != try.want {
			t.Errorf("%v: got %d %v", try.body, status, body)
		}
	}
	installer := c.user("instala", map[string]any{"mia": c.role("Instala", permInstall)})
	body := map[string]any{"loaderType": "paper", "properties": map[string]any{"motd": "hola"}}
	if status, got := installer.do("POST", "/api/instances/mia/install", body); status != http.StatusForbidden {
		t.Errorf("got %d %v", status, got)
	}
}

func TestTemporaryPasswordMustBeChanged(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	c.do("POST", "/api/users", map[string]any{"username": "ana", "password": "temporal-123", "instances": map[string]any{"mia": c.role("Visor")}})

	ana := c.another()
	ana.login("ANA", "temporal-123")
	if status, body := ana.do("GET", "/api/me", nil); status != http.StatusOK || body["mustChange"] != true || body["username"] != "ana" {
		t.Fatalf("got %d %v", status, body)
	}
	for _, path := range []string{"/api/instances", "/api/instances/mia", "/api/stream"} {
		if status, body := ana.do("GET", path, nil); status != http.StatusForbidden || errorCode(body) != codePasswordChangeRequired {
			t.Errorf("%s: got %d %v", path, status, body)
		}
	}
	for code, body := range map[string]map[string]any{
		codeCurrentPasswordWrong: {"current": "otra-cosa", "next": "definitiva-123"},
		codePasswordSame:         {"current": "temporal-123", "next": "temporal-123"},
		codePasswordWeak:         {"current": "temporal-123", "next": "corta"},
		codePasswordLong:         {"current": "temporal-123", "next": strings.Repeat("a", 73)},
	} {
		if status, got := ana.do("POST", "/api/me/password", body); status != http.StatusBadRequest || errorCode(got) != code {
			t.Errorf("%s: got %d %v", code, status, got)
		}
	}
	if status, body := ana.do("POST", "/api/me/password", map[string]any{"current": "temporal-123", "next": "definitiva-123"}); status != http.StatusNoContent {
		t.Fatalf("got %d %v", status, body)
	}
	if status, _ := ana.do("GET", "/api/instances/mia", nil); status != http.StatusOK {
		t.Errorf("despues de cambiarla deberia poder seguir sin volver a entrar: %d", status)
	}
}

func TestChangingThePasswordClosesOtherSessions(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	other := c.another()
	other.login("admin", adminPassword)

	if status, body := c.do("POST", "/api/me/password", map[string]any{"current": adminPassword, "next": "otra-clave-larga"}); status != http.StatusNoContent {
		t.Fatalf("got %d %v", status, body)
	}
	if status, _ := c.do("GET", "/api/me", nil); status != http.StatusOK {
		t.Errorf("la sesion que la cambio deberia seguir: %d", status)
	}
	if status, _ := other.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("la otra sesion deberia cerrarse: %d", status)
	}
	if status, _ := other.login("admin", adminPassword); status != http.StatusUnauthorized {
		t.Errorf("la contraseña vieja no deberia servir: %d", status)
	}
}

func TestCurrentPasswordGuessesAreLimited(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	for range maxLoginFailures {
		c.do("POST", "/api/me/password", map[string]any{"current": "adivinando", "next": "otra-clave-larga"})
	}
	if status, body := c.do("POST", "/api/me/password", map[string]any{"current": adminPassword, "next": "otra-clave-larga"}); status != http.StatusTooManyRequests {
		t.Errorf("got %d %v", status, body)
	}
}

func TestOwnAccountDoesNotResetTheGuessesOfAnother(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.user("ana", nil)

	other, tried := c.another(), 0
	for i := range 4 * maxLoginFailures {
		if i%(maxLoginFailures-1) == 0 {
			other.login("ana", "definitiva-123")
		}
		if status, _ := other.login("admin", "adivinando"); status == http.StatusUnauthorized {
			tried++
		}
	}
	if tried != maxLoginFailures {
		t.Errorf("probo %d contraseñas, el limite es %d", tried, maxLoginFailures)
	}
}

func TestLoginForgivesTheOwnMistakes(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	for range 3 {
		for range maxLoginFailures - 1 {
			c.login("admin", "me-equivoque")
		}
		if status, body := c.login("ADMIN", adminPassword); status != http.StatusOK {
			t.Fatalf("got %d %v", status, body)
		}
	}
}

func TestGuessesAtTheSameTimeAreLimited(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	var tried atomic.Int64
	var wait sync.WaitGroup
	for range 60 {
		wait.Go(func() {
			if status, _ := c.another().login("admin", "adivinando"); status == http.StatusUnauthorized {
				tried.Add(1)
			}
		})
	}
	wait.Wait()
	if tried.Load() != maxLoginFailures {
		t.Errorf("probo %d contraseñas, el limite es %d", tried.Load(), maxLoginFailures)
	}
}

func TestManageUsers(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	viewer := c.role("Visor")
	ana := c.user("ana", map[string]any{"mia": viewer})

	for code, body := range map[string]map[string]any{
		codeUserExists:       {"username": "Ana", "password": "temporal-123"},
		codeUsernameInvalid:  {"username": "..", "password": "temporal-123"},
		codeRoleNotFound:     {"username": "beto", "password": "temporal-123", "instances": map[string]any{"mia": "dios"}},
		"instance.not_found": {"username": "beto", "password": "temporal-123", "instances": map[string]any{"nada": viewer}},
	} {
		if _, got := c.do("POST", "/api/users", body); errorCode(got) != code {
			t.Errorf("%s: got %v", code, got)
		}
	}

	c.do("PATCH", "/api/users/ana", map[string]any{"instances": map[string]any{"mia": c.role("Operador", permConsoleSend)}})
	if status, body := ana.do("POST", "/api/instances/mia/command", map[string]any{"command": "list"}); status != http.StatusNoContent {
		t.Errorf("got %d %v", status, body)
	}
	c.do("PATCH", "/api/users/ana", map[string]any{"instances": map[string]any{}})
	if status, _ := ana.do("GET", "/api/instances/mia", nil); status != http.StatusNotFound {
		t.Errorf("sin rol ya no deberia verla: %d", status)
	}

	for _, try := range []func() (int, map[string]any){
		func() (int, map[string]any) { return c.do("DELETE", "/api/users/admin", nil) },
		func() (int, map[string]any) { return c.do("PATCH", "/api/users/admin", map[string]any{"admin": false}) },
	} {
		if status, body := try(); status != http.StatusConflict || errorCode(body) != codeLastAdmin {
			t.Errorf("got %d %v", status, body)
		}
	}
	if _, body := c.do("PATCH", "/api/users/admin", map[string]any{"password": "sin-saber-la-actual"}); errorCode(body) != codeOwnPassword {
		t.Errorf("got %v", body)
	}

	c.do("PATCH", "/api/users/ana", map[string]any{"password": "temporal-456"})
	if status, _ := ana.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
	if status, _ := ana.login("ana", "temporal-456"); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, _ := c.do("DELETE", "/api/users/ana", nil); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	if status, _ := ana.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("borrada no deberia seguir adentro: %d", status)
	}
	raw, _ := json.Marshal(c.list("/api/users"))
	if strings.Contains(string(raw), "hash") || strings.Contains(string(raw), "epoch") {
		t.Errorf("no deberia mostrar datos internos: %s", raw)
	}
}

func TestNewInstanceDoesNotInheritAccess(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	manager := c.role("Encargado", permDelete)
	ana := c.user("ana", map[string]any{"mia": manager})

	for _, remove := range []func(){
		func() { c.do("DELETE", "/api/instances/mia", map[string]any{"confirm": "mia"}) },
		func() { os.RemoveAll(instance.Dir("mia")) },
	} {
		remove()
		if status, body := c.do("POST", "/api/instances", map[string]any{"name": "mia"}); status != http.StatusCreated {
			t.Fatalf("got %d %v", status, body)
		}
		if status, _ := ana.do("GET", "/api/instances/mia", nil); status != http.StatusNotFound {
			t.Errorf("no deberia heredar el acceso: %d", status)
		}
		c.do("PATCH", "/api/users/ana", map[string]any{"instances": map[string]any{"mia": manager}})
	}
}

func TestSessionsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel_users.json")
	first, err := newAuth(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.setup(first.SetupToken(), "admin", adminPassword); err != nil {
		t.Fatal(err)
	}
	token, _, err := first.login(httptest.NewRequest("POST", "/", nil), loginRequest{Username: "admin", Password: adminPassword, Remember: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(first.sessionsPath)
	if len(raw) == 0 || strings.Contains(string(raw), token) {
		t.Fatalf("solo deberia guardarse el hash del token: %s", raw)
	}

	second, err := newAuth(path)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	if id, ok := second.sessionFor(r); !ok || !id.admin {
		t.Fatalf("la sesion deberia seguir: %+v %v", id, ok)
	}
	second.now = func() time.Time { return time.Now().Add(rememberTTL + time.Hour) }
	if _, ok := second.sessionFor(r); ok {
		t.Error("una sesion vencida no deberia servir")
	}
}

func TestMigratesTheSingleAdmin(t *testing.T) {
	dir := t.TempDir()
	hash, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.MinCost)
	legacy, _ := json.Marshal(map[string]string{"username": "zumito", "password_hash": string(hash)})
	os.WriteFile(filepath.Join(dir, "panel_auth.json"), legacy, 0600)

	path := filepath.Join(dir, "panel_users.json")
	a, err := newAuth(path)
	if err != nil {
		t.Fatal(err)
	}
	if a.needsSetup() || !a.data.Users[0].Admin || a.data.Users[0].MustChange {
		t.Fatalf("got %+v", a.data.Users)
	}
	if _, _, err := a.login(httptest.NewRequest("POST", "/", nil), loginRequest{Username: "zumito", Password: adminPassword, Remember: false}); err != nil {
		t.Errorf("deberia entrar con la misma contraseña: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel_auth.json.bak")); err != nil {
		t.Errorf("deberia quedar la copia: %v", err)
	}

	os.Remove(path)
	if again, err := newAuth(path); err != nil || !again.needsSetup() {
		t.Errorf("no deberia convertirla otra vez: %v", err)
	}
}

func TestResetPasswordWithThePanelOpen(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)

	if _, err := ResetPassword(panel.auth.path, "nadie"); err == nil {
		t.Error("deberia avisar que el usuario no existe")
	}
	password, err := ResetPassword(panel.auth.path, "admin")
	if err != nil {
		t.Fatal(err)
	}
	panel.auth.mu.Lock()
	panel.auth.checked = time.Time{}
	panel.auth.mu.Unlock()
	if status, _ := c.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("las sesiones abiertas deberian cerrarse: %d", status)
	}
	if status, _ := c.login("admin", password); status != http.StatusOK {
		t.Fatalf("deberia entrar con la temporal: %d", status)
	}
	if _, body := c.do("GET", "/api/me", nil); body["mustChange"] != true {
		t.Errorf("got %v", body)
	}
}

func TestStreamOnlySendsWhatTheUserCanSee(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	c.do("POST", "/api/instances", map[string]any{"name": "ajena"})
	ana := c.user("ana", map[string]any{"mia": c.role("Visor")})

	if status, _ := ana.do("GET", "/api/stream?instance=ajena", nil); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}

	resp, err := ana.http.Get(c.base + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	reader.ReadString('\n')

	stopped := func(name string) supervisor.Notice {
		return supervisor.Notice{Instance: name, Event: &supervisor.Event{Instance: name, Code: supervisor.CodeStopped}}
	}
	fake.notices <- stopped("ajena")
	fake.notices <- supervisor.Notice{Instance: "mia", Line: &supervisor.Line{Seq: 1, Text: "secreto"}}
	fake.notices <- stopped("mia")

	received := make(chan string, 1)
	go func() {
		var all strings.Builder
		for !strings.Contains(all.String(), "data: ") {
			line, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			all.WriteString(line)
		}
		received <- all.String()
	}()
	select {
	case got := <-received:
		if !strings.Contains(got, `"mia"`) || strings.Contains(got, "ajena") || strings.Contains(got, "secreto") ||
			!strings.Contains(got, "event: status") || strings.Contains(got, supervisor.CodeStopped) {
			t.Errorf("got %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no llego el evento de su instancia")
	}
}
