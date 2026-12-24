package properties

import (
	"bufio"
	"fmt"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/prompt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Settings struct {
	MOTD       string
	Difficulty string
	Hardcore   bool
	LevelType  string
	MaxPlayers int
	OnlineMode bool
	Port       int
	Seed       string
}

func DefaultSettings(mcVersion string) Settings {
	selected := difficultyOptions[defaultDifficultyChoice-1]
	return Settings{
		MOTD:       i18n.Translate("Un servidor de Minecraft"),
		Difficulty: selected.value,
		Hardcore:   selected.hardcore,
		LevelType:  levelTypeFor(worldTypes[0], mcVersion),
		MaxPlayers: 20,
		OnlineMode: true,
		Port:       DefaultPort,
	}
}

const DefaultPort = 25565

var ErrAlreadyConfigured = i18n.Static("la instancia ya tiene server.properties")

func (s Settings) Validate() error {
	valid := false
	for _, option := range difficultyOptions {
		if option.value == s.Difficulty {
			valid = true
			break
		}
	}
	if !valid {
		return i18n.NewError("properties.difficulty_invalid", i18n.Params{"difficulty": s.Difficulty})
	}
	if s.MaxPlayers <= 0 {
		return i18n.NewError("properties.max_players_invalid", nil)
	}
	if !validPort(s.Port) {
		return i18n.NewError("properties.port_invalid", i18n.Params{"port": s.Port})
	}
	if strings.ContainsAny(s.MOTD, "\r\n") {
		return i18n.NewError("properties.motd_invalid", nil)
	}
	if strings.ContainsAny(s.Seed, "\r\n") {
		return i18n.NewError("properties.seed_invalid", nil)
	}
	return nil
}

func Exists(serverDir string) bool {
	_, err := os.Stat(filepath.Join(serverDir, "server.properties"))
	return err == nil
}

// nunca pisa uno existente, porque ahi puede haber cambios a mano
func WriteInitial(serverDir string, settings Settings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	if Exists(serverDir) {
		return i18n.Wrap(ErrAlreadyConfigured, "properties.already_configured", nil)
	}

	fileContent := fmt.Sprintf("motd=%s\n"+
		"difficulty=%s\n"+
		"hardcore=%t\n"+
		"level-type=%s\n"+
		"max-players=%d\n"+
		"online-mode=%t\n"+
		"allow-flight=true\n"+
		"server-port=%d\n",
		settings.MOTD, settings.Difficulty, settings.Hardcore, escapePropertyValue(settings.LevelType),
		settings.MaxPlayers, settings.OnlineMode, settings.Port)
	if seed := strings.TrimSpace(settings.Seed); seed != "" {
		fileContent += "level-seed=" + escapePropertyValue(strings.ReplaceAll(seed, `\`, `\\`)) + "\n"
	}

	if err := os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(fileContent), 0644); err != nil {
		return i18n.Wrap(err, "properties.write_failed", i18n.Params{"error": err})
	}
	return nil
}

func SetupInitialProperties(reader *bufio.Reader, serverDir string, mcVersion string) error {
	if Exists(serverDir) {
		return nil
	}

	logx.Info("\nConfiguración Inicial del Mundo (server.properties)")

	defaults := DefaultSettings(mcVersion)
	settings := Settings{}
	settings.MOTD = promptString(reader, i18n.Mark("[?] Nombre/Mensaje del servidor (MOTD)"), defaults.MOTD)
	settings.Difficulty, settings.Hardcore = promptDifficulty(reader)
	settings.LevelType = promptWorldType(reader, mcVersion)
	settings.MaxPlayers = promptInt(reader, i18n.Mark("[?] Jugadores máximos"), defaults.MaxPlayers)
	settings.OnlineMode = promptBoolean(reader, i18n.Mark("[?] ¿Habilitar online-mode (requiere cuenta premium)? (true/false)"), defaults.OnlineMode)
	settings.Port = promptPort(reader, i18n.Mark("[?] Puerto del servidor"), prompt.OriginDefault, defaults.Port)

	if err := WriteInitial(serverDir, settings); err != nil {
		return err
	}

	logx.Success("Archivo server.properties generado exitosamente.")
	return nil
}

func promptString(reader *bufio.Reader, message, defaultValue string) string {
	promptText := i18n.Translate(message) + prompt.Default(prompt.OriginDefault, defaultValue) + ": "
	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (string, bool, string) {
		return input, true, ""
	})
}

type difficultyOption struct {
	label    string
	value    string
	hardcore bool
}

var difficultyOptions = []difficultyOption{
	{i18n.Mark("Pacífico"), "peaceful", false},
	{i18n.Mark("Fácil"), "easy", false},
	{i18n.Mark("Normal"), "normal", false},
	{i18n.Mark("Difícil"), "hard", false},
	{i18n.Mark("Hardcore"), "hard", true},
}

const defaultDifficultyChoice = 4

func promptDifficulty(reader *bufio.Reader) (difficulty string, hardcore bool) {
	i18n.Println("\n[?] Dificultad:")
	labels := make([]string, len(difficultyOptions))
	notes := make([]string, len(difficultyOptions))
	for i, d := range difficultyOptions {
		labels[i] = d.label
	}
	notes[defaultDifficultyChoice-1] = prompt.OriginDefault
	fmt.Print(prompt.Options("  ", labels, notes))

	promptText := prompt.MenuQuestion(len(difficultyOptions), prompt.EnterPicksDefault)
	choice := prompt.LoopDefault(reader, promptText, defaultDifficultyChoice, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || value < 1 || value > len(difficultyOptions) {
			return 0, false, i18n.S("Opción inválida. Elige un número entre 1 y %d.", len(difficultyOptions))
		}
		return value, true, ""
	})

	selected := difficultyOptions[choice-1]
	return selected.value, selected.hardcore
}

func promptInt(reader *bufio.Reader, message string, defaultValue int) int {
	promptText := i18n.Translate(message) + prompt.Default(prompt.OriginDefault, defaultValue) + ": "
	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (int, bool, string) {
		parsedValue, err := strconv.Atoi(input)
		if err != nil || parsedValue <= 0 {
			return 0, false, "Error: Por favor, ingresa un número entero válido mayor a 0."
		}
		return parsedValue, true, ""
	})
}

func promptBoolean(reader *bufio.Reader, message string, defaultValue bool) bool {
	defaultStr := "false"
	if defaultValue {
		defaultStr = "true"
	}
	promptText := i18n.Translate(message) + prompt.Default(prompt.OriginDefault, defaultStr) + ": "

	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (bool, bool, string) {
		switch strings.ToLower(input) {
		case "true", "t", "y", "yes", "si":
			return true, true, ""
		case "false", "f", "n", "no":
			return false, true, ""
		}
		return false, false, "Error: Responde 'true' o 'false'."
	})
}

func promptPort(reader *bufio.Reader, message, origin string, defaultValue int) int {
	promptText := i18n.Translate(message) + prompt.Default(origin, defaultValue) + ": "
	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || !validPort(value) {
			return 0, false, "Error: ingresa un puerto válido (1-65535)."
		}
		return value, true, ""
	})
}

func ReadPort(serverDir string) (int, bool) {
	data, err := os.ReadFile(filepath.Join(serverDir, "server.properties"))
	if err != nil {
		return 0, false
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		value, found := strings.CutPrefix(line, "server-port=")
		if !found {
			continue
		}
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, false
		}
		return port, true
	}
	return 0, false
}

func validPort(port int) bool {
	return port > 0 && port <= 65535
}

func SetPort(serverDir string, port int) (bool, error) {
	if !validPort(port) {
		return false, i18n.NewError("properties.port_invalid", i18n.Params{"port": port})
	}

	if !Exists(serverDir) {
		return false, nil
	}
	if err := Set(serverDir, map[string]string{"server-port": strconv.Itoa(port)}); err != nil {
		return false, err
	}
	return true, nil
}

func UpdatePort(reader *bufio.Reader, serverDir string) error {
	if !Exists(serverDir) {
		logx.Warn("Esta instancia todavía no tiene server.properties; el puerto se configurará la primera vez que la inicies.")
		return nil
	}

	current, _ := ReadPort(serverDir)
	if current == 0 {
		current = DefaultPort
	}

	newPort := promptPort(reader, i18n.Mark("[?] Puerto del servidor"), prompt.OriginCurrent, current)
	if _, err := SetPort(serverDir, newPort); err != nil {
		return err
	}

	logx.Success("Puerto actualizado a %d.", newPort)
	return nil
}
