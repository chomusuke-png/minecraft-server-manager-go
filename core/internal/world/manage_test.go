package world

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/properties"
)

func put(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0755)
		if err := os.WriteFile(path, []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func tree(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			name, _ := filepath.Rel(dir, path)
			found = append(found, filepath.ToSlash(name))
		}
		return nil
	})
	return found
}

func names(t *testing.T, dir string) string {
	t.Helper()
	worlds, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, each := range worlds {
		name := each.Name
		if each.Active {
			name += "*"
		}
		if !each.Exists {
			name += "?"
		}
		out = append(out, name)
	}
	return strings.Join(out, " ")
}

func code(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}

func zipOf(t *testing.T, names ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "subido.zip")
	file, _ := os.Create(path)
	out := zip.NewWriter(file)
	for _, name := range names {
		w, _ := out.Create(name)
		io.WriteString(w, name)
	}
	out.Close()
	file.Close()
	return path
}

func importZip(dir, path string, apart bool) error {
	return Import(dir, path, ImportOptions{Filename: "Mi mundo ñandú.zip", Apart: apart, Progress: func(int64, int64) {}})
}

func TestListGroupsDimensionsAndMarksTheActive(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "server.properties", "plugins/a.jar", "survival/level.dat", "survival_nether/level.dat", "survival_nether/DIM-1/region/a", "creativo/level.dat")
	if got := names(t, dir); got != "world*? creativo survival" {
		t.Errorf("got %q", got)
	}
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("level-name=survival\n"), 0644)
	if got := names(t, dir); got != "survival* creativo" {
		t.Errorf("got %q", got)
	}
	for _, outside := range []string{"../otra", ".", "C:/x", `a\\..\\..`} {
		os.WriteFile(filepath.Join(dir, "server.properties"), []byte("level-name="+outside+"\n"), 0644)
		if got := names(t, dir); got != "creativo survival" {
			t.Errorf("%s: got %q", outside, got)
		}
	}
}

func TestListReadsTheDetails(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "world", "level.dat"), compound("", compound("Data",
		long("LastPlayed", 1700000000000),
		compound("Version", tag(tagString, "Name", append(binary.BigEndian.AppendUint16(nil, 6), "1.21.1"...)...)),
	)))
	worlds, err := List(dir)
	if err != nil || len(worlds) != 1 || worlds[0].Version != "1.21.1" || worlds[0].LastPlayed == nil || worlds[0].LastPlayed.UnixMilli() != 1700000000000 || worlds[0].Bytes == 0 {
		t.Errorf("got %+v %v", worlds, err)
	}
}

func TestCreateUseRenameAndDelete(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "world/level.dat", "world_nether/DIM-1/a", "world_the_end/DIM1/a", "plugins/a.jar")
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=x\nlevel-seed=9\n"), 0644)

	if err := Create(dir, "nuevo", " hola:ñ ", "minecraft:flat"); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(text), `level-seed=hola\:\u00F1`) || !strings.Contains(string(text), `level-type=minecraft\:flat`) {
		t.Errorf("got %s", text)
	}
	if got := names(t, dir); got != "nuevo*? world" {
		t.Errorf("got %q", got)
	}
	if err := Use(dir, "world"); err != nil || names(t, dir) != "world*" {
		t.Errorf("got %v %q", err, names(t, dir))
	}
	for _, name := range []string{"", "..", "a/b", "a b", "plugins", "Mods", "x_nether", "x.", ".msm-x", strings.Repeat("a", 49)} {
		if err := Rename(dir, "world", name); code(err) != CodeNameInvalid {
			t.Errorf("%q: got %v", name, err)
		}
	}
	if err := Rename(dir, "world", "viejo"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); got != "viejo*" || !isDir(filepath.Join(dir, "viejo_nether")) || !isDir(filepath.Join(dir, "viejo_the_end")) {
		t.Errorf("got %q %v", got, tree(t, dir))
	}
	for _, name := range []string{"plugins", "../x", "nada"} {
		if err := Delete(dir, name); code(err) != CodeNotFound {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := Delete(dir, "viejo"); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir); !slices.Equal(got, []string{"plugins/a.jar", "server.properties"}) {
		t.Errorf("got %v", got)
	}
}

