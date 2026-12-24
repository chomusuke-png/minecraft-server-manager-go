package i18n

import "strings"

const Fallback = "en"

var systemLocales = detectSystemLocales

func SystemLanguage() string {
	for _, locale := range systemLocales() {
		if language, ok := matchLocale(locale); ok {
			return language
		}
	}
	return Fallback
}

// "C" y "POSIX" no dicen ningun idioma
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
