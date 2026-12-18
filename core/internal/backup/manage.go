package backup

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/i18n"
)

// Info es un backup de una instancia
type Info struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

// los backups se llaman como la fecha en que se hicieron: 20261218_150405.zip,
// con un _2 si hubo dos en el mismo segundo. se valida asi para que un nombre
// que llega del panel no pueda apuntar afuera de la carpeta de backups
var namePattern = regexp.MustCompile(`^[0-9]{8}_[0-9]{6}(_[0-9]+)?\.zip$`)

var ErrNotFound = i18n.Static("el backup no existe")

func dirFor(instanceName string) string {
	return filepath.Join(approot.Path("backups"), instanceName)
}

// List devuelve los backups de una instancia, el mas nuevo primero
func List(instanceName string) ([]Info, error) {
	entries, err := os.ReadDir(dirFor(instanceName))
	if errors.Is(err, os.ErrNotExist) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}

	backups := []Info{}
	for _, entry := range entries {
		if entry.IsDir() || !namePattern.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		backups = append(backups, Info{Name: entry.Name(), Size: info.Size(), Created: info.ModTime()})
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Created.After(backups[j].Created) })
	return backups, nil
}

// Path es la ruta de un backup, revisando que el nombre sea uno de verdad
func Path(instanceName, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", i18n.NewError("backup.not_found", i18n.Params{"name": name})
	}
	path := filepath.Join(dirFor(instanceName), name)
	if _, err := os.Stat(path); err != nil {
		return "", i18n.Wrap(ErrNotFound, "backup.not_found", i18n.Params{"name": name})
	}
	return path, nil
}

// Delete borra un backup
func Delete(instanceName, name string) error {
	path, err := Path(instanceName, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Restore reemplaza el mundo de la instancia por el del backup. antes guarda
// un backup del mundo actual, para poder volver atras si se eligio el que no
// era. devuelve el nombre de ese backup de seguridad, o "" si no habia mundo
func (bm *BackupManager) Restore(name string) (string, error) {
	path, err := Path(bm.instanceName, name)
	if err != nil {
		return "", err
	}

	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", i18n.Wrap(err, "backup.unreadable", i18n.Params{"name": name, "error": err})
	}
	defer reader.Close()

	// se revisa todo el zip antes de tocar el mundo: si trae algo raro, el
	// mundo actual queda intacto
	for _, file := range reader.File {
		if _, ok := worldEntryTarget(bm.serverDir, file.Name); !ok {
			return "", i18n.NewError("backup.invalid_entry", i18n.Params{"name": name, "entry": file.Name})
		}
	}

	safety, err := bm.Create()
	if err != nil {
		return "", err
	}

	for _, dir := range worldDirs {
		if err := os.RemoveAll(filepath.Join(bm.serverDir, dir)); err != nil {
			return safety, err
		}
	}
	for _, file := range reader.File {
		target, _ := worldEntryTarget(bm.serverDir, file.Name)
		if err := extract(file, target); err != nil {
			return safety, i18n.Wrap(err, "backup.restore_failed", i18n.Params{"name": name, "error": err})
		}
	}
	return safety, nil
}

// worldEntryTarget acepta solo archivos dentro de las carpetas del mundo, sin
// rutas absolutas ni "..": un zip armado a mano no puede escribir afuera
func worldEntryTarget(serverDir, name string) (string, bool) {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
	if strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || clean == ".." || filepath.IsAbs(name) || strings.Contains(name, ":") {
		return "", false
	}
	top, _, _ := strings.Cut(clean, "/")
	known := false
	for _, dir := range worldDirs {
		if top == dir {
			known = true
			break
		}
	}
	if !known {
		return "", false
	}
	return filepath.Join(serverDir, filepath.FromSlash(clean)), true
}

func extract(file *zip.File, target string) error {
	if strings.HasSuffix(file.Name, "/") {
		return os.MkdirAll(target, 0755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()

	destination, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(destination, source); err != nil {
		destination.Close()
		return err
	}
	return destination.Close()
}
