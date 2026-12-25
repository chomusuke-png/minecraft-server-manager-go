package private

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileClosesAnOpenOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("algo mas largo"), 0644); err != nil {
		t.Fatal(err)
	}
	// el grupo Todos, por su SID para que no dependa del idioma
	if out, err := exec.Command("icacls", path, "/grant", "*S-1-1-0:R").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := WriteFile(path, []byte("nuevo")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "nuevo" {
		t.Errorf("got %q %v", got, err)
	}
	out, err := exec.Command("icacls", path).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	// (I) es un permiso heredado
	if rules := string(out); strings.Count(rules, ":(") != 3 || strings.Contains(rules, "(I)") {
		t.Errorf("deberian quedar solo el sistema, los administradores y esta cuenta: %s", rules)
	}
}
