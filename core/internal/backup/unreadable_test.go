package backup

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func resticStore(t *testing.T) Store {
	t.Helper()
	binary := os.Getenv("MSM_TEST_RESTIC")
	if binary == "" {
		t.Skip("falta MSM_TEST_RESTIC")
	}
	if binary == "1" {
		binary = filepath.Join(t.TempDir(), BinaryName())
		if err := Install(binary); err != nil {
			t.Fatal(err)
		}
	}
	return Store{Binary: binary, Root: t.TempDir(), Name: "mi", JarName: "server.jar"}
}

func TestUnreadableFiles(t *testing.T) {
	store := resticStore(t)
	t.Parallel()
	dir := server(t)
	const database = "plugins/LuckPerms/luckperms.mv.db"
	write(t, dir, database, "permisos")
	if _, err := store.Create(dir, CreateOptions{Kind: KindManual}, nil); err != nil {
		t.Fatal(err)
	}
	copies, err := store.List()
	if err != nil || len(copies) != 1 {
		t.Fatalf("got %v (%v)", copies, err)
	}
	complete := copies[0].ID

	release := makeUnreadable(t, filepath.Join(dir, filepath.FromSlash(database)))
	skipped, err := store.Create(dir, CreateOptions{Kind: KindScheduled, Live: true}, nil)
	if err != nil || !slices.Equal(skipped, []string{database}) {
		t.Fatalf("got %v (%v)", skipped, err)
	}
	// lo que hay ahora no se puede guardar: restaurar lo perderia
	write(t, dir, "server.properties", "motd=nuevo")
	if _, err := store.Restore(complete, dir, RestoreOptions{SkipMissing: true}, nil); codeOf(err) != CodeIncomplete {
		t.Errorf("got %v", err)
	}
	if got := read(dir, "server.properties"); got != "motd=nuevo" {
		t.Errorf("no tenia que cambiar nada: %q", got)
	}
	copies, err = store.List()
	if err != nil || len(copies) != 2 || !slices.Equal(copies[0].Skipped, []string{database}) {
		t.Fatalf("got %+v (%v)", copies, err)
	}

	release()
	write(t, dir, database, "permisos nuevos")
	if _, err := store.Restore(copies[0].ID, dir, RestoreOptions{SkipMissing: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(dir, database); got != "permisos nuevos" {
		t.Errorf("lo que le faltaba a la copia se deja como esta: %q", got)
	}
}
