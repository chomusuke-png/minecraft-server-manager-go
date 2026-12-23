package mods

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Details es un plugin o mod con lo necesario para volver a conseguirlo
type Details struct {
	Kind    Kind   `json:"kind"`
	File    string `json:"file"`
	Enabled bool   `json:"enabled"`
	// lo que declara de si mismo, vacio si no lo dice
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
}

// DiskName es el nombre del archivo, con el .disabled si esta desactivado
func (d Details) DiskName() string {
	if d.Enabled {
		return d.File
	}
	return d.File + DisabledSuffix
}

// Validate revisa que apunte a un .jar de una de las dos carpetas
func (d Details) Validate() error {
	if _, ok := ValidKind(string(d.Kind)); !ok {
		return validName("")
	}
	return validName(d.File)
}

// Describe lee todos los plugins o mods de una instancia
func Describe(serverDir string, kind Kind) ([]Details, error) {
	addons, err := List(serverDir, kind)
	if err != nil {
		return nil, err
	}
	found := make([]Details, 0, len(addons))
	for _, addon := range addons {
		details := Details{Kind: kind, File: addon.Name, Enabled: addon.Enabled, Size: addon.Size}
		path := filepath.Join(serverDir, string(kind), details.DiskName())
		if details.SHA256, err = Checksum(path); err != nil {
			return nil, err
		}
		if kind == KindPlugins {
			plugin := ReadPlugin(path)
			details.Title, details.Version = plugin.Name, plugin.Version
		} else {
			details.Title, details.Version = readMod(path)
		}
		found = append(found, details)
	}
	return found, nil
}

// Checksum es el sha256 de un archivo
func Checksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

var manifestVersion = regexp.MustCompile(`(?m)^Implementation-Version:[ \t]*([^\r\n]+)`)

// readMod lee el nombre y la version que declara un mod, de cualquier loader
func readMod(jarPath string) (name, version string) {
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
		if json.Unmarshal(content, &meta) == nil && meta.Loader.ID != "" {
			return orElse(meta.Loader.Metadata.Name, meta.Loader.ID), meta.Loader.Version
		}
	}
	if content, err := readJarEntry(jarPath, "fabric.mod.json"); err == nil {
		var meta struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(content, &meta) == nil && meta.ID != "" {
			return orElse(meta.Name, meta.ID), meta.Version
		}
	}
	meta, err := readForgeModsToml(jarPath)
	if err != nil || len(meta.Mods) == 0 {
		return "", ""
	}
	first := meta.Mods[0]
	version = first.Version
	// "${file.jarVersion}": Forge la toma del manifiesto del .jar
	if strings.Contains(version, "${") {
		version = ""
		if content, err := readJarEntry(jarPath, "META-INF/MANIFEST.MF"); err == nil {
			if match := manifestVersion.FindSubmatch(content); match != nil {
				version = strings.TrimSpace(string(match[1]))
			}
		}
	}
	return orElse(first.DisplayName, first.ModID), version
}

func orElse(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
