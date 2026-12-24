package bluemap

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// BlueMap se configura con archivos HOCON. solo se leen y cambian lineas sueltas
// como "port: 8100", para no perder los comentarios que explican cada opcion

// configDirs son las carpetas de su configuracion, como plugin y como mod
var configDirs = []string{filepath.Join("plugins", "BlueMap"), filepath.Join("config", "bluemap")}

// configDir es la que hay en la instancia. la crea al iniciar el servidor por
// primera vez: hasta entonces es vacia
func configDir(instanceDir string) string {
	for _, dir := range configDirs {
		path := filepath.Join(instanceDir, dir)
		if _, err := os.Stat(filepath.Join(path, "core.conf")); err == nil {
			return path
		}
	}
	return ""
}

func linePattern(key string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*"?` + regexp.QuoteMeta(key) + `"?[ \t]*[:=][ \t]*([^\r\n]*)`)
}

// value es lo que dice una opcion de primer nivel, sin comillas ni el comentario
// del final
func value(content, key string) string {
	match := linePattern(key).FindStringSubmatch(content)
	if match == nil {
		return ""
	}
	text := strings.TrimSpace(match[1])
	if rest, ok := strings.CutPrefix(text, `"`); ok {
		text, _, _ = strings.Cut(rest, `"`)
		return text
	}
	text, _, _ = strings.Cut(text, "#")
	return strings.TrimSpace(text)
}

// setValue cambia una opcion, o la agrega al final si no esta
func setValue(content, key, text string) string {
	pattern := linePattern(key)
	if place := pattern.FindStringIndex(content); place != nil {
		return content[:place[0]] + key + ": " + text + content[place[1]:]
	}
	return strings.TrimRight(content, "\r\n") + "\n\n" + key + ": " + text + "\n"
}

func readConfig(dir, file string) string {
	content, _ := os.ReadFile(filepath.Join(dir, file))
	return string(content)
}

// editConfig cambia varias opciones de un archivo de una vez
func editConfig(dir, file string, changes [][2]string) error {
	path := filepath.Join(dir, file)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(raw)
	for _, change := range changes {
		content = setValue(content, change[0], change[1])
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, []byte(content), 0644); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func accepted(dir string) bool {
	return value(readConfig(dir, "core.conf"), "accept-download") == "true"
}

const defaultPort = 8100

// webserver es donde atiende la pagina
type webserver struct {
	port int
	// si solo entra esta maquina
	local bool
}

func readWebserver(dir string) webserver {
	content := readConfig(dir, "webserver.conf")
	port, err := strconv.Atoi(value(content, "port"))
	if err != nil || port <= 0 || port > 65535 {
		port = defaultPort
	}
	return webserver{port: port, local: slices.Contains([]string{localAddress, "localhost", "::1"}, value(content, "ip"))}
}

// Map es un mapa: un mundo visto de una forma
type Map struct {
	ID string `json:"id"`
	// overworld, nether o end. vacia si es otra, y entonces vale Name
	Dimension string `json:"dimension,omitempty"`
	Name      string `json:"name"`
	// drawing, waiting, frozen o done
	State string `json:"state"`
	// solo dibujando
	Percent float64 `json:"percent"`

	sorting int
}

var dimensions = map[string]string{"minecraft:overworld": "overworld", "minecraft:the_nether": "nether", "minecraft:the_end": "end"}

// el ID va adentro de un comando, y es el nombre de su archivo
var mapID = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func readMaps(dir string) []Map {
	files, _ := filepath.Glob(filepath.Join(dir, "maps", "*.conf"))
	found := []Map{}
	used := map[string]int{}
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), ".conf")
		if !mapID.MatchString(id) {
			continue
		}
		content := readConfig(filepath.Dir(file), filepath.Base(file))
		item := Map{ID: id, Name: value(content, "name"), Dimension: dimensions[value(content, "dimension")], State: Done}
		item.sorting, _ = strconv.Atoi(value(content, "sorting"))
		if item.Name == "" {
			item.Name = id
		}
		used[item.Dimension]++
		found = append(found, item)
	}
	for i := range found {
		// con dos del mismo mundo, el nombre es lo que los distingue
		if used[found[i].Dimension] > 1 {
			found[i].Dimension = ""
		}
	}
	slices.SortStableFunc(found, func(a, b Map) int { return a.sorting - b.sorting })
	return found
}
