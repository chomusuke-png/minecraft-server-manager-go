package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/totp"
)

// clock adelanta la hora: un codigo no sirve dos veces
func clock(panel *Server) (forward func(time.Duration)) {
	now := time.Now()
	panel.auth.now = func() time.Time { return now }
	return func(by time.Duration) {
		panel.auth.mu.Lock()
		defer panel.auth.mu.Unlock()
		now = now.Add(by)
	}
}

func (c *client) enableTwoFactor(panel *Server, password string) (secret string, codes []string) {
	c.t.Helper()
	status, body := c.do("POST", "/api/me/two-factor", map[string]any{"password": password})
	if status != http.StatusOK || len(body["qr"].([]any)) < 21 {
		c.t.Fatalf("got %d %v", status, body)
	}
	secret = body["secret"].(string)
	code, _ := totp.Code(secret, panel.auth.now())
	status, body = c.do("POST", "/api/me/two-factor/confirm", map[string]any{"code": code[:3] + " " + code[3:]})
	if status != http.StatusOK {
		c.t.Fatalf("got %d %v", status, body)
	}
	for _, each := range body["recoveryCodes"].([]any) {
		codes = append(codes, each.(string))
	}
	return secret, codes
}

func (c *client) loginWith(username, password, code string) (int, string) {
	c.t.Helper()
	status, body := c.do("POST", "/api/login", map[string]any{"username": username, "password": password, "code": code})
	return status, errorCode(body)
}

