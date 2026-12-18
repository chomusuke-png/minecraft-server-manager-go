package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
)

type fakeInstall struct {
	calls     int
	javaPath  string
	loader    string
	mcVersion string
	version   string
}

// stubNetwork reemplaza todo lo que sale a internet por respuestas fijas
func stubNetwork(t *testing.T) *fakeInstall {
	t.Helper()
	oldMC, oldLoader, oldBases, oldArclight := mcVersionsFor, loaderVersionsFor, arclightBasesFor, arclightVersionsFor
	oldMajor, oldJava, oldInstall := javaMajorFor, resolveJava, install
	t.Cleanup(func() {
		mcVersionsFor, loaderVersionsFor, arclightBasesFor, arclightVersionsFor = oldMC, oldLoader, oldBases, oldArclight
		javaMajorFor, resolveJava, install = oldMajor, oldJava, oldInstall
	})

	mcVersionsFor = func(loaderType string) (downloader.MCVersionList, error) {
		return downloader.MCVersionList{
			Stable: []string{"1.21.1", "1.20.1"},
			Known:  []string{"1.21.1", "1.21.1-rc1", "1.20.1"},
		}, nil
	}
	loaderVersionsFor = func(loaderType, mcVersion string) (downloader.LoaderVersionList, error) {
		return downloader.LoaderVersionList{Latest: "0.17.0", Stable: "0.16.9", Known: []string{"0.17.0", "0.16.9"}}, nil
	}
	arclightBasesFor = func(mcVersion string) ([]string, error) { return []string{"neoforge", "fabric"}, nil }
	arclightVersionsFor = func(mcVersion, base string) (downloader.LoaderVersionList, error) {
		return downloader.LoaderVersionList{Latest: base + "-2.0", Stable: base + "-1.0", Known: []string{base + "-2.0", base + "-1.0"}}, nil
	}
	javaMajorFor = func(string) int { return 21 }
	resolveJava = func(req java.Requirement, candidate string) (string, error) {
		return "runtimes/jdk-21/bin/java", nil
	}

	fake := &fakeInstall{}
	install = func(dir, javaPath, loaderType, mcVersion, loaderVersion string) (string, []string, error) {
		fake.calls++
		fake.javaPath, fake.loader, fake.mcVersion, fake.version = javaPath, loaderType, mcVersion, loaderVersion
		return loaderVersion, nil, nil
	}
	return fake
}

