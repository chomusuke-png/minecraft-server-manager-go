package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
)

// lo que haya configurado en el equipo no tiene que afectar
func TestMain(m *testing.M) {
	os.Setenv("RESTIC_PASSWORD", "otra")
	os.Setenv("RESTIC_REPOSITORY", "otro")
	os.Exit(m.Run())
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return "(no esta)"
	}
	return string(data)
}

func pluginJar(t *testing.T, name, version string) string {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	entry, err := writer.Create("plugin.yml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(entry, "name: "+name+"\nversion: "+version+"\n")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

// server arma una instancia con un plugin de Hangar, uno subido a mano y un mundo
func server(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "mi[server]")
	write(t, dir, "server.jar", "jar viejo")
	write(t, dir, "libraries/a.jar", "libreria")
	write(t, dir, "logs/latest.log", "registro")
	write(t, dir, "instance.lock", "{}")
	write(t, dir, "server.properties", "motd=hola")
	write(t, dir, "world/region/r.0.0.mca", strings.Repeat("bloques", 1000))
	write(t, dir, "world/session.lock", "x")
	write(t, dir, "plugins/Chunky/config.yml", "radio: 100")
	write(t, dir, "plugins/chunky.jar.disabled", pluginJar(t, "Chunky", "1.4"))
	write(t, dir, "plugins/propio.jar", pluginJar(t, "Propio", "0.1"))
	if err := instance.SaveMeta(dir, instance.InstanceMeta{LoaderType: "paper", MCVersion: "1.21.1", LoaderVersion: "133"}); err != nil {
		t.Fatal(err)
	}
	sum, err := mods.Checksum(filepath.Join(dir, "plugins", "chunky.jar.disabled"))
	if err != nil {
		t.Fatal(err)
	}
	if err := mods.RememberOrigins(dir, map[string]mods.Origin{"Chunky": {Source: "hangar", ID: "7", Version: "9", SHA256: sum}}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSourcesLeaveOutWhatCanBeRecovered(t *testing.T) {
	dir := server(t)
	manifest, err := describe(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Addons) != 2 || manifest.LoaderVersion != "133" {
		t.Fatalf("got %+v", manifest)
	}
	chunky, own := manifest.Addons[0], manifest.Addons[1]
	if chunky.Saved || chunky.path() != "plugins/chunky.jar.disabled" || chunky.Title != "Chunky" || chunky.Version != "1.4" || chunky.Origin == nil {
		t.Errorf("el de Hangar va solo en la lista: %+v", chunky)
	}
	if !own.Saved || own.Origin != nil {
		t.Errorf("el subido a mano se guarda: %+v", own)
	}

	write(t, dir, "bluemap/web/maps/world/tiles/0/x0/z0.prbm.gz", "dibujo")
	list, err := sources(dir, "server.jar", true, []string{chunky.path()})
	want := []string{"instance.json", "msm_plugins.json", "plugins/Chunky", "plugins/propio.jar", "server.properties", "world"}
	if err != nil || !slices.Equal(list, want) {
		t.Errorf("got %v (%v), want %v", list, err, want)
	}

	// sin saber que servidor es no se podria volver a instalar
	list, err = sources(dir, "server.jar", false, nil)
	if err != nil || !slices.Contains(list, "server.jar") || !slices.Contains(list, "libraries") || slices.Contains(list, "logs") {
		t.Errorf("got %v (%v)", list, err)
	}
}

func TestAChangedJarIsSaved(t *testing.T) {
	dir := server(t)
	write(t, dir, "plugins/chunky.jar.disabled", pluginJar(t, "Chunky", "2.0-propia"))
	manifest, err := describe(dir)
	if err != nil || !manifest.Addons[0].Saved {
		t.Errorf("ya no es el de Hangar, hay que guardarlo: %+v (%v)", manifest.Addons, err)
	}
}

func TestSwapUndoesEverythingWhenItFails(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "world/level.dat", "actual")
	write(t, dir, "server.properties", "actual")
	work := filepath.Join(dir, workPrefix+"restore-x")
	staged := filepath.Join(work, "files")
	write(t, staged, "world/level.dat", "de la copia")

	// la carpeta donde se aparta lo viejo no se puede crear
	if undone, err := (Store{}).swap(dir, staged, filepath.Join(work, "no", "existe"), true); err == nil || !undone {
		t.Fatalf("got %v %v", undone, err)
	}
	if read(dir, "world/level.dat") != "actual" || read(dir, "server.properties") != "actual" {
		t.Error("no deberia tocar nada")
	}
}

func TestTagsKeepAnyText(t *testing.T) {
	original := Copy{Kind: KindManual, Note: "antes, de = borrar & \"todo\" ñ", LoaderType: "arclight", MCVersion: "1.21.1", LoaderVersion: "neoforge-1.0"}
	var tags []string
	for _, arg := range original.tags() {
		if arg != "--tag" {
			if strings.Contains(arg, ",") {
				t.Errorf("restic separa con comas: %q", arg)
			}
			tags = append(tags, arg)
		}
	}
	var got Copy
	got.applyTags(append(tags, skippedTags([]string{"plugins/a, b.db"})...))
	if got.Note != original.Note || got.LoaderVersion != original.LoaderVersion || !slices.Equal(got.Skipped, []string{"plugins/a, b.db"}) {
		t.Errorf("got %+v", got)
	}
}

func codeOf(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}

func TestExcessOnlyTakesOldAutomaticCopies(t *testing.T) {
	copies := []Copy{
		{ID: "a", Kind: KindScheduled}, {ID: "b", Kind: KindManual}, {ID: "c", Kind: KindBeforeInstall},
		{ID: "d", Kind: KindScheduled}, {ID: "e", Kind: KindScheduled, Pinned: true}, {ID: "f", Kind: KindScheduled},
		{ID: "g", Kind: KindManual}, {ID: "h", Kind: KindBeforeInstall}, {ID: "i"},
	}
	if got := excess(copies, 1); !slices.Equal(got, []string{"d", "f", "h"}) {
		t.Errorf("got %v", got)
	}
}

// TestWithRestic usa el restic de verdad: lo baja, o usa el de MSM_TEST_RESTIC
// si es una ruta
func TestWithRestic(t *testing.T) {
	binary := os.Getenv("MSM_TEST_RESTIC")
	if binary == "" {
		t.Skip("falta MSM_TEST_RESTIC")
	}
	t.Parallel()
	if binary == "1" {
		binary = filepath.Join(t.TempDir(), BinaryName())
		if err := Install(binary); err != nil {
			t.Fatal(err)
		}
	}

	dir := server(t)
	store := Store{Binary: binary, Root: filepath.Join(t.TempDir(), "copias"), Name: "mi", JarName: "server.jar"}
	if err := store.Create(dir, CreateOptions{Kind: KindManual}, nil); codeOf(err) != CodeFolderMissing {
		t.Fatalf("sin la carpeta no deberia empezar de cero: %v", err)
	}
	if err := os.MkdirAll(store.Root, 0755); err != nil {
		t.Fatal(err)
	}

	var reported int64
	progress := func(done, _ int64) { reported = max(reported, done) }
	if err := store.Create(dir, CreateOptions{Kind: KindManual, Note: "la primera, buena", Live: true}, progress); err != nil {
		t.Fatal(err)
	}
	copies, err := store.List()
	if err != nil || len(copies) != 1 || copies[0].Note != "la primera, buena" || copies[0].MCVersion != "1.21.1" || copies[0].Size == 0 {
		t.Fatalf("got %+v (%v)", copies, err)
	}
	if read(dir, manifestFile) != "(no esta)" {
		t.Error("la lista no deberia quedar en la instancia")
	}
	first := copies[0].ID

	// si el servidor se cayo en el medio, no queda ninguna copia
	fallen := errors.New("se cayo")
	if err := store.Create(dir, CreateOptions{Check: func() error { return fallen }}, nil); !errors.Is(err, fallen) {
		t.Errorf("got %v", err)
	}
	if copies, _ := store.List(); len(copies) != 1 {
		t.Errorf("la copia fallida se descarta: %+v", copies)
	}

	var archive bytes.Buffer
	if err := store.Archive(context.Background(), first, func(Copy) io.Writer { return &archive }); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range reader.File {
		names = append(names, strings.TrimPrefix(file.Name, "/"))
	}
	for _, wanted := range []string{"world/region/r.0.0.mca", "plugins/propio.jar", "msm_backup.json"} {
		if !slices.Contains(names, wanted) {
			t.Errorf("falta %s en el zip: %v", wanted, names)
		}
	}
	if slices.Contains(names, "world/session.lock") || slices.Contains(names, "plugins/chunky.jar.disabled") {
		t.Errorf("sobran archivos en el zip: %v", names)
	}

	// se rompe todo
	chunky := read(dir, "plugins/chunky.jar.disabled")
	write(t, dir, "world/region/r.0.0.mca", "roto")
	write(t, dir, "world/region/r.9.9.mca", "nuevo")
	write(t, dir, "plugins/otro.jar", "x")
	write(t, dir, "server.jar", "jar nuevo")
	write(t, dir, "logs/latest.log", "registro nuevo")
	_ = os.Remove(filepath.Join(dir, "plugins", "chunky.jar.disabled"))

	unavailable := RestoreOptions{Fetch: func(Addon, string) error { return errors.New("sin internet") }}
	if _, err := store.Restore(first, dir, unavailable, progress); codeOf(err) != CodePluginsUnavailable {
		t.Errorf("got %v", err)
	}
	if read(dir, "world/region/r.0.0.mca") != "roto" {
		t.Error("si falta un plugin no se cambia nada")
	}

	restored := RestoreOptions{Fetch: func(addon Addon, destination string) error {
		if addon.File != "chunky.jar" || addon.Origin.Version != "9" {
			t.Errorf("got %+v", addon)
		}
		return os.WriteFile(destination, []byte(chunky), 0644)
	}}
	if _, err := store.Restore(first, dir, restored, progress); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"world/region/r.0.0.mca":      strings.Repeat("bloques", 1000),
		"world/region/r.9.9.mca":      "(no esta)",
		"plugins/otro.jar":            "(no esta)",
		"plugins/Chunky/config.yml":   "radio: 100",
		"plugins/chunky.jar.disabled": chunky,
		"server.jar":                  "jar nuevo",
		"libraries/a.jar":             "libreria",
		"logs/latest.log":             "registro nuevo",
		"instance.lock":               "{}",
		manifestFile:                  "(no esta)",
	} {
		if got := read(dir, name); got != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), workPrefix) {
			t.Errorf("quedo %s", entry.Name())
		}
	}
	if reported == 0 {
		t.Log("restic termino antes de avisar el avance")
	}

	// la de antes de restaurar permite arrepentirse
	copies, err = store.List()
	if err != nil || len(copies) != 2 || copies[0].Kind != KindBeforeRestore {
		t.Fatalf("got %+v (%v)", copies, err)
	}
	if _, err := store.Restore(copies[0].ID, dir, restored, nil); err != nil {
		t.Fatal(err)
	}
	if read(dir, "world/region/r.9.9.mca") != "nuevo" || read(dir, "plugins/otro.jar") != "x" {
		t.Error("deberia volver a como estaba antes de restaurar")
	}

	// la automatica se borra sola al hacer otra, salvo que este fijada
	if changed, err := store.Changed(dir); err != nil || changed {
		// lo restaurado conserva sus fechas, y no hay nada mas nuevo
		t.Errorf("no cambio nada: %v (%v)", changed, err)
	}
	write(t, dir, "world/region/r.9.9.mca", "mas nuevo")
	if changed, err := store.Changed(dir); err != nil || !changed {
		t.Errorf("cambio un archivo: %v (%v)", changed, err)
	}
	if copies, err = store.List(); err != nil || len(copies) != 3 {
		t.Fatalf("got %+v (%v)", copies, err)
	}
	size := copies[1].Size
	if err := store.Pin(copies[1].ID, true); err != nil {
		t.Fatal(err)
	}
	if err := store.Clean(1); err != nil {
		t.Fatal(err)
	}
	if copies, err = store.List(); err != nil || len(copies) != 3 || !copies[1].Pinned || copies[1].Size != size || copies[1].Kind != KindBeforeRestore {
		t.Fatalf("la fijada se queda: %+v (%v)", copies, err)
	}
	if err := store.Pin(copies[1].ID, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(dir, CreateOptions{Kind: KindBeforeRestore}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Clean(1); err != nil {
		t.Fatal(err)
	}
	if copies, err = store.List(); err != nil || len(copies) != 2 || copies[1].ID != first {
		t.Fatalf("queda la ultima y la hecha a mano: %+v (%v)", copies, err)
	}

	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first, "../x", "--all"} {
		if err := store.Delete(id); codeOf(err) != CodeNotFound {
			t.Errorf("%s: got %v", id, err)
		}
	}
}

