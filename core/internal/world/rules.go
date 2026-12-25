package world

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type Rule struct {
	Name string `json:"name"`
	// bool o int64
	Value any `json:"value"`
	// en el nether o el end vale otra cosa
	Differs bool `json:"differs"`
}

// Rules lee las del mundo en uso como quedaron al guardarse. Se sacan de ahi y no
// de una lista propia porque cambian con cada version de Minecraft y los mods
// agregan las suyas. En Paper, donde van apart, cada dimension tiene las suyas
func Rules(instanceDir string, apart bool) ([]Rule, error) {
	paths := ruleFiles(Dir(instanceDir), apart)
	main, err := readRules(paths[0])
	if err != nil {
		return nil, err
	}
	rules := make([]Rule, 0, len(main))
	for name, value := range main {
		rules = append(rules, Rule{Name: name, Value: value})
	}
	slices.SortFunc(rules, func(a, b Rule) int { return strings.Compare(a.Name, b.Name) })
	for _, path := range paths[1:] {
		others, err := readRules(path)
		if err != nil {
			return nil, err
		}
		for i, rule := range rules {
			if value, ok := others[rule.Name]; ok && value != rule.Value {
				rules[i].Differs = true
			}
		}
	}
	return rules, nil
}

// el primero es el del mundo normal. Desde Minecraft 26.1 van en un archivo aparte,
// y al actualizar o cambiar de tipo de servidor quedan los de antes sin usar
func ruleFiles(dir string, apart bool) []string {
	own := filepath.Join("data", "minecraft", "game_rules.dat")
	inside := func(dimension string) string {
		return filepath.Join(dir, "dimensions", "minecraft", dimension, own)
	}
	if apart && isFile(inside("overworld")) {
		return []string{inside("overworld"), inside("the_nether"), inside("the_end")}
	}
	if shared := filepath.Join(dir, own); isFile(shared) {
		return []string{shared}
	}
	paths := []string{filepath.Join(dir, "level.dat")}
	if apart {
		for _, each := range dimensions {
			paths = append(paths, filepath.Join(dir+each.suffix, "level.dat"))
		}
	}
	return paths
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readRules(path string) (map[string]any, error) {
	// el segundo es como se llaman en level.dat desde 1.21.11
	found, err := readFile(path, "Data/GameRules/"+anyName, "Data/game_rules/"+anyName, "data/"+anyName)
	if err != nil {
		return nil, err
	}
	rules := map[string]any{}
	for path, value := range found {
		if text, ok := value.(string); ok {
			// hasta 1.21.10 se guardaban todas como texto
			if value = parseRule(text); value == nil {
				continue
			}
		}
		rules[path[strings.LastIndex(path, "/")+1:]] = value
	}
	return rules, nil
}

func parseRule(text string) any {
	switch text {
	case "true":
		return true
	case "false":
		return false
	}
	if number, err := strconv.ParseInt(text, 10, 64); err == nil {
		return number
	}
	return nil
}
