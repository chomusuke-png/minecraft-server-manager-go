package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddonLifecycle(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, KindMods, "sodium.jar", strings.NewReader("jar")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "zoom.jar.disabled"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "notas.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	addons, err := List(dir, KindMods)
	if err != nil || len(addons) != 2 || addons[0].Name != "sodium.jar" || !addons[0].Enabled || addons[1].Name != "zoom.jar" || addons[1].Enabled {
		t.Fatalf("got %+v, %v", addons, err)
	}

	if err := SetEnabled(dir, KindMods, "sodium.jar", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "sodium.jar.disabled")); err != nil {
		t.Error("deberia quedar como .disabled")
	}

	// activarlo a mano lo protege del escaneo de mods de cliente
	if err := SetEnabled(dir, KindMods, "zoom.jar", true); err != nil {
		t.Fatal(err)
	}
	if !loadWhitelist(dir)["zoom"] {
		t.Error("deberia agregarse a mods_whitelist.txt")
	}
	if err := SetEnabled(dir, KindMods, "zoom.jar", true); err != nil {
		t.Fatal(err)
	}
	whitelist, _ := os.ReadFile(whitelistPath(dir))
	if strings.Count(string(whitelist), "zoom.jar") != 1 {
		t.Errorf("no deberia repetirse en la whitelist: %s", whitelist)
	}

	if err := Remove(dir, KindMods, "sodium.jar"); err != nil {
		t.Fatal(err)
	}
	if addons, _ := List(dir, KindMods); len(addons) != 1 {
		t.Errorf("got %+v", addons)
	}
}

func TestSaveReplacesDisabledCopy(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "plugins"), 0755)
	os.WriteFile(filepath.Join(dir, "plugins", "essentials.jar.disabled"), []byte("vieja"), 0644)

	if err := Save(dir, KindPlugins, "essentials.jar", strings.NewReader("nueva")); err != nil {
		t.Fatal(err)
	}
	addons, _ := List(dir, KindPlugins)
	if len(addons) != 1 || !addons[0].Enabled {
		t.Errorf("deberia quedar una sola, activa: %+v", addons)
	}
}

func TestAddonNamesStayInsideTheFolder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../evil.jar", `..\evil.jar`, "sub/x.jar", "C:x.jar", ".hidden.jar", "virus.exe", ""} {
		if err := Save(dir, KindPlugins, name, strings.NewReader("x")); err == nil {
			t.Errorf("%q deberia rechazarse", name)
		}
	}
	if err := Remove(dir, KindPlugins, "../../instance.json"); err == nil {
		t.Error("no deberia poder borrar afuera")
	}
}

func TestKindsFor(t *testing.T) {
	if got := KindsFor("paper"); len(got) != 1 || got[0] != KindPlugins {
		t.Errorf("got %v", got)
	}
	if got := KindsFor("arclight"); len(got) != 2 {
		t.Errorf("got %v", got)
	}
	if got := KindsFor("vanilla"); len(got) != 0 {
		t.Errorf("vanilla no acepta extensiones, got %v", got)
	}
}