// lo que el servidor tenia tomado no esta en la copia: al restaurar se deja el
// actual en vez de perderlo
func TestSkippedFilesStayWhenRestoring(t *testing.T) {
	binary := os.Getenv("MSM_TEST_RESTIC")
	if binary == "" || binary == "1" {
		t.Skip("falta la ruta de restic en MSM_TEST_RESTIC")
	}
	t.Parallel()
	dir := server(t)
	store := Store{Binary: binary, Root: t.TempDir(), Name: "mi", JarName: "server.jar"}
	if err := store.Create(dir, CreateOptions{Kind: KindManual}, nil); err != nil {
		t.Fatal(err)
	}
	copies, _ := store.List()
	if err := store.markSkipped(copies[0].ID, []string{"plugins/LuckPerms/luckperms.mv.db"}); err != nil {
		t.Fatal(err)
	}
	copies, err := store.List()
	if err != nil || len(copies) != 1 || len(copies[0].Skipped) != 1 {
		t.Fatalf("got %+v (%v)", copies, err)
	}
	write(t, dir, "plugins/LuckPerms/luckperms.mv.db", "permisos")
	if _, err := store.Restore(copies[0].ID, dir, RestoreOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(dir, "plugins/LuckPerms/luckperms.mv.db"); got != "permisos" {
		t.Errorf("got %q", got)
	}
}
