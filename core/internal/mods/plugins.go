package mods

import (
	"path/filepath"
	"regexp"
	"strings"
)

var pluginName = regexp.MustCompile(`(?m)^name:[ \t]*["']?([^"'\r\n#]+)`)

// PluginName es el nombre que declara un plugin, con el que el servidor lo
// distingue. vacio si no es un plugin
func PluginName(jarPath string) string {
	for _, entry := range []string{"paper-plugin.yml", "plugin.yml"} {
		content, err := readJarEntry(jarPath, entry)
		if err != nil {
			continue
		}
		if match := pluginName.FindSubmatch(content); match != nil {
			return strings.TrimSpace(string(match[1]))
		}
	}
	return ""
}

// InstalledPlugins da el .jar de cada plugin instalado, activo o no, por el
// nombre que declara en minusculas
func InstalledPlugins(serverDir string) map[string]string {
	installed := map[string]string{}
	addons, err := List(serverDir, KindPlugins)
	if err != nil {
		return installed
	}
	for _, addon := range addons {
		path := filepath.Join(serverDir, string(KindPlugins), addon.Name)
		if !addon.Enabled {
			path += disabledSuffix
		}
		if name := PluginName(path); name != "" {
			installed[strings.ToLower(name)] = addon.Name
		}
	}
	return installed
}
