package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/i18n"
)

func code(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}

// tree arma una instancia con un secreto en la carpeta de al lado
func tree(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "mia")
	os.MkdirAll(filepath.Join(dir, "world", "region"), 0755)
	os.MkdirAll(filepath.Join(dir, "plugins"), 0755)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("a=1\r\nb=2\r\n"), 0644)
	os.WriteFile(filepath.Join(dir, "Bukkit.yml"), []byte("x: 1\n"), 0644)
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("PK\x00\x01"), 0644)
	os.WriteFile(filepath.Join(dir, lockFile), []byte("{}"), 0644)
	os.WriteFile(filepath.Join(base, "secreto.txt"), []byte("afuera"), 0644)
	return dir
}

func TestNothingLeavesTheInstance(t *testing.T) {
	dir := tree(t)
	bad := []string{"..", "../secreto.txt", "world/../../secreto.txt", "/etc/passwd", `..\secreto.txt`, `C:\Windows`, "C:/Windows",
		"world/", "./world", "server.properties:oculto", "server.properties.", "a\x00b", "world//region"}

	// un enlace que apunta afuera. en Windows crear uno pide permisos
	if err := os.Symlink(filepath.Join(filepath.Dir(dir), "secreto.txt"), filepath.Join(dir, "enlace")); err == nil {
		bad = append(bad, "enlace")
	}
	if err := os.Symlink(filepath.Dir(dir), filepath.Join(dir, "carpeta")); err == nil {
		bad = append(bad, "carpeta/secreto.txt")
	}

	for _, name := range bad {
		if text, err := ReadText(dir, name); err == nil {
			t.Errorf("leyo %q: %q", name, text.Content)
		}
		if _, err := WriteText(dir, name, "roto", time.Time{}); err == nil {
			t.Errorf("escribio %q", name)
		}
		if name != "enlace" {
			if err := Remove(dir, name); err == nil {
				t.Errorf("borro %q", name)
			}
		}
		if err := Save(dir, name, "x.txt", strings.NewReader("x"), true); err == nil {
			t.Errorf("subio a %q", name)
		}
	}
	if _, err := List(dir, ".."); err == nil {
		t.Error("listo la carpeta de afuera")
	}
	if got, _ := os.ReadFile(filepath.Join(filepath.Dir(dir), "secreto.txt")); string(got) != "afuera" {
		t.Errorf("toco el archivo de afuera: %q", got)
	}
}

func TestListPutsFoldersFirst(t *testing.T) {
	entries, err := List(tree(t), "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	if got := strings.Join(names, " "); got != "plugins world Bukkit.yml instance.lock server.jar server.properties" {
		t.Errorf("got %s", got)
	}
	if !entries[0].Dir || entries[2].Dir || entries[2].Size != 5 {
		t.Errorf("got %+v", entries)
	}
	if _, err := List(tree(t), "nada"); code(err) != CodeNotFound {
		t.Errorf("got %v", err)
	}
}

func TestReadAndWriteText(t *testing.T) {
	dir := tree(t)
	text, err := ReadText(dir, "server.properties")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := WriteText(dir, "server.properties", "a=1\nb=3\n", text.Modified)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Content != "a=1\r\nb=3\r\n" {
		t.Errorf("deberia conservar los saltos de linea de Windows: %q", saved.Content)
	}

	// el servidor lo cambio mientras estaba abierto en el panel
	os.Chtimes(filepath.Join(dir, "server.properties"), time.Time{}, saved.Modified.Add(time.Second))
	if _, err := WriteText(dir, "server.properties", "piso", saved.Modified); code(err) != CodeChanged {
		t.Errorf("got %v", err)
	}

	os.WriteFile(filepath.Join(dir, "grande.log"), []byte(strings.Repeat("a", MaxTextBytes+1)), 0644)
	for name, want := range map[string]string{"server.jar": CodeNotText, "grande.log": CodeTooLarge, "nada.txt": CodeNotFound, "world": ""} {
		if _, err := ReadText(dir, name); err == nil || (want != "" && code(err) != want) {
			t.Errorf("%s: got %v, quiero %s", name, err, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".msm-*")); len(left) != 0 {
		t.Errorf("quedaron temporales: %v", left)
	}
}

func TestSaveDoesNotOverwriteUnlessAsked(t *testing.T) {
	dir := tree(t)
	if err := Save(dir, "world", "nuevo.dat", strings.NewReader("1"), false); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, "", "Bukkit.yml", strings.NewReader("2"), false); code(err) != CodeExists {
		t.Errorf("got %v", err)
	}
	if err := Save(dir, "", "Bukkit.yml", strings.NewReader("2"), true); err != nil {
		t.Error(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Bukkit.yml")); string(got) != "2" {
		t.Errorf("got %q", got)
	}
	// una carpeta nunca se reemplaza por un archivo
	if err := Save(dir, "", "world", strings.NewReader("x"), true); code(err) != CodeExists {
		t.Errorf("got %v", err)
	}
}

func TestTheLockAndTheRootAreProtected(t *testing.T) {
	dir := tree(t)
	for _, name := range []string{"", lockFile, "INSTANCE.LOCK"} {
		if err := Remove(dir, name); code(err) != CodeProtected {
			t.Errorf("borrar %q: got %v", name, err)
		}
	}
	if err := Save(dir, "", lockFile, strings.NewReader("{}"), true); code(err) != CodeProtected {
		t.Errorf("got %v", err)
	}
	if err := Remove(dir, "world"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "world")); !os.IsNotExist(err) {
		t.Error("deberia borrar la carpeta con lo que tiene")
	}
}

func TestSizeAddsEveryFolder(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "world", "region"), 0755)
	os.WriteFile(filepath.Join(dir, "a"), make([]byte, 10), 0644)
	os.WriteFile(filepath.Join(dir, "world", "region", "b"), make([]byte, 300), 0644)
	// un enlace a la propia carpeta la contaria sin fin
	_ = os.Symlink(dir, filepath.Join(dir, "world", "vuelta"))

	if size, err := Size(dir); err != nil || size != 310 {
		t.Errorf("got %d %v", size, err)
	}
	if _, err := Size(filepath.Join(dir, "nada")); err == nil {
		t.Error("deberia avisar que la carpeta no existe")
	}
}
