package mods

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
)

// Kind es la carpeta de extensiones de una instancia: "plugins" para Paper y
// Arclight, "mods" para los loaders de mods y Arclight
type Kind string

const (
	KindPlugins Kind = "plugins"
	KindMods    Kind = "mods"
)

// KindsFor dice que carpetas usa cada loader. sin loader conocido (una
// instancia vieja) se ofrecen las dos
func KindsFor(loaderType string) []Kind {
	switch loaderType {
	case "paper":
		return []Kind{KindPlugins}
	case "fabric", "quilt", "forge", "neoforge":
		return []Kind{KindMods}
	case "arclight", "":
		return []Kind{KindPlugins, KindMods}
	}
	return nil
}

// ValidKind revisa que la carpeta pedida sea una de las dos
func ValidKind(kind string) (Kind, bool) {
	switch Kind(kind) {
	case KindPlugins, KindMods:
		return Kind(kind), true
	}
	return "", false
}

// Addon es un plugin o mod. Name es el nombre del .jar, sin el .disabled
type Addon struct {
	Name     string    `json:"name"`
	Enabled  bool      `json:"enabled"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// DisabledSuffix es lo que se le agrega a un .jar desactivado
const DisabledSuffix = ".disabled"

// MaxUploadBytes es lo mas grande que se acepta subir: los modpacks traen
// algunos mods de varias decenas de MB
const MaxUploadBytes = 256 << 20

// List devuelve las extensiones de la carpeta, ordenadas por nombre
func List(serverDir string, kind Kind) ([]Addon, error) {
	entries, err := os.ReadDir(filepath.Join(serverDir, string(kind)))
	if errors.Is(err, os.ErrNotExist) {
		return []Addon{}, nil
	}
	if err != nil {
		return nil, err
	}

	addons := []Addon{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name, enabled := entry.Name(), true
		if strings.HasSuffix(name, DisabledSuffix) {
			name, enabled = strings.TrimSuffix(name, DisabledSuffix), false
		}
		if !strings.EqualFold(filepath.Ext(name), ".jar") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		addons = append(addons, Addon{Name: name, Enabled: enabled, Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(addons, func(i, j int) bool { return strings.ToLower(addons[i].Name) < strings.ToLower(addons[j].Name) })
	return addons, nil
}

// CheckName revisa el nombre de un .jar que viene de afuera
func CheckName(name string) error { return validName(name) }

// validName acepta solo un nombre de .jar suelto: sin carpetas ni "..", que
// llega del navegador
func validName(name string) error {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || strings.HasPrefix(name, ".") ||
		!strings.EqualFold(filepath.Ext(name), ".jar") {
		return i18n.NewError("addon.name_invalid", i18n.Params{"name": name})
	}
	return nil
}

// Save guarda un .jar subido. si ya habia uno con ese nombre lo reemplaza,
// que es como se actualiza un plugin
func Save(serverDir string, kind Kind, name string, content io.Reader) error {
	if err := validName(name); err != nil {
		return err
	}
	dir := filepath.Join(serverDir, string(kind))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// se escribe aparte y se renombra al final: un corte a mitad de la subida
	// no deja un .jar roto que el servidor intentaria cargar
	temp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())

	written, err := io.Copy(temp, io.LimitReader(content, MaxUploadBytes+1))
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if written > MaxUploadBytes {
		return i18n.NewError("addon.too_large", i18n.Params{"maxMB": MaxUploadBytes >> 20})
	}

	// uno desactivado con el mismo nombre quedaria duplicado
	_ = os.Remove(filepath.Join(dir, name+DisabledSuffix))
	return os.Rename(temp.Name(), filepath.Join(dir, name))
}

func locate(serverDir string, kind Kind, name string) (path string, enabled bool, err error) {
	if err := validName(name); err != nil {
		return "", false, err
	}
	dir := filepath.Join(serverDir, string(kind))
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		return filepath.Join(dir, name), true, nil
	}
	if _, err := os.Stat(filepath.Join(dir, name+DisabledSuffix)); err == nil {
		return filepath.Join(dir, name+DisabledSuffix), false, nil
	}
	return "", false, i18n.NewError("addon.not_found", i18n.Params{"name": name})
}

// SetEnabled activa o desactiva una extension. un mod que se activa a mano se
// agrega a mods_whitelist.txt: si no, el escaneo de mods de cliente lo
// volveria a desactivar en el proximo arranque
func SetEnabled(serverDir string, kind Kind, name string, enabled bool) error {
	path, current, err := locate(serverDir, kind, name)
	if err != nil {
		return err
	}
	if current != enabled {
		target := filepath.Join(filepath.Dir(path), name)
		if !enabled {
			target += DisabledSuffix
		}
		if err := os.Rename(path, target); err != nil {
			return err
		}
	}
	if kind == KindMods && enabled {
		return addToWhitelist(serverDir, name)
	}
	return nil
}

// EnableNeeded activa las que estaban desactivadas y otra necesita para cargar
func EnableNeeded(serverDir string, kind Kind, names []string) error {
	for _, name := range names {
		_, enabled, err := locate(serverDir, kind, name)
		if err == nil && !enabled {
			err = SetEnabled(serverDir, kind, name, true)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Exists dice si ya hay un archivo con ese nombre, activo o no
func Exists(serverDir string, kind Kind, name string) bool {
	_, _, err := locate(serverDir, kind, name)
	return err == nil
}

func addToWhitelist(serverDir, name string) error {
	if err := ensureWhitelist(serverDir); err != nil {
		return err
	}
	if loadWhitelist(serverDir)[normalizeModName(name)] {
		return nil
	}
	file, err := os.OpenFile(whitelistPath(serverDir), os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(name + "\n")
	return err
}

// Remove borra una extension, este activada o no
func Remove(serverDir string, kind Kind, name string) error {
	path, _, err := locate(serverDir, kind, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
