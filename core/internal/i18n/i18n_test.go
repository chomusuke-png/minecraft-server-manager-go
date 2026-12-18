package i18n

import (
	"errors"
	"slices"
	"testing"
)

// todos los idiomas tienen que traducir exactamente los mismos codigos, si no
// a alguien le aparece el codigo pelado o el texto en otro idioma
func TestCatalogsHaveTheSameKeys(t *testing.T) {
	base := catalogs[Default]
	for language, catalog := range catalogs {
		for code := range base {
			if _, ok := catalog[code]; !ok {
				t.Errorf("%s: falta %q", language, code)
			}
		}
		for code := range catalog {
			if _, ok := base[code]; !ok {
				t.Errorf("%s: sobra %q, no esta en %s", language, code, Default)
			}
		}
	}
}

// un placeholder mal escrito en una traduccion se mostraria tal cual
func TestCatalogsUseTheSamePlaceholders(t *testing.T) {
	for code, text := range catalogs[Default] {
		want := placeholders(text)
		for language, catalog := range catalogs {
			if got := placeholders(catalog[code]); !slices.Equal(got, want) {
				t.Errorf("%s %s: placeholders %v, want %v", language, code, got, want)
			}
		}
	}
}

func placeholders(text string) []string {
	var names []string
	for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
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
