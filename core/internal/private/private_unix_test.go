//go:build !windows

package private

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileClosesAnOpenOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("algo mas largo"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("nuevo")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Errorf("got %v %v", info.Mode(), err)
	}
	if got, _ := os.ReadFile(path); string(got) != "nuevo" {
		t.Errorf("got %q", got)
	}
}
