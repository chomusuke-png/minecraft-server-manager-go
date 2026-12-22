package mods

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestPluginDepends(t *testing.T) {
	cases := map[string][]string{
		"name: A\ndepend: [Vault, 'LuckPerms', \"X\"]\n":              {"Vault", "LuckPerms", "X"},
		"name: A\ndepend: [\n  Vault,\n  X\n]\nmain: b\n":             {"Vault", "X"},
		"name: A\r\ndepend:\r\n  - Vault # dinero\r\n  - X\r\nb: c\n": {"Vault", "X"},
		"name: A\ndepend:\n- Vault\n- X\ncommands:\n  - no\n":         {"Vault", "X"},
		"name: A\ndepend: Vault\n":                                    {"Vault"},
		"name: A\ndepend: []\nsoftdepend: [Y]\n":                      nil,
		"name: A\nsoftdepend: [Y]\nloadbefore: [Z]\n":                 nil,
	}
	for content, want := range cases {
		path := filepath.Join(t.TempDir(), "a.jar")
		writeJar(t, path, "plugin.yml", content)
		if got := PluginDepends(path); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", content, got, want)
		}
	}
}
