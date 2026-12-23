package mods

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	pluginName    = regexp.MustCompile(`(?m)^name:[ \t]*["']?([^"'\r\n#]+)`)
	pluginVersion = regexp.MustCompile(`(?m)^version:[ \t]*["']?([^"'\r\n#]+)`)
)

// Plugin es lo que un plugin dice de si mismo
type Plugin struct {
	// el nombre con que el servidor lo distingue
	Name    string
	Version string
	// el .jar instalado
	Jar     string
	Enabled bool
}

// ReadPlugin lee el nombre y la version que declara un plugin. Name queda vacio
// si no es un plugin
func ReadPlugin(jarPath string) Plugin {
	for _, entry := range []string{"paper-plugin.yml", "plugin.yml"} {
		content, err := readJarEntry(jarPath, entry)
		if err != nil {
			continue
		}
		if match := pluginName.FindSubmatch(content); match != nil {
			plugin := Plugin{Name: strings.TrimSpace(string(match[1]))}
			if match := pluginVersion.FindSubmatch(content); match != nil {
				plugin.Version = strings.TrimSpace(string(match[1]))
			}
			return plugin
		}
	}
	return Plugin{}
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

// InstalledPlugins da los plugins instalados, activos o no, por el nombre que
// declaran en minusculas
func InstalledPlugins(serverDir string) map[string]Plugin {
	installed := map[string]Plugin{}
	addons, err := List(serverDir, KindPlugins)
	if err != nil {
		return installed
	}
	for _, addon := range addons {
		path := filepath.Join(serverDir, string(KindPlugins), addon.Name)
		if !addon.Enabled {
			path += DisabledSuffix
		}
		if plugin := ReadPlugin(path); plugin.Name != "" {
			plugin.Jar, plugin.Enabled = addon.Name, addon.Enabled
			installed[strings.ToLower(plugin.Name)] = plugin
		}
	}
	return installed
}

// ReplacePlugin guarda otra version de un plugin en lugar de la que habia. si
// estaba desactivado, sigue desactivado
func ReplacePlugin(serverDir string, old Plugin, name string, content io.Reader) error {
	// si solo cambian las mayusculas, en Windows es el mismo archivo
	if strings.EqualFold(old.Jar, name) {
		name = old.Jar
	}
	if err := Save(serverDir, KindPlugins, name, content); err != nil {
		return err
	}
	if old.Jar != name {
		if err := Remove(serverDir, KindPlugins, old.Jar); err != nil {
			return err
		}
	}
	if !old.Enabled {
		return SetEnabled(serverDir, KindPlugins, name, false)
	}
	return nil
}

// SiteID es el ID de un plugin o de una version en su sitio. los de Hangar y
// SpigotMC son numeros, y asi se guardaban antes de sumar Modrinth
type SiteID string

func (id *SiteID) UnmarshalJSON(data []byte) error {
	var number json.Number
	if err := json.Unmarshal(data, &number); err == nil {
		*id = SiteID(number)
		return nil
	}
	return json.Unmarshal(data, (*string)(id))
}

// Origin es de donde se instalo un plugin
type Origin struct {
	Source string `json:"source"`
	ID     SiteID `json:"id"`
	// que version es y su checksum, si el sitio los da
	Version SiteID `json:"version,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

// originsFile guarda de donde salio cada plugin, por nombre en minusculas, para
// poder ofrecer sus otras versiones
const originsFile = "msm_plugins.json"

// Origins lee de donde salio cada plugin
func Origins(serverDir string) map[string]Origin {
	origins := map[string]Origin{}
	if data, err := os.ReadFile(filepath.Join(serverDir, originsFile)); err == nil {
		_ = json.Unmarshal(data, &origins)
	}
	return origins
}

// RememberOrigins anota de donde salieron los plugins recien instalados
func RememberOrigins(serverDir string, added map[string]Origin) error {
	origins := Origins(serverDir)
	for name, origin := range added {
		origins[strings.ToLower(name)] = origin
	}
	data, err := json.MarshalIndent(origins, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(serverDir, originsFile), data, 0644)
}

// Downloadable dice si se puede volver a bajar el mismo archivo. SpigotMC solo
// da la ultima version y sin checksum, asi que no cuenta
func (o Origin) Downloadable(sha256 string) bool {
	return o.Source != "spigot" && o.ID != "" && o.Version != "" && o.SHA256 != "" && strings.EqualFold(o.SHA256, sha256)
}
