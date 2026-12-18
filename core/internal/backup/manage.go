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
	"minecraft-manager/internal/properties"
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
// era. devuelve el nombre de ese backup de seguridad, o "" si no habia mundo.
//
// el backup puede ser de un mundo con otro level-name que el actual (se cambio
// despues de hacerlo): en ese caso se restaura con su nombre y se ajusta
// level-name, para que el servidor cargue el mundo restaurado y no uno vacio
func (bm *BackupManager) Restore(name string) (string, error) {
	path, err := Path(bm.instanceName, name)
	if err != nil {
		return "", err
	}
	current, err := LevelName(bm.serverDir)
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
	level, tops, err := inspectBackup(reader.File, current)
	if err != nil {
		return "", i18n.Wrap(err, "backup.invalid_entry", i18n.Params{"name": name, "entry": err.Error()})
	}

	safety, err := bm.Create()
	if err != nil {
		return "", err
	}

	for _, dir := range append(worldDirsFor(current), tops...) {
		if err := os.RemoveAll(filepath.Join(bm.serverDir, dir)); err != nil {
			return safety, err
		}
	}
	for _, file := range reader.File {
		target := filepath.Join(bm.serverDir, filepath.FromSlash(cleanEntry(file.Name)))
		if err := extract(file, target); err != nil {
			return safety, i18n.Wrap(err, "backup.restore_failed", i18n.Params{"name": name, "error": err})
		}
	}

	if level != current && properties.Exists(bm.serverDir) {
		if err := properties.Set(bm.serverDir, map[string]string{"level-name": level}); err != nil {
			return safety, err
		}
	}
	return safety, nil
}

func cleanEntry(name string) string {
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
}

// inspectBackup revisa que el zip solo traiga carpetas de mundo y dice de que
// mundo es. se aceptan las del mundo actual y las de un mundo que el propio zip
// trae completo (con su level.dat), y nada mas: ni archivos sueltos ni otras
// carpetas de la instancia como plugins o mods
func inspectBackup(files []*zip.File, current string) (level string, tops []string, err error) {
	hasLevelDat := map[string]bool{}
	seen := map[string]bool{}
	for _, file := range files {
		clean := cleanEntry(file.Name)
		if filepath.IsAbs(file.Name) || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") ||
			clean == ".." || clean == "." || strings.Contains(file.Name, ":") {
			return "", nil, errors.New(file.Name)
		}
		top, rest, nested := strings.Cut(clean, "/")
		if !nested || !validLevelName(top) {
			return "", nil, errors.New(file.Name)
		}
		if rest == "level.dat" {
			hasLevelDat[top] = true
		}
		if !seen[top] {
			seen[top] = true
			tops = append(tops, top)
		}
	}

	level = current
	var mains []string
	for top := range hasLevelDat {
		if !isDimensionDir(top) {
			mains = append(mains, top)
		}
	}
	switch len(mains) {
	case 0:
	case 1:
		level = mains[0]
	default:
		// dos mundos en un zip: no se sabe cual dejar en level-name
		return "", nil, errors.New(strings.Join(mains, ", "))
	}

	allowed := map[string]bool{}
	for _, dir := range append(worldDirsFor(current), worldDirsFor(level)...) {
		allowed[dir] = true
	}
	for _, top := range tops {
		if !allowed[top] {
			return "", nil, errors.New(top)
		}
	}
	return level, tops, nil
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
