//go:build !windows

package i18n

import (
	"reflect"
	"testing"
)

func TestDetectSystemLocalesFollowsGettextOrder(t *testing.T) {
	t.Setenv("LANGUAGE", "fr:es")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "en_GB.UTF-8")
	t.Setenv("LANG", "de_DE.UTF-8")
	want := []string{"fr", "es", "en_GB.UTF-8", "de_DE.UTF-8"}
	if got := detectSystemLocales(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, quiero %v", got, want)
	}
	// fr no esta traducido, asi que gana es
	if got := SystemLanguage(); got != "es" {
		t.Fatalf("idioma: got %q", got)
	}
}
