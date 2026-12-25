//go:build !windows

package backup

import (
	"os"
	"testing"
)

func makeUnreadable(t *testing.T, path string) (release func()) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root puede leer todo")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.Chmod(path, 0644) }
}
