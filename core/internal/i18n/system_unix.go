//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// detectSystemLocales sigue el orden de gettext: LANGUAGE (una lista separada
// por ":") y despues LC_ALL, LC_MESSAGES y LANG
func detectSystemLocales() []string {
	var locales []string
	if list := os.Getenv("LANGUAGE"); list != "" {
		locales = append(locales, strings.Split(list, ":")...)
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			locales = append(locales, value)
		}
	}
	return locales
}