func TestTwoFactorLogin(t *testing.T) {
	panel, _, c := setup(t)
	forward := clock(panel)
	c.loginAsAdmin(panel)

	if status, body := c.do("POST", "/api/me/two-factor", map[string]any{"password": "otra-cosa"}); errorCode(body) != codeCurrentPasswordWrong {
		t.Errorf("sin la contraseña: got %d %v", status, body)
	}
	if status, body := c.do("POST", "/api/me/two-factor/confirm", map[string]any{"code": "123456"}); errorCode(body) != codeTwoFactorNotStarted {
		t.Errorf("sin empezar: got %d %v", status, body)
	}
	c.do("POST", "/api/me/two-factor", map[string]any{"password": adminPassword})
	c.do("POST", "/api/me/two-factor/confirm", map[string]any{"code": "abc"})
	if status, _ := c.another().login("admin", adminPassword); status != http.StatusOK {
		t.Errorf("sin confirmar no deberia pedir el codigo: %d", status)
	}

	secret, recovery := c.enableTwoFactor(panel, adminPassword)
	if len(recovery) != recoveryCodes {
		t.Fatalf("got %v", recovery)
	}
	other := c.another()
	if _, code := other.loginWith("admin", "mala-mala", ""); code != codeInvalidCredentials {
		t.Errorf("con la contraseña mala no deberia decir que tiene dos pasos: %s", code)
	}
	if status, code := other.loginWith("admin", adminPassword, ""); status != http.StatusUnauthorized || code != codeSecondStepRequired {
		t.Errorf("got %d %s", status, code)
	}
	used, _ := totp.Code(secret, panel.auth.now())
	if _, code := other.loginWith("admin", adminPassword, used); code != codeSecondStepInvalid {
		t.Errorf("el que se uso para activarla no deberia servir: %s", code)
	}
	forward(time.Minute)
	fresh, _ := totp.Code(secret, panel.auth.now())
	if status, code := other.loginWith("admin", adminPassword, fresh); status != http.StatusOK {
		t.Errorf("got %d %s", status, code)
	}

	if status, code := c.another().loginWith("admin", adminPassword, strings.ToUpper(recovery[0])); status != http.StatusOK {
		t.Errorf("respaldo: got %d %s", status, code)
	}
	if _, code := c.another().loginWith("admin", adminPassword, recovery[0]); code != codeSecondStepInvalid {
		t.Errorf("un respaldo sirve una sola vez: %s", code)
	}
	if _, body := c.do("GET", "/api/me/security", nil); body["twoFactor"] != true || body["recoveryLeft"] != float64(recoveryCodes-1) {
		t.Errorf("got %v", body)
	}

	forward(time.Minute)
	if _, body := c.do("DELETE", "/api/me/two-factor", map[string]any{"password": adminPassword}); errorCode(body) != codeSecondStepRequired {
		t.Errorf("quitarla deberia pedir el codigo: %v", body)
	}
	status, body := c.do("POST", "/api/me/two-factor/recovery", map[string]any{"password": adminPassword, "code": recovery[1]})
	if status != http.StatusOK || len(body["recoveryCodes"].([]any)) != recoveryCodes {
		t.Errorf("got %d %v", status, body)
	}
	if _, code := c.another().loginWith("admin", adminPassword, recovery[2]); code != codeSecondStepInvalid {
		t.Errorf("los respaldos anteriores no deberian servir: %s", code)
	}
	fresh, _ = totp.Code(secret, panel.auth.now())
	if status, body := c.do("DELETE", "/api/me/two-factor", map[string]any{"password": adminPassword, "code": fresh}); status != http.StatusNoContent {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.another().login("admin", adminPassword); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
}

func TestSecondStepGuessesAreLimitedPerAccount(t *testing.T) {
	panel, _, c := setup(t)
	clock(panel)
	c.loginAsAdmin(panel)
	_, recovery := c.enableTwoFactor(panel, adminPassword)
	for range maxLoginFailures {
		c.another().loginWith("ADMIN", adminPassword, "000000")
	}
	// como si viniera de otra direccion
	panel.auth.mu.Lock()
	delete(panel.auth.failures, "127.0.0.1")
	panel.auth.mu.Unlock()
	if status, code := c.another().loginWith("admin", adminPassword, recovery[0]); status != http.StatusTooManyRequests {
		t.Errorf("got %d %s", status, code)
	}
}

func TestAnAdminCanRemoveTheSecondStepOfOthers(t *testing.T) {
	panel, _, c := setup(t)
	clock(panel)
	c.loginAsAdmin(panel)
	ana := c.user("ana", nil)
	ana.enableTwoFactor(panel, "definitiva-123")
	c.enableTwoFactor(panel, adminPassword)

	if _, body := c.do("PATCH", "/api/users/ADMIN", map[string]any{"removeTwoFactor": true}); errorCode(body) != codeOwnTwoFactor {
		t.Errorf("la propia: %v", body)
	}
	if status, body := c.do("PATCH", "/api/users/ana", map[string]any{"password": "temporal-456"}); status != http.StatusOK || body["twoFactor"] != true {
		t.Errorf("cambiar la contraseña no deberia quitarla: %d %v", status, body)
	}
	if status, body := c.do("PATCH", "/api/users/ana", map[string]any{"removeTwoFactor": true}); status != http.StatusOK || body["twoFactor"] != false {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.another().login("ana", "temporal-456"); status != http.StatusOK {
		t.Errorf("got %d", status)
	}

	if err := RemoveTwoFactor(panel.auth.path, "admin"); err != nil {
		t.Fatal(err)
	}
	if RemoveTwoFactor(panel.auth.path, "admin") == nil || RemoveTwoFactor(panel.auth.path, "nadie") == nil {
		t.Error("deberia avisar que no la tiene o que no existe")
	}
	if status, code := c.another().loginWith("admin", adminPassword, ""); status != http.StatusOK {
		t.Errorf("desde la consola: got %d %s", status, code)
	}
}

func TestSeeAndCloseSessions(t *testing.T) {
	panel, _, c := setup(t)
	forward := clock(panel)
	c.loginAsAdmin(panel)
	ana := c.user("ana", nil)
	forward(time.Minute)
	other := c.another()
	other.login("admin", adminPassword)

	list := func() []map[string]any {
		_, body := c.do("GET", "/api/me/security", nil)
		var found []map[string]any
		for _, each := range body["sessions"].([]any) {
			found = append(found, each.(map[string]any))
		}
		return found
	}
	sessions := list()
	if len(sessions) != 2 || sessions[0]["current"] != true || sessions[1]["current"] != false || sessions[1]["ip"] != "127.0.0.1" || sessions[1]["device"] == "" {
		t.Fatalf("got %v", sessions)
	}
	id := sessions[1]["id"].(string)
	for key := range panel.auth.sessions {
		if strings.Contains(key, id) {
			t.Error("no deberia mostrar la clave con que se guarda")
		}
	}
	if status, _ := ana.do("DELETE", "/api/me/sessions/"+id, nil); status != http.StatusNotFound {
		t.Errorf("la de otra cuenta: %d", status)
	}
	if status, _ := c.do("DELETE", "/api/me/sessions/"+id, nil); status != http.StatusNoContent {
		t.Errorf("got %d", status)
	}
	if status, _ := other.do("GET", "/api/me", nil); status != http.StatusUnauthorized {
		t.Errorf("deberia quedar afuera: %d", status)
	}

	c.another().login("admin", adminPassword)
	c.another().login("admin", adminPassword)
	c.do("DELETE", "/api/me/sessions", nil)
	if left := list(); len(left) != 1 || left[0]["current"] != true {
		t.Errorf("got %v", left)
	}
	if status, _ := ana.do("GET", "/api/me", nil); status != http.StatusOK {
		t.Errorf("las de otras cuentas siguen: %d", status)
	}
}
