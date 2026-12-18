package backup

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/properties"
)

func zipEntries(t *testing.T, path string) []string {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var names []string
	for _, file := range reader.File {
		names = append(names, file.Name)
	}
	sort.Strings(names)
	return names
}

func TestBackupFollowsLevelName(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "server.properties"), "level-name=survival\n")
	writeFile(t, filepath.Join(serverDir, "survival", "level.dat"), "s")
	writeFile(t, filepath.Join(serverDir, "survival_nether", "level.dat"), "n")
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "viejo, no deberia entrar")

	name, err := New(serverDir, "mi_server", 7, 3).Create()
	if err != nil || name == "" {
		t.Fatalf("got %q, %v", name, err)
	}
	entries := zipEntries(t, filepath.Join(dirFor("mi_server"), name))
	if strings.Join(entries, ",") != "survival/level.dat,survival_nether/level.dat" {
		t.Errorf("deberia respaldar el mundo de level-name y nada mas, got %v", entries)
	}
}

func TestRestoreOldBackupAfterLevelNameChanged(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "server.properties"), "motd=hola\nlevel-name=world\n")
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "mundo viejo")
	writeFile(t, filepath.Join(serverDir, "world_the_end", "level.dat"), "end viejo")

	manager := New(serverDir, "mi_server", 7, 3)
	old, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}

	// despues alguien cambia de mundo desde el panel
	if err := properties.Set(serverDir, map[string]string{"level-name": "creativo"}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(serverDir, "creativo", "level.dat"), "mundo nuevo")

	safety, err := manager.Restore(old)
	if err != nil {
		t.Fatal(err)
	}

	if level, _ := properties.Value(serverDir, "level-name"); level != "world" {
		t.Errorf("deberia apuntar level-name al mundo restaurado, got %q", level)
	}
	if got, _ := os.ReadFile(filepath.Join(serverDir, "world", "level.dat")); string(got) != "mundo viejo" {
		t.Errorf("got %q", got)
	}
	if _, err := os.Stat(filepath.Join(serverDir, "creativo")); !os.IsNotExist(err) {
		t.Error("el mundo actual deberia reemplazarse")
	}
	if entries := zipEntries(t, filepath.Join(dirFor("mi_server"), safety)); len(entries) != 1 || entries[0] != "creativo/level.dat" {
		t.Errorf("el backup de seguridad deberia tener el mundo que se reemplazo, got %v", entries)
	}
	if motd, _ := properties.Value(serverDir, "motd"); motd != "hola" {
		t.Error("no deberia tocar el resto de server.properties")
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0755)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, _ := writer.Create(name)
		entry.Write([]byte(content))
	}
	writer.Close()
	file.Close()
}

func TestRestoreRejectsZipsThatAreNotJustAWorld(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "world", "level.dat"), "original")
	manager := New(serverDir, "mi_server", 7, 3)

	cases := map[string]map[string]string{
		"un plugin":         {"world/level.dat": "x", "plugins/virus.jar": "x"},
		"un archivo suelto": {"world/level.dat": "x", "server.jar": "x"},
		"dos mundos":        {"world/level.dat": "x", "otro/level.dat": "x"},
		"una carpeta rara":  {"config/x.yml": "x"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			writeZip(t, filepath.Join(dirFor("mi_server"), "20261218_150405.zip"), files)
			_, err := manager.Restore("20261218_150405.zip")
			var translatable *i18n.Error
			if !errors.As(err, &translatable) || translatable.Code != "backup.invalid_entry" {
				t.Fatalf("got %v", err)
			}
			if got, _ := os.ReadFile(filepath.Join(serverDir, "world", "level.dat")); string(got) != "original" {
				t.Error("el mundo no deberia tocarse")
			}
		})
	}
}

func TestInvalidLevelNameIsNotBackedUp(t *testing.T) {
	t.Chdir(t.TempDir())
	serverDir := filepath.Join("instances", "mi_server")
	writeFile(t, filepath.Join(serverDir, "server.properties"), "level-name=../../config\n")

	_, err := New(serverDir, "mi_server", 7, 3).Create()
	var translatable *i18n.Error
	if !errors.As(err, &translatable) || translatable.Code != "backup.level_name_unsupported" {
		t.Errorf("got %v", err)
	}
}

func TestLevelNameDefault(t *testing.T) {
	if got, err := LevelName(t.TempDir()); got != "world" || err != nil {
		t.Errorf("sin server.properties deberia ser world, got %q %v", got, err)
	}
}
