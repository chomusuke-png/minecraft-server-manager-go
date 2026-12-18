package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func withFrontend(t *testing.T, files fstest.MapFS) {
	t.Helper()
	original := loadFrontend
	loadFrontend = func() (fs.FS, bool) { return files, files != nil }
	t.Cleanup(func() { loadFrontend = original })
}

func get(t *testing.T, panel *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	panel.ServeHTTP(recorder, httptest.NewRequest("GET", path, nil))
	return recorder
}

func TestFrontendServesTheSPA(t *testing.T) {
	panel, _, _ := setup(t)
	withFrontend(t, fstest.MapFS{
		"index.html":      {Data: []byte("<html>panel</html>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
		"fonts/Mono.otf":  {Data: []byte("otf")},
	})

	index := get(t, panel, "/")
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), "panel") {
		t.Fatalf("got %d %q", index.Code, index.Body.String())
	}
	if !strings.Contains(index.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Error("index.html deberia llevar la CSP")
	}

	route := get(t, panel, "/instances/mi_server")
	if route.Code != http.StatusOK || !strings.Contains(route.Body.String(), "panel") {
		t.Errorf("una ruta de React deberia devolver index.html, got %d", route.Code)
	}

	asset := get(t, panel, "/assets/app-1.js")
	if asset.Code != http.StatusOK || !strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("got %d %q", asset.Code, asset.Header().Get("Cache-Control"))
	}

	if missing := get(t, panel, "/assets/no-existe.js"); missing.Code != http.StatusNotFound {
		t.Errorf("un archivo que no existe deberia ser 404, got %d", missing.Code)
	}
	// el mux limpia la ruta y redirige a /go.mod, que no esta en el build
	for _, path := range []string{"/../../go.mod", "/go.mod"} {
		if escape := get(t, panel, path); escape.Code == http.StatusOK || strings.Contains(escape.Body.String(), "module") {
			t.Errorf("%s no deberia salirse del build, got %d %q", path, escape.Code, escape.Body.String())
		}
	}
}

func TestFrontendMissingShowsHowToBuildIt(t *testing.T) {
	panel, _, _ := setup(t)
	withFrontend(t, nil)

	got := get(t, panel, "/")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "npm run build") {
		t.Errorf("got %d %q", got.Code, got.Body.String())
	}
}

// en el release el frontend tiene que estar embebido: un binario sin el panel
// solo mostraria el aviso de como generarlo. el workflow lo pide con
// MSM_REQUIRE_FRONTEND=1 despues de correr npm run build
func TestEmbeddedFrontendWhenRequired(t *testing.T) {
	if os.Getenv("MSM_REQUIRE_FRONTEND") != "1" {
		t.Skip("solo en el release, con el frontend ya generado")
	}
	app, ok := frontend()
	if !ok {
		t.Fatal("el binario quedaria sin el panel: falta core/internal/web/dist/app/index.html")
	}
	assets, err := fs.Glob(app, "assets/*.js")
	if err != nil || len(assets) == 0 {
		t.Fatalf("el build no trae el JavaScript del panel: %v", assets)
	}
}
