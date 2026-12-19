package properties

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// las mismas respuestas que da Enter en el CLI tienen que dar el mismo archivo
func TestWriteInitialWithDefaultsMatchesCLIDefaults(t *testing.T) {
	cliDir, apiDir := t.TempDir(), t.TempDir()

	if err := SetupInitialProperties(readerFor("\n\n\n\n\n\n"), cliDir, "1.20.1"); err != nil {
		t.Fatal(err)
	}
	if err := WriteInitial(apiDir, DefaultSettings("1.20.1")); err != nil {
		t.Fatal(err)
	}

	fromCLI, _ := os.ReadFile(filepath.Join(cliDir, "server.properties"))
	fromAPI, _ := os.ReadFile(filepath.Join(apiDir, "server.properties"))
	if string(fromCLI) != string(fromAPI) {
		t.Errorf("CLI:\n%s\nAPI:\n%s", fromCLI, fromAPI)
	}
}

func TestWriteInitialNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.properties")
	if err := os.WriteFile(path, []byte("motd=a mano\n"), 0644); err != nil {
		t.Fatal(err)
	}

	err := WriteInitial(dir, DefaultSettings("1.20.1"))
	if !errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("got %v, want ErrAlreadyConfigured", err)
	}
	content, _ := os.ReadFile(path)
	if string(content) != "motd=a mano\n" {
		t.Errorf("piso el archivo: %q", content)
	}
}

func TestSettingsValidate(t *testing.T) {
	cases := map[string]func(*Settings){
		"dificultad":       func(s *Settings) { s.Difficulty = "imposible" },
		"jugadores":        func(s *Settings) { s.MaxPlayers = 0 },
		"puerto bajo":      func(s *Settings) { s.Port = 0 },
		"puerto alto":      func(s *Settings) { s.Port = 70000 },
		"motd 2 lineas":    func(s *Settings) { s.MOTD = "hola\nchao" },
		"semilla 2 lineas": func(s *Settings) { s.Seed = "1\nstop" },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			settings := DefaultSettings("1.20.1")
			breakIt(&settings)
			if settings.Validate() == nil {
				t.Error("deberia rechazarlo")
			}
		})
	}

	if err := DefaultSettings("1.20.1").Validate(); err != nil {
		t.Errorf("los defaults deberian ser validos: %v", err)
	}
}

func TestLevelTypeByKey(t *testing.T) {
	got, err := LevelType("flat", "1.20.1")
	if err != nil || got != "minecraft:flat" {
		t.Errorf("got %q, %v", got, err)
	}
	got, err = LevelType("large_biomes", "1.16.5")
	if err != nil || got != "largeBiomes" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := LevelType("cuevas", "1.20.1"); err == nil {
		t.Error("deberia rechazar un tipo desconocido")
	}
	if len(WorldTypeKeys()) != len(worldTypes) {
		t.Error("WorldTypeKeys deberia listar todos los tipos")
	}
}

func TestSetPortKeepsOtherLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.properties")
	if err := os.WriteFile(path, []byte("motd=hola\nserver-port=25565\nmax-players=5\n"), 0644); err != nil {
		t.Fatal(err)
	}

	changed, err := SetPort(dir, 25570)
	if err != nil || !changed {
		t.Fatalf("got %v, %v", changed, err)
	}
	content, _ := os.ReadFile(path)
	if !strings.Contains(string(content), "server-port=25570") || !strings.Contains(string(content), "max-players=5") {
		t.Errorf("got %q", content)
	}
}

func TestSetPortWithoutFileDoesNothing(t *testing.T) {
	dir := t.TempDir()
	changed, err := SetPort(dir, 25570)
	if err != nil || changed {
		t.Errorf("got %v, %v", changed, err)
	}
	if Exists(dir) {
		t.Error("no deberia crear el archivo")
	}
}

func TestSetPortRejectsInvalid(t *testing.T) {
	if _, err := SetPort(t.TempDir(), 0); err == nil {
		t.Error("deberia rechazar el puerto 0")
	}
}

func TestWriteInitialSeed(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"  ":        "",
		"12345":     "level-seed=12345\n",
		`a:b\c`:     `level-seed=a\:b\\c` + "\n",
		" -987654 ": "level-seed=-987654\n",
	}
	for seed, want := range cases {
		t.Run(seed, func(t *testing.T) {
			dir := t.TempDir()
			settings := DefaultSettings("1.20.1")
			settings.Seed = seed
			if err := WriteInitial(dir, settings); err != nil {
				t.Fatal(err)
			}
			content, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
			has := strings.Contains(string(content), "level-seed=")
			if want == "" && has {
				t.Errorf("no deberia escribir la semilla:\n%s", content)
			}
			if want != "" && !strings.Contains(string(content), want) {
				t.Errorf("falta %q en:\n%s", want, content)
			}
		})
	}
}
