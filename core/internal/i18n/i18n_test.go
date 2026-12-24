package i18n

import (
	"errors"
	"slices"
	"testing"
	"testing/fstest"
)

// todos los idiomas tienen que traducir los mismos codigos con los mismos
// datos, si no a alguien le aparece el codigo pelado o un texto a medias
func TestCatalogsMatch(t *testing.T) {
	for _, problem := range check(catalogs) {
		t.Error(problem)
	}
}

func TestRegister(t *testing.T) {
	files := func(es, en string) fstest.MapFS {
		return fstest.MapFS{"locales/es.json": {Data: []byte(es)}, "locales/en.json": {Data: []byte(en)}}
	}
	for name, bad := range map[string]fstest.MapFS{
		"falta un codigo":   files(`{"prueba.a": "a", "prueba.b": "b"}`, `{"prueba.a": "a"}`),
		"sobra un codigo":   files(`{"prueba.a": "a"}`, `{"prueba.a": "a", "prueba.b": "b"}`),
		"datos distintos":   files(`{"prueba.a": "{x}"}`, `{"prueba.a": "{y}"}`),
		"codigo de otro":    files(`{"server.a": "a"}`, `{"server.a": "a"}`),
		"falta un idioma":   {"locales/es.json": {Data: []byte(`{"prueba.a": "a"}`)}},
		"no es un catalogo": files(`[]`, `[]`),
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: deberia fallar", name)
				}
			}()
			Register("prueba", bad)
		}()
	}

	for _, catalog := range catalogs {
		delete(catalog, "prueba.a")
		defer delete(catalog, "prueba.a")
	}
	Register("prueba", files(`{"prueba.a": "hola {x}"}`, `{"prueba.a": "hi {x}"}`))
	if got := T("en", "prueba.a", Params{"x": "ana"}); got != "hi ana" {
		t.Errorf("got %q", got)
	}
}

func TestLanguagesAreSpanishAndEnglish(t *testing.T) {
	if got := Languages(); !slices.Equal(got, []string{"en", "es"}) {
		t.Errorf("got %v", got)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{"en": "en", "en-US": "en", "ES": "es", "es-CL": "es", "": "es", "fr": "es"}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTFillsParams(t *testing.T) {
	got := T("en", "server.port_in_use", Params{"port": 25565, "other": "mi_server"})
	if got != "Port 25565 is already used by 'mi_server'." {
		t.Errorf("got %q", got)
	}
	got = T("es", "server.restarting", Params{"seconds": 10})
	if got != "Reiniciando en 10 segundos..." {
		t.Errorf("got %q", got)
	}
}

func TestTFallsBack(t *testing.T) {
	if got := T("fr", "server.stopped", nil); got != "Servidor detenido." {
		t.Errorf("un idioma sin catalogo deberia usar el default, got %q", got)
	}
	if got := T("en", "no.existe", nil); got != "no.existe" {
		t.Errorf("un codigo desconocido deberia devolverse tal cual, got %q", got)
	}
	if got := T("en", "server.port_in_use", nil); got != "Port {port} is already used by '{other}'." {
		t.Errorf("sin datos deberia dejar los placeholders, got %q", got)
	}
}

func TestErrorKeepsCauseAndTranslates(t *testing.T) {
	cause := errors.New("exec: not found")
	err := Wrap(cause, "server.start_failed", Params{"error": cause})

	if !errors.Is(err, cause) {
		t.Error("deberia conservar la causa")
	}
	if err.In("en") != "Java could not be started: exec: not found" {
		t.Errorf("got %q", err.In("en"))
	}
	if err.Error() != err.In(Default) {
		t.Error("sin SetLanguage, Error() deberia ser el idioma default")
	}
	SetLanguage("en")
	defer SetLanguage(Default)
	if err.Error() != err.In("en") {
		t.Errorf("Error() deberia seguir el idioma del programa, got %q", err.Error())
	}
}
