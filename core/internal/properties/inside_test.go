package properties

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheWorldStaysInTheServer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("level-name=world\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"world", "", "mundos/uno", "Mi mundo", `a\u00f1o`} {
		if err := Set(dir, map[string]string{"level-name": name}); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"..", ".", "../otra/world", `..\\otra`, `\u002e\u002e/otra`, `\.\./otra`, " ../otra", "world/../../otra", "/etc", "world/.."} {
		if err := Set(dir, map[string]string{"level-name": name}); err == nil {
			t.Errorf("%q deberia rechazarse", name)
		}
	}
}
