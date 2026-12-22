package mods

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func modJar(t *testing.T, dir, name, toml string) {
	t.Helper()
	writeJar(t, filepath.Join(dir, "mods", name), "META-INF/mods.toml", toml)
}

func culprits(dir, report, console string) []Culprit {
	return ClientCulprits(dir, report, strings.Split(console, "\n"))
}

const clientError = "java.lang.RuntimeException: Attempted to load class net/minecraft/client/gui/screens/Screen for invalid dist DEDICATED_SERVER"

func TestClientCulprits(t *testing.T) {
	dir := t.TempDir()
	modJar(t, dir, "Shiny Lights-1.0.jar", "[[mods]]\nmodId=\"shiny\"\n")
	modJar(t, dir, "zoom.jar", "[[mods]]\nmodId=\"zoom\"\n")
	writeJar(t, filepath.Join(dir, "mods", "plain.jar"), "com/plain/Hud.class", "")
	shiny, zoom := Culprit{"Shiny Lights-1.0.jar", true}, Culprit{"zoom.jar", true}

	cases := []struct {
		name, report, console string
		want                  []Culprit
	}{
		{"informe de Forge", "Description: Mod loading error has occurred\n\njava.lang.Exception: Mod Loading has failed\n\n-- MOD shiny --\nDetails:\n\tCaused by 0: " + clientError +
			"\n\t\tat net.minecraftforge.fml.loading.RuntimeDistCleaner.processClassWithFlags(RuntimeDistCleaner.java:57) ~[fmlloader-1.20.1.jar%23100!/:?] {}\n\t\tat com.shiny.Mod.<init>(Mod.java:3) ~[Shiny Lights-1.0.jar%23200!/:1.0] {re:classloading}\n\n" +
			"\tMod File: /C:/srv/mods/Shiny Lights-1.0.jar\n\tException message: " + clientError + "\n", "", []Culprit{shiny}},
		{"informe de NeoForge con dos", "-- Mod loading issue for: shiny --\nDetails:\n\tMod file: /srv/mods/otro-nombre.jar\n\tException message: java.lang.ClassNotFoundException: Attempted to load class net.minecraft.client.Minecraft which is not present on the dedicated server\n" +
			"-- Mod loading issue for: zoom --\nDetails:\n\tMod file: /srv/mods/zoom.jar\n\tException message: " + clientError + "\n-- System Details --\n", "", []Culprit{shiny, zoom}},
		{"la traza contradice al titulo", "-- MOD shiny --\nDetails:\n\tCaused by 0: " + clientError + "\n\t\tat TRANSFORMER/zoom@1.0/com.zoom.Api.open(Api.java:3)\n", "",
			[]Culprit{{"zoom.jar", false}, {"Shiny Lights-1.0.jar", false}}},
		{"consola de Fabric", "", "[12:00:00] [main/INFO] (FabricLoader) Loading\nException in thread \"main\" java.lang.RuntimeException: Could not execute entrypoint stage 'main' due to errors, provided by 'zoom' at 'com.zoom.Zoom'!\n" +
			"\tat net.fabricmc.X.run(X.java:1)\nCaused by: java.lang.RuntimeException: Cannot load class net.minecraft.class_437 in environment type SERVER\n\tat net.fabricmc.Y.a(Y.java:1)\n\t... 5 more", []Culprit{zoom}},
		{"por la clase, sin nombre de jar", "", "[12:00:00] [main/ERROR]: Failed\njava.lang.NoClassDefFoundError: net/minecraft/client/Minecraft\n\tat knot//com.plain.Hud.init(Hud.java:4)", []Culprit{{"plain.jar", true}}},
		{"un aviso de Mixin no es la caida", "", "[12:00:00] [main/WARN] [mixin/]: Error loading class: net/minecraft/client/A (java.lang.ClassNotFoundException: net.minecraft.client.A)\n\tat com.zoom.Z.a(Z.java:1)\n[12:00:01] [main/ERROR]: Failed\njava.lang.IllegalStateException: port\n\tat a.B.c(B.java:1)", nil},
		{"un error anterior que no lo tumbo", "", "[12:00:00] [main/ERROR]: compat\n" + clientError + "\n\tat com.zoom.Z.a(Z.java:1) ~[zoom.jar:?]\n[12:00:01] [main/ERROR]: Failed\njava.lang.IllegalStateException: port\n\tat a.B.c(B.java:1)", nil},
		{"mod que no esta", "", clientError + "\n\tat com.nadie.Z.a(Z.java:1) ~[nadie.jar:?]", nil},
		{"otra caida", "Description: Ticking entity\n\njava.lang.NullPointerException\n\tat com.zoom.Z.a(Z.java:1) ~[zoom.jar:?]\n", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := culprits(dir, c.report, c.console); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestNeededBy(t *testing.T) {
	dir := t.TempDir()
	modJar(t, dir, "lib.jar", "[[mods]]\nmodId=\"lib\"\n")
	modJar(t, dir, "viejo.jar", "[[mods]]\nmodId=\"viejo\"\n[[dependencies.viejo]]\nmodId=\"lib\"\nmandatory=true\nside=\"BOTH\"\n")
	modJar(t, dir, "nuevo.jar", "[[mods]]\nmodId=\"nuevo\"\n[[dependencies.nuevo]]\nmodId=\"lib\"\ntype=\"required\"\n")
	modJar(t, dir, "opcional.jar", "[[mods]]\nmodId=\"opcional\"\n[[dependencies.opcional]]\nmodId=\"lib\"\ntype=\"optional\"\n")
	modJar(t, dir, "encliente.jar", "[[mods]]\nmodId=\"encliente\"\n[[dependencies.encliente]]\nmodId=\"lib\"\nmandatory=true\nside=\"CLIENT\"\n")
	modJar(t, dir, "lenguaje.jar", "modLoader=\"lib\"\n[[mods]]\nmodId=\"lenguaje\"\n")
	writeJar(t, filepath.Join(dir, "mods", "tela.jar"), "fabric.mod.json", `{"id":"tela","depends":{"lib":"*"}}`)

	want := []string{"lenguaje.jar", "nuevo.jar", "tela.jar", "viejo.jar"}
	if got := NeededBy(dir, "lib.jar"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWorkingModsAreRecognizedAfterAnUpdate(t *testing.T) {
	dir := t.TempDir()
	modJar(t, dir, "bloques-1.0.jar", "[[mods]]\nmodId=\"bloques\"\n")
	if !MayHaveWorked(dir, "bloques-1.0.jar") {
		t.Error("sin nada anotado no se sabe")
	}
	RememberWorking(dir, EnabledKeys(dir))
	os.Remove(filepath.Join(dir, "mods", "bloques-1.0.jar"))
	modJar(t, dir, "bloques-2.0.jar", "[[mods]]\nmodId=\"bloques\"\n")
	modJar(t, dir, "nuevo.jar", "[[mods]]\nmodId=\"nuevo\"\n")
	if !MayHaveWorked(dir, "bloques-2.0.jar") || MayHaveWorked(dir, "nuevo.jar") {
		t.Error("deberia reconocer solo el que ya funciono")
	}
	ForgetWorking(dir)
	if !MayHaveWorked(dir, "nuevo.jar") {
		t.Error("al olvidar no se sabe de ninguno")
	}
}

func TestForgeClientSideOnly(t *testing.T) {
	dir := t.TempDir()
	modJar(t, dir, "a.jar", "clientSideOnly=true\n[[mods]]\nmodId=\"a\"\n")
	if env, err := getForgeModEnvironment(filepath.Join(dir, "mods", "a.jar")); err != nil || env != "client" {
		t.Errorf("got %q %v", env, err)
	}
}
