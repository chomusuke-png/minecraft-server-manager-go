package web

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func TestTheCrashLogNeedsPermission(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	starter := c.user("prende", map[string]any{"mia": c.role("Prender", permStart)})
	reader := c.user("lee", map[string]any{"mia": c.role("Leer", permConsoleRead)})
	path := "/api/instances/mia/crash"

	if status, body := reader.do("GET", path, nil); status != http.StatusNotFound || errorCode(body) != codeNoCrashLog {
		t.Errorf("sin caidas: got %d %v", status, body)
	}

	fake.crash = &supervisor.Crash{
		Code: supervisor.CodeCrashed, Params: i18n.Params{"exitCode": 1}, Final: true,
		Report: "crash-reports/x.txt", Reason: "Steve rompio algo", HasLog: true,
	}
	fake.setState("mia", supervisor.StateCrashed)
	os.WriteFile(filepath.Join(instance.Dir("mia"), "msm_crash.json"), []byte(`{"code":"server.crashed","tail":["uno","dos"]}`), 0644)

	crashSeenBy := func(user *client) map[string]any {
		_, body := user.do("GET", "/api/instances/mia?lang=en", nil)
		return body["status"].(map[string]any)["crash"].(map[string]any)
	}
	if crash := crashSeenBy(reader); crash["reason"] != "Steve rompio algo" || crash["has_log"] != true || crash["message"] != i18n.T("en", supervisor.CodeCrashed, i18n.Params{"exitCode": 1}) {
		t.Errorf("got %v", crash)
	}
	if crash := crashSeenBy(starter); crash["message"] == "" || crash["reason"] != nil || crash["report"] != nil || crash["has_log"] != false {
		t.Errorf("deberia ver que se cayo pero no el registro, got %v", crash)
	}
	if fake.crash.Reason == "" || fake.crash.Message != "" {
		t.Error("ocultarselo a uno no deberia cambiar el estado compartido")
	}

	if status, body := reader.do("GET", path, nil); status != http.StatusOK || body["text"] != "uno\ndos" {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := starter.do("GET", path, nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
}
