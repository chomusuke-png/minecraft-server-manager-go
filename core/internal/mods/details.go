package mods

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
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
			mod := ReadMod(path)
			details.Title, details.Version = mod.Name, mod.Version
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
