package voice

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

func propertyLine(key string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(key) + `[ \t]*=[ \t]*([^\r\n]*)`)
}

func Property(content, key string) string {
	if match := propertyLine(key).FindStringSubmatch(content); match != nil {
		return strings.TrimSpace(match[1])
	}
	return ""
}

func SetProperty(content, key, value string) string {
	line := key + "=" + value
	if place := propertyLine(key).FindStringIndex(content); place != nil {
		return content[:place[0]] + line + content[place[1]:]
	}
	return strings.TrimRight(content, "\r\n") + "\n" + line + "\n"
}

func simplePort(config string) int {
	port, err := strconv.Atoi(Property(config, "port"))
	switch {
	case port == -1:
		return 0
	case err != nil || !ValidPort(port):
		return firstPort
	}
	return port
}

type PlasmoConfig struct {
	Host struct {
		Port   int `toml:"port"`
		Public struct {
			IP   string `toml:"ip"`
			Port int    `toml:"port"`
		} `toml:"public"`
	} `toml:"host"`
	Voice struct {
		Required  bool `toml:"client_mod_required"`
		Proximity struct {
			Distances []int `toml:"distances"`
			Default   int   `toml:"default_distance"`
		} `toml:"proximity"`
	} `toml:"voice"`
}

func ReadPlasmo(content string) (config PlasmoConfig, err error) {
	_, err = toml.Decode(content, &config)
	return config, err
}

func plasmoPort(content string) int {
	config, err := ReadPlasmo(content)
	if err != nil || !ValidPort(config.Host.Port) {
		return 0
	}
	return config.Host.Port
}

var nextTable = regexp.MustCompile(`(?m)^[ \t]*\[`)

// SetTOML cambia una clave de una tabla. value ya va escrito como TOML
func SetTOML(content, table, key, value string) string {
	line := key + " = " + value
	header := regexp.MustCompile(`(?m)^[ \t]*\[` + regexp.QuoteMeta(table) + `\][ \t]*(?:#[^\r\n]*)?\r?$`).FindStringIndex(content)
	if header == nil {
		return strings.TrimRight(content, "\r\n") + "\n\n[" + table + "]\n" + line + "\n"
	}
	start, end := header[1], len(content)
	if next := nextTable.FindStringIndex(content[start:]); next != nil {
		end = start + next[0]
	}
	// una lista puede ocupar varias lineas, y empezar una con "[" no es otra tabla
	found := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(key) + `[ \t]*=[ \t]*(?:\[[^\]]*\]|[^\r\n]*)`).FindStringIndex(content[start:])
	if found != nil && start+found[0] < end {
		return content[:start+found[0]] + line + content[start+found[1]:]
	}
	return content[:start] + "\n" + line + content[start:]
}
