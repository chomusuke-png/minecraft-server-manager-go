package i18n

import "testing"

func TestMatchLocale(t *testing.T) {
	cases := map[string]string{
		"es-CL":            "es",
		"es_CL.UTF-8":      "es",
		"en_US.UTF-8@euro": "en",
		"EN":               "en",
		" es-419 ":         "es",
		"fr-FR":            "",
		"C":                "",
		"POSIX":            "",
		"C.UTF-8":          "",
		"":                 "",
	}
	for locale, want := range cases {
		got, ok := matchLocale(locale)
		if got != want || ok != (want != "") {
			t.Errorf("matchLocale(%q) = %q, %v; quiero %q", locale, got, ok, want)
		}
	}
}

func withSystemLocales(t *testing.T, locales ...string) {
	t.Helper()
	original := systemLocales
	systemLocales = func() []string { return locales }
	t.Cleanup(func() { systemLocales = original })
}

func TestSystemLanguageTakesFirstTranslated(t *testing.T) {
	withSystemLocales(t, "fr-FR", "C", "es_CL.UTF-8", "en-US")
	if got := SystemLanguage(); got != "es" {
		t.Fatalf("got %q", got)
	}
}

func TestSystemLanguageFallsBackToEnglish(t *testing.T) {
	withSystemLocales(t, "fr-FR", "de_DE.UTF-8")
	if got := SystemLanguage(); got != Fallback {
		t.Fatalf("got %q", got)
	}
	withSystemLocales(t)
	if got := SystemLanguage(); got != Fallback {
		t.Fatalf("sin locales: got %q", got)
	}
}

func TestSetLanguageEmptyFollowsSystem(t *testing.T) {
	t.Cleanup(func() { SetLanguage(Default) })
	withSystemLocales(t, "en-GB")
	SetLanguage("")
	if Language() != "en" {
		t.Fatalf("vacio: got %q", Language())
	}
	// un idioma elegido gana sobre el del sistema
	SetLanguage("es")
	if Language() != "es" {
		t.Fatalf("elegido: got %q", Language())
	}
}

func TestDetectSystemLocalesDoesNotFail(t *testing.T) {
	// en la maquina real solo se comprueba que responda sin romperse
	t.Logf("locales del sistema: %v, idioma: %s", detectSystemLocales(), SystemLanguage())
}
