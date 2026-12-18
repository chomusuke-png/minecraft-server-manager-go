package properties

import (
	"bufio"
	"fmt"
	"minecraft-manager/internal/i18n"
	"strconv"
	"strings"

	"minecraft-manager/internal/prompt"
)

type worldType struct {
	key    string
	label  string
	modern string
	legacy string
}

var worldTypes = []worldType{
	{"normal", i18n.Mark("Normal"), "minecraft:normal", "default"},
	{"flat", i18n.Mark("Plano (superflat)"), "minecraft:flat", "flat"},
	{"large_biomes", i18n.Mark("Biomas grandes"), "minecraft:large_biomes", "largeBiomes"},
	{"amplified", i18n.Mark("Amplificado"), "minecraft:amplified", "amplified"},
}

// WorldTypeKeys son los tipos de mundo que se pueden elegir, en el orden del menu
func WorldTypeKeys() []string {
	keys := make([]string, len(worldTypes))
	for i, wt := range worldTypes {
		keys[i] = wt.key
	}
	return keys
}

// LevelType traduce un tipo de mundo ("normal", "flat", "large_biomes" o
// "amplified") al valor de level-type que entiende esa version de Minecraft
func LevelType(key, mcVersion string) (string, error) {
	for _, wt := range worldTypes {
		if wt.key == key {
			return levelTypeFor(wt, mcVersion), nil
		}
	}
	return "", i18n.NewError("properties.world_type_invalid", i18n.Params{"worldType": key})
}

func promptWorldType(reader *bufio.Reader, mcVersion string) string {
	i18n.Println("\n[?] Tipo de mundo:")
	labels := make([]string, len(worldTypes))
	for i, wt := range worldTypes {
		labels[i] = wt.label
	}
	fmt.Print(prompt.Options("  ", labels, []string{prompt.OriginDefault}))

	promptText := prompt.MenuQuestion(len(worldTypes), prompt.EnterPicksDefault)
	choice := prompt.LoopDefault(reader, promptText, 1, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || value < 1 || value > len(worldTypes) {
			return 0, false, i18n.S("Opción inválida. Elige un número entre 1 y %d.", len(worldTypes))
		}
		return value, true, ""
	})

	return levelTypeFor(worldTypes[choice-1], mcVersion)
}

func levelTypeFor(wt worldType, mcVersion string) string {
	if isLegacyLevelType(mcVersion) {
		return wt.legacy
	}
	return wt.modern
}

func isLegacyLevelType(mcVersion string) bool {
	parts := strings.Split(strings.TrimSpace(mcVersion), ".")
	if len(parts) < 2 || parts[0] != "1" {
		return false
	}

	end := 0
	for end < len(parts[1]) && parts[1][end] >= '0' && parts[1][end] <= '9' {
		end++
	}
	minor, err := strconv.Atoi(parts[1][:end])
	if err != nil {
		return false
	}

	return minor < 19
}

func escapePropertyValue(value string) string {
	return strings.ReplaceAll(value, ":", `\:`)
}