func TestUseKeepsNamesThatNeedEscaping(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "Mi montaña/level.dat")
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=x\n"), 0644)
	if err := Use(dir, "Mi montaña"); err != nil || names(t, dir) != "Mi montaña*" {
		t.Errorf("got %v %q", err, names(t, dir))
	}
	if raw, _ := properties.Value(dir, "level-name"); raw != `Mi monta\u00F1a` {
		t.Errorf("got %q", raw)
	}
}

func TestImport(t *testing.T) {
	paper := []string{"srv/world/level.dat", "srv/world/region/a", "srv/world/session.lock", "srv/world_nether/level.dat", "srv/world_nether/DIM-1/region/a", "srv/plugins/x.jar"}
	for _, test := range []struct {
		name  string
		files []string
		apart bool
		want  []string
	}{
		{"suelto", []string{"level.dat", "region/a", "DIM-1/region/a"}, true, []string{"Mi_mundo_and/DIM-1/region/a", "Mi_mundo_and/level.dat", "Mi_mundo_and/region/a"}},
		{"paper a paper", paper, true, []string{"world/level.dat", "world/region/a", "world_nether/DIM-1/region/a", "world_nether/level.dat"}},
		{"paper a fabric", paper, false, []string{"world/DIM-1/region/a", "world/level.dat", "world/region/a"}},
		{"dos y con barras de windows", []string{`uno\level.dat`, `dos\level.dat`, `dos\data\level.dat`}, true, []string{"dos/data/level.dat", "dos/level.dat", "uno/level.dat"}},
		{"nombre reservado", []string{"plugins/level.dat", "plugins/malo.jar"}, true, []string{"plugins_1/level.dat", "plugins_1/malo.jar"}},
	} {
		dir := t.TempDir()
		if err := importZip(dir, zipOf(t, test.files...), test.apart); err != nil {
			t.Errorf("%s: %v", test.name, err)
		}
		if got := tree(t, dir); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v", test.name, got)
		}
	}
}

func TestImportDoesNotTouchWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "world_nether/DIM-1/a")
	if err := importZip(dir, zipOf(t, "world/level.dat"), true); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir); !slices.Equal(got, []string{"world-2/level.dat", "world_nether/DIM-1/a"}) {
		t.Errorf("got %v", got)
	}
}

func TestImportRejects(t *testing.T) {
	notZip := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(notZip, []byte("Rar!"), 0644)
	for path, want := range map[string]string{
		notZip:                CodeNotZip,
		zipOf(t, "leeme.txt"): CodeNoWorld,
		zipOf(t, "level.dat", "levelname.txt", "db/CURRENT"):  CodeBedrock,
		zipOf(t, "world/level.dat", "world/../../afuera.txt"): "file.path_invalid",
		zipOf(t, "world/level.dat", "world/a:b"):              "file.path_invalid",
	} {
		dir := t.TempDir()
		if err := importZip(dir, path, true); code(err) != want {
			t.Errorf("got %v, want %s", err, want)
		}
		if left := tree(t, dir); len(left) != 0 {
			t.Errorf("%s: quedo %v", want, left)
		}
	}
}

func export(t *testing.T, dir, name string, apart bool) []string {
	t.Helper()
	var out bytes.Buffer
	if err := Export(dir, name, apart, func() io.Writer { return &out }, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, file := range archive.File {
		in, _ := file.Open()
		text, _ := io.ReadAll(in)
		found = append(found, file.Name+"="+string(text))
	}
	return found
}

func TestExportPutsTheDimensionsInside(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "world/level.dat", "world/session.lock", "world/DIM-1/viejo", "world_nether/level.dat", "world_nether/DIM-1/a", "world_the_end/DIM1/a")
	if got := export(t, dir, "world", true); !slices.Equal(got, []string{"world/level.dat=world/level.dat", "world/DIM-1/a=world_nether/DIM-1/a", "world/DIM1/a=world_the_end/DIM1/a"}) {
		t.Errorf("got %v", got)
	}
	if got := export(t, dir, "world", false); !slices.Contains(got, "world/DIM-1/viejo=world/DIM-1/viejo") || slices.Contains(got, "world/DIM-1/a=world_nether/DIM-1/a") {
		t.Errorf("got %v", got)
	}
}
