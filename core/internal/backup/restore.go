package backup

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/mods"
)

// RestoreOptions es como restaurar una copia
type RestoreOptions struct {
	// baja un .jar que no va en la copia
	Fetch func(addon Addon, destination string) error
	// restaurar igual aunque algun .jar ya no se pueda bajar
	SkipMissing bool
}

// Restore deja la instancia como estaba en la copia. antes guarda otra de como
// esta ahora. todo se prepara aparte y recien al final se cambia, asi un corte
// o un error a la mitad no toca lo que habia
func (s Store) Restore(id, dir string, options RestoreOptions, progress Progress) (Manifest, error) {
	found, err := s.find(id)
	if err != nil {
		return Manifest{}, err
	}
	manifest, err := s.Manifest(id)
	if err != nil {
		return Manifest{}, err
	}

	// de una restauracion que se corto. lo que tuvieran ya esta en su copia
	stale, _ := filepath.Glob(filepath.Join(escapeGlob(dir), workPrefix+"restore-*"))
	for _, each := range stale {
		_ = os.RemoveAll(each)
	}
	work, err := os.MkdirTemp(dir, workPrefix+"restore-*")
	if err != nil {
		return Manifest{}, err
	}
	keepWork := false
	defer func() {
		if !keepWork {
			_ = os.RemoveAll(work)
		}
	}()
	jars, staged := filepath.Join(work, "jars"), filepath.Join(work, "files")

	fetched, err := fetchMissing(dir, jars, manifest, options)
	if err != nil {
		return Manifest{}, err
	}
	if err := s.Create(dir, CreateOptions{Kind: KindBeforeRestore}, progress); err != nil {
		return Manifest{}, err
	}
	if _, err := s.run(context.Background(), runOptions{progress: progress}, "restore", id, "--target", staged); err != nil {
		return Manifest{}, err
	}
	_ = os.Remove(filepath.Join(staged, manifestFile))
	for name, source := range fetched {
		if err := place(source, filepath.Join(staged, filepath.FromSlash(name))); err != nil {
			return Manifest{}, err
		}
	}
	// lo que la copia no pudo leer se deja como esta, en vez de borrarlo
	for _, name := range found.Skipped {
		if !fs.ValidPath(name) {
			continue
		}
		err := keep(filepath.Join(dir, filepath.FromSlash(name)), filepath.Join(staged, filepath.FromSlash(name)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Manifest{}, err
		}
	}
	undone, err := s.swap(dir, staged, filepath.Join(work, "old"), manifest.LoaderType != "")
	if err != nil {
		// si no se pudo volver atras, lo que habia sigue en la carpeta de trabajo
		keepWork = !undone
		return Manifest{}, i18n.Wrap(err, CodeRestoreFailed, i18n.Params{"error": err})
	}
	return manifest, nil
}

func escapeGlob(dir string) string {
	return strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(dir)
}

// fetchMissing consigue los .jar que no van en la copia: los que siguen
// instalados se usan, y los demas se bajan
func fetchMissing(dir, folder string, manifest Manifest, options RestoreOptions) (map[string]string, error) {
	fetched := map[string]string{}
	var failed []string
	var firstErr error
	if err := os.Mkdir(folder, 0755); err != nil {
		return nil, err
	}
	for _, addon := range manifest.Addons {
		if addon.Saved {
			continue
		}
		// la lista viene del repositorio, que alguien pudo cambiar a mano
		if err := addon.Validate(); err != nil {
			return nil, err
		}
		destination := filepath.Join(folder, addon.File)
		err := errors.ErrUnsupported
		for _, name := range []string{addon.File, addon.File + mods.DisabledSuffix} {
			current := filepath.Join(dir, string(addon.Kind), name)
			if sum, sumErr := mods.Checksum(current); sumErr == nil && sum == addon.SHA256 {
				err = keep(current, destination)
				break
			}
		}
		if err != nil {
			err = options.Fetch(addon, destination)
		}
		if err != nil {
			failed = append(failed, addon.File)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		fetched[addon.path()] = destination
	}
	if firstErr != nil && !options.SkipMissing {
		return nil, i18n.Wrap(firstErr, CodePluginsUnavailable, i18n.Params{"files": strings.Join(failed, ", "), "error": firstErr})
	}
	return fetched, nil
}

func place(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	return os.Rename(source, destination)
}

// keep copia un archivo, con sus carpetas
func keep(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	out, err := os.Create(destination)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

type move struct{ from, to string }

// swap cambia lo que hay en la instancia por lo restaurado. si algo falla deja
// todo como estaba, y undone dice si lo logro
func (s Store) swap(dir, staged, old string, known bool) (undone bool, err error) {
	leaving, err := topLevel(dir, s.JarName, known)
	if err != nil {
		return true, err
	}
	entries, err := os.ReadDir(staged)
	if err != nil {
		return true, err
	}
	if err := os.Mkdir(old, 0755); err != nil {
		return true, err
	}

	var pending, done []move
	for _, entry := range entries {
		// por si quedo en una copia hecha con otras reglas
		if _, statErr := os.Lstat(filepath.Join(dir, entry.Name())); statErr == nil && !slices.ContainsFunc(leaving, func(name string) bool { return strings.EqualFold(name, entry.Name()) }) {
			leaving = append(leaving, entry.Name())
		}
	}
	for _, name := range leaving {
		pending = append(pending, move{filepath.Join(dir, name), filepath.Join(old, name)})
	}
	for _, entry := range entries {
		pending = append(pending, move{filepath.Join(staged, entry.Name()), filepath.Join(dir, entry.Name())})
	}
	for _, each := range pending {
		if err := rename(each.from, each.to); err != nil {
			undone = true
			slices.Reverse(done)
			for _, undo := range done {
				if undoErr := rename(undo.to, undo.from); undoErr != nil {
					undone = false
					err = errors.Join(err, undoErr)
				}
			}
			return undone, err
		}
		done = append(done, each)
	}
	return true, nil
}

// rename insiste un momento: en Windows el antivirus puede tener abierto un
// archivo recien escrito
func rename(from, to string) error {
	var err error
	for range 15 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}