func TestResolveInstallFillsDefaults(t *testing.T) {
	stubNetwork(t)

	plan, err := ResolveInstall(InstallRequest{LoaderType: "fabric"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.MCVersion != "1.21.1" || plan.LoaderVersion != "0.16.9" {
		t.Errorf("deberia tomar la release mas nueva y el loader estable, got %+v", plan)
	}
}

func TestResolveInstallRejectsUnknownVersions(t *testing.T) {
	stubNetwork(t)

	_, err := ResolveInstall(InstallRequest{LoaderType: "fabric", MCVersion: "1.21.2"})
	if err == nil || !strings.Contains(err.Error(), "1.21.1") {
		t.Errorf("deberia rechazarla sugiriendo las cercanas, got %v", err)
	}
	if _, err := ResolveInstall(InstallRequest{LoaderType: "fabric", MCVersion: "1.21.1", LoaderVersion: "0.1.0"}); err == nil {
		t.Error("deberia rechazar una version de loader no publicada")
	}
	if _, err := ResolveInstall(InstallRequest{LoaderType: "bukkit"}); err == nil {
		t.Error("deberia rechazar un loader desconocido")
	}
}

func TestResolveInstallAcceptsPrereleaseTheLoaderPublished(t *testing.T) {
	stubNetwork(t)
	if _, err := ResolveInstall(InstallRequest{LoaderType: "fabric", MCVersion: "1.21.1-rc1"}); err != nil {
		t.Errorf("una rc publicada deberia aceptarse: %v", err)
	}
}

func TestResolveInstallWithoutAPIAcceptsWrittenVersion(t *testing.T) {
	stubNetwork(t)
	mcVersionsFor = func(string) (downloader.MCVersionList, error) {
		return downloader.MCVersionList{}, errors.New("sin internet")
	}

	plan, err := ResolveInstall(InstallRequest{LoaderType: "vanilla", MCVersion: "1.8.9"})
	if err != nil || plan.MCVersion != "1.8.9" {
		t.Errorf("got %+v, %v", plan, err)
	}
	if _, err := ResolveInstall(InstallRequest{LoaderType: "vanilla"}); err == nil {
		t.Error("sin API y sin version no hay de donde sacar una")
	}
}

func TestResolveInstallArclightBase(t *testing.T) {
	stubNetwork(t)

	plan, err := ResolveInstall(InstallRequest{LoaderType: "arclight"})
	if err != nil || plan.LoaderVersion != "neoforge-1.0" {
		t.Errorf("sin base deberia usar la primera, got %+v, %v", plan, err)
	}
	plan, err = ResolveInstall(InstallRequest{LoaderType: "arclight", ArclightBase: "fabric"})
	if err != nil || plan.LoaderVersion != "fabric-1.0" {
		t.Errorf("got %+v, %v", plan, err)
	}
	plan, err = ResolveInstall(InstallRequest{LoaderType: "arclight", LoaderVersion: "fabric-2.0"})
	if err != nil || plan.LoaderVersion != "fabric-2.0" {
		t.Errorf("la base sale de la version, got %+v, %v", plan, err)
	}
	if _, err := ResolveInstall(InstallRequest{LoaderType: "arclight", ArclightBase: "forge"}); err == nil {
		t.Error("forge no esta entre las bases publicadas")
	}
}

func TestApplyInstallKeepsInstanceSettings(t *testing.T) {
	fake := stubNetwork(t)
	dir := t.TempDir()
	if err := instance.SaveMeta(dir, instance.InstanceMeta{RAMGB: 6, TunnelProvider: "ngrok", BackupKeepMin: 5}); err != nil {
		t.Fatal(err)
	}

	meta, err := ApplyInstall(dir, Plan{LoaderType: "fabric", MCVersion: "1.21.1", LoaderVersion: "0.16.9"}, "java")
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.javaPath != "runtimes/jdk-21/bin/java" {
		t.Errorf("got %+v", fake)
	}

	saved, err := instance.LoadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LoaderType != "fabric" || saved.LoaderVersion != "0.16.9" || saved.JavaMajor != 21 {
		t.Errorf("no guardo la instalacion: %+v", saved)
	}
	if saved.RAMGB != 6 || saved.TunnelProvider != "ngrok" || saved.BackupKeepMin != 5 {
		t.Errorf("piso los ajustes de la instancia: %+v", saved)
	}
	if meta.LoaderType != saved.LoaderType {
		t.Error("deberia devolver lo mismo que guardo")
	}
}

func TestApplyInstallWithChosenJavaDoesNotLookItUp(t *testing.T) {
	fake := stubNetwork(t)
	javaMajorFor = func(string) int { t.Error("no deberia consultar a Mojang"); return 0 }
	resolveJava = func(java.Requirement, string) (string, error) { t.Error("no deberia resolver java"); return "", nil }

	plan := Plan{LoaderType: "paper", MCVersion: "1.20.1", LoaderVersion: "133", JavaPath: "C:/java17/bin/java.exe", JavaMajor: 17}
	meta, err := ApplyInstall(t.TempDir(), plan, "java")
	if err != nil {
		t.Fatal(err)
	}
	if fake.javaPath != plan.JavaPath || meta.JavaMajor != 17 {
		t.Errorf("got java %q, major %d", fake.javaPath, meta.JavaMajor)
	}
}

func TestApplyInstallKeepsJavaMajorIfMojangIsDown(t *testing.T) {
	stubNetwork(t)
	javaMajorFor = func(string) int { return 0 }
	dir := t.TempDir()
	if err := instance.SaveMeta(dir, instance.InstanceMeta{MCVersion: "1.20.1", JavaMajor: 17}); err != nil {
		t.Fatal(err)
	}

	meta, err := ApplyInstall(dir, Plan{LoaderType: "paper", MCVersion: "1.20.1", LoaderVersion: "200"}, "java")
	if err != nil {
		t.Fatal(err)
	}
	if meta.JavaMajor != 17 {
		t.Errorf("got %d, want el 17 que ya tenia", meta.JavaMajor)
	}
}

func TestApplyInstallFailureLeavesMetaUntouched(t *testing.T) {
	stubNetwork(t)
	install = func(string, string, string, string, string) (string, []string, error) {
		return "", nil, errors.New("se corto la descarga")
	}
	dir := t.TempDir()
	if err := instance.SaveMeta(dir, instance.InstanceMeta{LoaderType: "paper", MCVersion: "1.20.1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := ApplyInstall(dir, Plan{LoaderType: "fabric", MCVersion: "1.21.1", LoaderVersion: "0.16.9"}, "java"); err == nil {
		t.Fatal("deberia devolver el error de la instalacion")
	}
	saved, _ := instance.LoadMeta(dir)
	if saved.LoaderType != "paper" {
		t.Errorf("no deberia cambiar instance.json si la instalacion fallo: %+v", saved)
	}
}

func TestUpdateSettings(t *testing.T) {
	dir := t.TempDir()
	if err := instance.SaveMeta(dir, instance.InstanceMeta{LoaderType: "paper", RAMGB: 4}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("server-port=25565\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ram, tunnel, port := 8, "none", 25600
	meta, err := UpdateSettings(dir, Settings{RAMGB: &ram, TunnelProvider: &tunnel, Port: &port})
	if err != nil {
		t.Fatal(err)
	}
	if meta.RAMGB != 8 || meta.TunnelProvider != "none" || meta.LoaderType != "paper" {
		t.Errorf("got %+v", meta)
	}
	content, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(content), "server-port=25600") {
		t.Errorf("got %q", content)
	}
}

func TestUpdateSettingsRejectsAllIfOneIsInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := instance.SaveMeta(dir, instance.InstanceMeta{RAMGB: 4}); err != nil {
		t.Fatal(err)
	}

	ram, tunnel := 8, "tor"
	if _, err := UpdateSettings(dir, Settings{RAMGB: &ram, TunnelProvider: &tunnel}); err == nil {
		t.Fatal("deberia rechazar el tunel desconocido")
	}
	saved, _ := instance.LoadMeta(dir)
	if saved.RAMGB != 4 {
		t.Errorf("no deberia haber aplicado la RAM: %+v", saved)
	}

	for _, bad := range []Settings{{RAMGB: ptr(-1)}, {BackupKeepMin: ptr(-1)}, {Port: ptr(0)}, {Port: ptr(70000)}} {
		if _, err := UpdateSettings(dir, bad); err == nil {
			t.Errorf("deberia rechazar %+v", bad)
		}
	}
}

func ptr(value int) *int { return &value }
