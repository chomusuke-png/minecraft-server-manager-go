package i18n

import "strings"

// Fallback es el idioma que se usa cuando el del sistema no esta traducido,
// igual que en el panel web
const Fallback = "en"

// systemLocales son los idiomas del sistema en orden de preferencia, como los
// informa cada plataforma ("es-CL", "es_CL.UTF-8"). es variable para los tests
var systemLocales = detectSystemLocales

// SystemLanguage es el primero de los idiomas del sistema que esta traducido, o
// Fallback si ninguno lo esta
func SystemLanguage() string {
	for _, locale := range systemLocales() {
		if language, ok := matchLocale(locale); ok {
			return language
		}
	}
	return Fallback
}

// matchLocale pasa un locale del sistema ("es_CL.UTF-8@euro", "en-US") a un
// idioma disponible. "C" y "POSIX" no dicen ningun idioma
func matchLocale(locale string) (string, bool) {
	locale = strings.TrimSpace(locale)
	if cut := strings.IndexAny(locale, ".@"); cut >= 0 {
		locale = locale[:cut]
	}
	locale = strings.ToLower(strings.ReplaceAll(locale, "_", "-"))
	if base, _, found := strings.Cut(locale, "-"); found {
		locale = base
	}
	if locale == "" || locale == "c" || locale == "posix" {
		return "", false
	}
	if _, ok := catalogs[locale]; ok {
		return locale, true
	}
	return "", false
}
