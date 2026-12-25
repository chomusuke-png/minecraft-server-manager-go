package backup

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
)

const manifestFile = "msm_backup.json"

type Addon struct {
	mods.Details
	Saved  bool         `json:"saved"`
	Origin *mods.Origin `json:"origin,omitempty"`
}

func (a Addon) path() string {
	return path.Join(string(a.Kind), a.DiskName())
}

type Manifest struct {
	LoaderType    string  `json:"loaderType,omitempty"`
	MCVersion     string  `json:"mcVersion,omitempty"`
	LoaderVersion string  `json:"loaderVersion,omitempty"`
	Addons        []Addon `json:"addons"`
}

// solo queda afuera de la copia el .jar que es exactamente el que publico el
// sitio: los demas no se podrian volver a conseguir iguales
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

type CreateOptions struct {
	Kind Kind
	Note string
	// con sus archivos abiertos, Windows puede no haber actualizado las fechas:
	// se releen todos en vez de confiar en ellas
	Live bool
	// si no se puede leer algo, es un error en vez de quedar incompleta
	Complete bool
	Check    func() error
}

// skipped son los archivos que no se pudieron leer
func (s Store) Create(dir string, options CreateOptions, progress Progress) (skipped []string, err error) {
	if err := s.Prepare(); err != nil {
		return nil, err
	}
	s.unlock()

	manifest, err := describe(dir)
	if err != nil {
		return nil, i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
	}
	data, err := json.MarshalIndent(manifest, "", "    ")
	if err != nil {
		return nil, err
	}
	manifestPath := filepath.Join(dir, manifestFile)
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return nil, err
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
		return nil, err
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
	var unread []string
	out, err := s.run(context.Background(), runOptions{
		dir: dir, stdin: strings.NewReader(strings.Join(list, "\x00") + "\x00"), progress: progress, skipped: &unread,
	}, args...)
	if err != nil {
		return nil, err
	}
	id := createdID(out)
	for _, name := range unread {
		skipped = append(skipped, insideOf(dir, name))
	}
	slices.Sort(skipped)
	skipped = slices.Compact(skipped)
	if options.Complete && len(skipped) > 0 {
		_ = s.forget(id)
		return nil, i18n.NewError(CodeIncomplete, i18n.Params{"files": NameSome(skipped)})
	}
	if options.Check != nil {
		if err := options.Check(); err != nil {
			_ = s.forget(id)
			return nil, err
		}
	}
	return skipped, s.markSkipped(id, skipped)
}

// restic nombra lo que no pudo leer con su ruta completa
func insideOf(dir, name string) string {
	full, err := filepath.Abs(dir)
	if err != nil {
		return name
	}
	inside, err := filepath.Rel(full, filepath.FromSlash(name))
	if err != nil || !filepath.IsLocal(inside) {
		return name
	}
	return filepath.ToSlash(inside)
}

const maxNamed = 5

// NameSome es para los mensajes: si son muchos, los demas quedan en puntos suspensivos
func NameSome(names []string) string {
	if len(names) > maxNamed {
		return strings.Join(names[:maxNamed], ", ") + "…"
	}
	return strings.Join(names, ", ")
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
