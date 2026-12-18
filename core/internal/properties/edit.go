package properties

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"minecraft-manager/internal/i18n"
)

// Entry es una linea clave=valor de server.properties, con el valor tal cual
// esta en el archivo (Minecraft escapa ':' como '\:')
type Entry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Read devuelve las entradas de server.properties en el orden del archivo,
// sin los comentarios
func Read(serverDir string) ([]Entry, error) {
	data, err := os.ReadFile(filepath.Join(serverDir, "server.properties"))
	if err != nil {
		return nil, err
	}

	var entries []Entry
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		entries = append(entries, Entry{Key: strings.TrimSpace(key), Value: value})
	}
	return entries, nil
}

// Value es el valor de una clave, si esta
func Value(serverDir, key string) (string, bool) {
	entries, err := Read(serverDir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.Key == key {
			return entry.Value, true
		}
	}
	return "", false
}

// Set cambia las claves indicadas y deja el resto del archivo como esta,
// comentarios y orden incluidos. una clave que no estaba se agrega al final
func Set(serverDir string, changes map[string]string) error {
	for key, value := range changes {
		if !keyPattern.MatchString(key) {
			return i18n.NewError("properties.key_invalid", i18n.Params{"key": key})
		}
		if strings.ContainsAny(value, "\r\n") {
			return i18n.NewError("properties.value_invalid", i18n.Params{"key": key})
		}
	}
	if port, ok := changes["server-port"]; ok {
		if !validPortText(port) {
			return i18n.NewError("properties.port_invalid", i18n.Params{"port": port})
		}
	}

	path := filepath.Join(serverDir, "server.properties")
	data, err := os.ReadFile(path)
	if err != nil {
		return i18n.Wrap(err, "properties.missing", nil)
	}

	pending := make(map[string]string, len(changes))
	for key, value := range changes {
		pending[key] = value
	}

	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, _, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if value, ok := pending[key]; ok {
			lines[i] = key + "=" + value
			delete(pending, key)
		}
	}

	// lo nuevo va antes de la linea vacia final, si la hay
	tail := ""
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
		tail = "\n"
	}
	lines = append(lines, sortedPending(pending)...)

	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+tail), 0644); err != nil {
		return i18n.Wrap(err, "properties.write_failed", i18n.Params{"error": err})
	}
	return nil
}

// sortedPending devuelve las lineas nuevas en orden alfabetico, para que el
// archivo quede igual sin importar el orden del mapa
func sortedPending(pending map[string]string) []string {
	keys := make([]string, 0, len(pending))
	for key := range pending {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, len(keys))
	for i, key := range keys {
		lines[i] = key + "=" + pending[key]
	}
	return lines
}

func validPortText(text string) bool {
	port, err := strconv.Atoi(strings.TrimSpace(text))
	return err == nil && validPort(port)
}
