package mods

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Mod es lo que un mod dice de si mismo. un .jar puede traer varios: Name y
// Version son los del primero
type Mod struct {
	// en minusculas. vacio si no se pudo leer, como en los de Forge viejo
	IDs     []string
	Name    string
	Version string
	// el .jar instalado
	Jar     string
	Enabled bool
	// solo sirve en el cliente
	ClientOnly bool
}

var manifestVersion = regexp.MustCompile(`(?m)^Implementation-Version:[ \t]*([^\r\n]+)`)

// ReadMod lee lo que declara un mod
func ReadMod(jarPath string) Mod {
	var mod Mod
	add := func(id, name, version string) {
		if id = strings.ToLower(id); id == "" || slices.Contains(mod.IDs, id) {
			return
		}
		if len(mod.IDs) == 0 {
			mod.Name, mod.Version = name, version
			if name == "" {
				mod.Name = id
			}
		}
		mod.IDs = append(mod.IDs, id)
	}

	if content, err := readJarEntry(jarPath, "quilt.mod.json"); err == nil {
		var meta struct {
			Loader struct {
				ID       string `json:"id"`
				Version  string `json:"version"`
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
			} `json:"quilt_loader"`
		}
		if json.Unmarshal(content, &meta) == nil {
			add(meta.Loader.ID, meta.Loader.Metadata.Name, meta.Loader.Version)
		}
	}
	if content, err := readJarEntry(jarPath, "fabric.mod.json"); err == nil {
		var meta struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(content, &meta) == nil {
			add(meta.ID, meta.Name, meta.Version)
		}
	}
	if meta, err := readForgeModsToml(jarPath); err == nil {
		for _, item := range meta.Mods {
			version := item.Version
			if strings.Contains(version, "${") {
				// la pone el loader al cargarlo
				version = ""
				if manifest, err := readJarEntry(jarPath, "META-INF/MANIFEST.MF"); err == nil {
					if match := manifestVersion.FindSubmatch(manifest); match != nil {
						version = strings.TrimSpace(string(match[1]))
					}
				}
			}
			add(item.ModID, item.DisplayName, version)
		}
	}
	environment, err := getModEnvironment(jarPath)
	mod.ClientOnly = err == nil && environment == "client"
	return mod
}

// leer cientos de .jar tarda: se vuelve a leer solo el que cambio
var modCache sync.Map

type cachedMod struct {
	size     int64
	modified time.Time
	mod      Mod
}

// InstalledMods da los mods de la instancia, activos o no
func InstalledMods(serverDir string) []Mod {
	addons, err := List(serverDir, KindMods)
	if err != nil {
		return nil
	}
	installed := make([]Mod, 0, len(addons))
	for _, addon := range addons {
		path := filepath.Join(serverDir, string(KindMods), addon.Name)
		if !addon.Enabled {
			path += DisabledSuffix
		}
		known, ok := modCache.Load(path)
		entry, _ := known.(cachedMod)
		if !ok || entry.size != addon.Size || !entry.modified.Equal(addon.Modified) {
			entry = cachedMod{addon.Size, addon.Modified, ReadMod(path)}
			modCache.Store(path, entry)
		}
		mod := entry.mod
		mod.Jar, mod.Enabled = addon.Name, addon.Enabled
		installed = append(installed, mod)
	}
	return installed
}

// Replace guarda otra version de un plugin o mod en lugar del archivo que habia.
// si estaba desactivado, sigue desactivado
func Replace(serverDir string, kind Kind, oldJar string, enabled bool, name string, content io.Reader) error {
	// si solo cambian las mayusculas, en Windows es el mismo archivo
	if strings.EqualFold(oldJar, name) {
		name = oldJar
	}
	if err := Save(serverDir, kind, name, content); err != nil {
		return err
	}
	if oldJar != name {
		if err := Remove(serverDir, kind, oldJar); err != nil {
			return err
		}
	}
	if !enabled {
		return SetEnabled(serverDir, kind, name, false)
	}
	return nil
}

// ModOrigin es de donde se instalo un mod, y que version
type ModOrigin struct {
	Source  string `json:"source"`
	ID      string `json:"id"`
	Version string `json:"version"`
}

// modOriginsFile guarda de donde salio cada mod, por su .jar en minusculas.
// msm_mods.json ya es otra cosa: los que funcionaron
const modOriginsFile = "msm_mod_origins.json"

// ModOrigins lee de donde salio cada mod
func ModOrigins(serverDir string) map[string]ModOrigin {
	origins := map[string]ModOrigin{}
	if data, err := os.ReadFile(filepath.Join(serverDir, modOriginsFile)); err == nil {
		_ = json.Unmarshal(data, &origins)
	}
	return origins
}

// RememberModOrigins anota de donde salieron los mods recien instalados, y
// olvida los que ya no estan
func RememberModOrigins(serverDir string, added map[string]ModOrigin) error {
	origins := ModOrigins(serverDir)
	for jar, origin := range added {
		origins[strings.ToLower(jar)] = origin
	}
	addons, err := List(serverDir, KindMods)
	if err != nil {
		return err
	}
	kept := map[string]ModOrigin{}
	for _, addon := range addons {
		jar := strings.ToLower(addon.Name)
		if origin, known := origins[jar]; known {
			kept[jar] = origin
		}
	}
	data, err := json.MarshalIndent(kept, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(serverDir, modOriginsFile), data, 0644)
}

// ForgetModOrigin olvida de donde salio un .jar, porque se subio otro igual
func ForgetModOrigin(serverDir, jar string) error {
	origins := ModOrigins(serverDir)
	if _, known := origins[strings.ToLower(jar)]; !known {
		return nil
	}
	delete(origins, strings.ToLower(jar))
	data, err := json.MarshalIndent(origins, "", "    ")
	return errors.Join(err, os.WriteFile(filepath.Join(serverDir, modOriginsFile), data, 0644))
}
