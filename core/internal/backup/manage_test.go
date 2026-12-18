package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCreateListRestoreAndDelete(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "original")
	writeFile(t, filepath.Join(serverDir, "world_nether", "DIM-1", "r.0.0.mca"), "nether")

	manager := New(serverDir, "mi_server", 7, 3)
	name, err := manager.Create()
	if err != nil || name == "" {
		t.Fatalf("got %q, %v", name, err)
	}

	backups, err := List("mi_server")
	if err != nil || len(backups) != 1 || backups[0].Name != name || backups[0].Size == 0 {
		t.Fatalf("got %+v, %v", backups, err)
	}

	// el mundo cambia y aparece una carpeta que el backup no tenia
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "roto")
	writeFile(t, filepath.Join(serverDir, "world_the_end", "x"), "end")

	safety, err := manager.Restore(name)
	if err != nil {
		t.Fatal(err)
	}
	if safety == "" || safety == name {
		t.Errorf("deberia haber respaldado el mundo actual antes, got %q", safety)
	}
	got, _ := os.ReadFile(filepath.Join(serverDir, "world", "level.dat"))
	if string(got) != "original" {
		t.Errorf("no restauro el mundo: %q", got)
	}
	if _, err := os.Stat(filepath.Join(serverDir, "world_the_end")); !os.IsNotExist(err) {
		t.Error("deberia quedar exactamente el mundo del backup")
	}
	if _, err := os.Stat(filepath.Join(serverDir, "world_nether", "DIM-1", "r.0.0.mca")); err != nil {
		t.Error("deberia restaurar todas las dimensiones")
	}

	if err := Delete("mi_server", safety); err != nil {
		t.Fatal(err)
	}
	if backups, _ := List("mi_server"); len(backups) != 1 {
		t.Errorf("got %+v", backups)
	}
}

func TestCreateWithoutWorld(t *testing.T) {
	t.Chdir(t.TempDir())
	name, err := New(filepath.Join("instances", "vacia"), "vacia", 7, 3).Create()
	if err != nil || name != "" {
		t.Errorf("sin mundo no hay nada que respaldar, got %q %v", name, err)
	}
}

func TestPathRejectsNamesOutsideBackups(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"../config.json", "..\\x.zip", "otro.zip", "20261218_150405.zip"} {
		if _, err := Path("mi_server", name); err == nil {
			t.Errorf("%q deberia rechazarse", name)
		}
	}
}

func TestRestoreRejectsZipWithEntriesOutsideTheWorld(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "original")

	dir := dirFor("mi_server")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	file, _ := os.Create(filepath.Join(dir, "20261218_150405.zip"))
	writer := zip.NewWriter(file)
	entry, _ := writer.Create("../../config.json")
	entry.Write([]byte("pisado"))
	writer.Close()
	file.Close()

	if _, err := New(serverDir, "mi_server", 7, 3).Restore("20261218_150405.zip"); err == nil {
		t.Fatal("deberia rechazar el zip")
	}
	got, _ := os.ReadFile(filepath.Join(serverDir, "world", "level.dat"))
	if string(got) != "original" {
		t.Error("el mundo no deberia tocarse si el zip es invalido")
	}
	if _, err := os.Stat("config.json"); err == nil {
		t.Error("no deberia escribir afuera de la instancia")
	}
}

func TestUniqueNameStopsOnErrorsOtherThanMissing(t *testing.T) {
	dir := t.TempDir()
	notADir := filepath.Join(dir, "archivo")
	os.WriteFile(notADir, []byte("x"), 0644)

	done := make(chan string, 1)
	go func() { done <- uniqueName(notADir, "20261218_150405") }()
	select {
	case name := <-done:
		if name != "20261218_150405.zip" {
			t.Errorf("got %q", name)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("uniqueName no termino: el bucle no corta con errores que no son 'no existe'")
	}

	os.WriteFile(filepath.Join(dir, "20261218_150405.zip"), nil, 0644)
	if got := uniqueName(dir, "20261218_150405"); got != "20261218_150405_2.zip" {
		t.Errorf("con uno ya hecho en ese segundo deberia agregar _2, got %q", got)
	}
}
