package backup

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
)

// manifestFile es la lista de plugins y mods, que va dentro de la copia
const manifestFile = "msm_backup.json"

// Addon es un plugin o mod de una copia
type Addon struct {
	mods.Details
	// si el .jar va en la copia. si no, se vuelve a bajar de Origin
	Saved  bool         `json:"saved"`
	Origin *mods.Origin `json:"origin,omitempty"`
}

func (a Addon) path() string {
	return path.Join(string(a.Kind), a.DiskName())
}

// Manifest es lo que se anota en cada copia
type Manifest struct {
	LoaderType    string  `json:"loaderType,omitempty"`
	MCVersion     string  `json:"mcVersion,omitempty"`
	LoaderVersion string  `json:"loaderVersion,omitempty"`
	Addons        []Addon `json:"addons"`
}

// describe arma la lista de plugins y mods. solo queda afuera de la copia el
// .jar que es exactamente el que publico Hangar: los demas no se podrian volver
// a conseguir iguales
func describe(dir string) (Manifest, error) {
	manifest := Manifest{Addons: []Addon{}}
	if meta, err := instance.LoadMeta(dir); err == nil {
		manifest.LoaderType, manifest.MCVersion, manifest.LoaderVersion = meta.LoaderType, meta.MCVersion, meta.LoaderVersion
	}
	origins := mods.Origins(dir)
	for _, kind := range []mods.Kind{mods.KindPlugins, mods.KindMods} {
		found, err := mods.Describe(dir, kind)
		if err != nil {
			return manifest, err
		}
		for _, details := range found {
			addon := Addon{Details: details, Saved: true}
			if origin, ok := origins[strings.ToLower(details.Title)]; ok && kind == mods.KindPlugins {
				addon.Origin = &origin
				addon.Saved = !origin.Downloadable(details.SHA256)
			}
			manifest.Addons = append(manifest.Addons, addon)
		}
	}
	return manifest, nil
}

// CreateOptions es como hacer una copia
type CreateOptions struct {
	Kind Kind
	Note string
	// el servidor esta corriendo. con sus archivos abiertos, Windows puede no
	// haber actualizado las fechas: se releen todos en vez de confiar en ellas
	Live bool
	// se llama al terminar de leer los archivos. si falla, la copia se descarta
	Check func() error
}

// Create guarda una copia de la carpeta de una instancia
func (s Store) Create(dir string, options CreateOptions, progress Progress) error {
	if err := s.Prepare(); err != nil {
		return err
	}
	s.unlock()

	manifest, err := describe(dir)
	if err != nil {
		return i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
	}
	data, err := json.MarshalIndent(manifest, "", "    ")
	if err != nil {
		return err
	}
	manifestPath := filepath.Join(dir, manifestFile)
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return err
	}
	defer os.Remove(manifestPath)

	var omitted []string
	for _, addon := range manifest.Addons {
		if !addon.Saved {
			omitted = append(omitted, addon.path())
		}
	}
	list, err := sources(dir, s.JarName, manifest.LoaderType != "", omitted)
	if err != nil {
		return err
	}

	item := Copy{
		Kind: options.Kind, Note: options.Note,
		LoaderType: manifest.LoaderType, MCVersion: manifest.MCVersion, LoaderVersion: manifest.LoaderVersion,
	}
	// el grupo es solo el equipo para que compare con la copia anterior aunque
	// haya cambiado la lista de carpetas
	args := []string{"backup", "--files-from-raw", "-", "--host", "msm", "--group-by", "host", "--exclude", "session.lock"}
	args = append(args, item.tags()...)
	if options.Live {
		args = append(args, "--force")
	}
	var skipped []string
	out, err := s.run(context.Background(), runOptions{
		dir: dir, stdin: strings.NewReader(strings.Join(list, "\x00") + "\x00"), progress: progress, skipped: &skipped,
	}, args...)
	if err != nil {
		return err
	}
	id := createdID(out)
	if options.Check != nil {
		if err := options.Check(); err != nil {
			_ = s.forget(id)
			return err
		}
	}
	return s.markSkipped(id, skipped)
}

func createdID(output []byte) string {
	for line := range strings.Lines(string(output)) {
		var parsed message
		if json.Unmarshal([]byte(line), &parsed) == nil && parsed.Snapshot != "" {
			return parsed.Snapshot
		}
	}
	return ""
}

// markSkipped anota en la copia los archivos que le faltan
func (s Store) markSkipped(id string, skipped []string) error {
	if len(skipped) == 0 {
		return nil
	}
	args := []string{"tag"}
	for _, tag := range skippedTags(skipped) {
		args = append(args, "--add", tag)
	}
	if _, err := s.run(context.Background(), runOptions{}, append(args, id)...); err != nil {
		// sin la marca pareceria completa
		_ = s.forget(id)
		return err
	}
	return nil
}

// Manifest lee la lista de plugins y mods de una copia
func (s Store) Manifest(id string) (Manifest, error) {
	if _, err := s.find(id); err != nil {
		return Manifest{}, err
	}
	out, err := s.run(context.Background(), runOptions{}, "dump", "--no-lock", id, "/"+manifestFile)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(out, &manifest); err != nil {
		return Manifest{}, i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
	}
	return manifest, nil
}
