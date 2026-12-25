package playit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSecret(t *testing.T) {
	for content, want := range map[string]string{
		"abc123\n": "abc123", "secret_key = \"abc123\"\n": "abc123",
		"": "", "secret_key = \"\"": "", "otra = 1": "", "secret_key = \"a\\nb\"": "", "no es toml =": "",
	} {
		if got := parseSecret(content); got != want {
			t.Errorf("%q: got %q", content, got)
		}
	}
}

func TestSecretGoesWhereTheAgentLooks(t *testing.T) {
	t.Chdir(t.TempDir())
	path := filepath.Join(t.TempDir(), "otra.toml")
	t.Setenv("PLAYIT_SECRET", "")
	t.Setenv("PLAYIT_SECRET_PATH", path)
	if got := Secret(); got != "" {
		t.Errorf("sin vincular: got %q", got)
	}
	if err := os.WriteFile(path, []byte("secret_key = \"abc\""), 0600); err != nil {
		t.Fatal(err)
	}
	if got := Secret(); got != "abc" {
		t.Errorf("got %q", got)
	}
	t.Setenv("PLAYIT_SECRET", "def")
	if got := Secret(); got != "def" {
		t.Errorf("got %q", got)
	}
}
