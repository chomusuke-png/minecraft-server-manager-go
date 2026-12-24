package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAppearanceFollowsTheAccount(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	const path = "/api/me/appearance"

	if _, body := c.do("GET", path, nil); body["values"] != nil {
		t.Errorf("got %v", body)
	}
	saved := map[string]any{"values": map[string]any{"msm.theme": "ocean", "msm.font": "galactic"}}
	if status, body := c.do("PUT", path, saved); status != http.StatusNoContent {
		t.Fatalf("got %d %v", status, body)
	}
	phone := c.another()
	phone.login("admin", "una-clave-larga")
	if _, body := phone.do("GET", path, nil); body["values"].(map[string]any)["msm.theme"] != "ocean" {
		t.Errorf("got %v", body)
	}
	ana := c.user("ana", nil)
	if _, body := ana.do("GET", path, nil); body["values"] != nil {
		t.Errorf("ana ve lo de otro: %v", body)
	}

	for name, values := range map[string]map[string]any{
		"clave ajena": {"otra": "x"},
		"enorme":      {"msm.customThemes": strings.Repeat("x", maxAppearanceBytes+1)},
	} {
		if _, body := c.do("PUT", path, map[string]any{"values": values}); errorCode(body) != codeAppearanceInvalid {
			t.Errorf("%s: got %v", name, body)
		}
	}
	// vacio no es lo mismo que nunca haber guardado
	c.do("PUT", path, map[string]any{"values": map[string]any{}})
	if _, body := c.do("GET", path, nil); body["values"] == nil {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("GET", "/api/users", nil); strings.Contains(strings.ToLower(fmt.Sprint(body)), "appearance") {
		t.Errorf("got %v", body)
	}
}
