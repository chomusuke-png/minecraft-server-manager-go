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

var pluginDepend = regexp.MustCompile(`(?m)^depend:[ \t]*(\[[^\]]*\]|[^\s#][^\r\n#]*|(?:[ \t]*(?:#[^\n]*)?\r?\n[ \t]*-[ \t][^\r\n]*)+)`)

// PluginDepends son los plugins sin los que no carga, por nombre
func PluginDepends(jarPath string) []string {
	content, err := readJarEntry(jarPath, "plugin.yml")
	if err != nil {
		return nil
	}
	match := pluginDepend.FindSubmatch(content)
	if match == nil {
		return nil
	}
	var names []string
	for _, item := range strings.FieldsFunc(string(match[1]), func(r rune) bool { return strings.ContainsRune("[],\r\n", r) }) {
		item, _, _ = strings.Cut(item, " #")
		item = strings.Trim(strings.TrimPrefix(strings.TrimSpace(item), "- "), " \t\"'")
		if item != "" && !strings.HasPrefix(item, "#") {
			names = append(names, item)
		}
	}
	return names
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
