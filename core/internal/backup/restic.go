// el paquete backup guarda y restaura copias de una instancia con restic, que
// guarda una sola vez lo que se repite entre copias. cada instancia tiene su
// propio repositorio
package backup

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
)

const (
	CodeFailed             = "backup.failed"
	CodeNotFound           = "backup.not_found"
	CodeFolderMissing      = "backup.folder_missing"
	CodePluginsUnavailable = "backup.plugins_unavailable"
	CodeRestoreFailed      = "backup.restore_failed"
)

// Kind es por que se hizo una copia
type Kind string

const (
	KindManual Kind = "manual"
	// la que se hace sola antes de restaurar otra
	KindBeforeRestore Kind = "before-restore"
	// la que se hace sola antes de instalar otro servidor
	KindBeforeInstall Kind = "before-install"
	// la de una tarea programada
	KindScheduled Kind = "scheduled"
)

// automatic son las que Clean puede borrar
var automatic = []Kind{KindBeforeRestore, KindBeforeInstall, KindScheduled}

// Copy es una copia guardada
type Copy struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	Kind Kind      `json:"kind"`
	Note string    `json:"note,omitempty"`
	// Clean no la borra
	Pinned bool `json:"pinned,omitempty"`
	// el servidor que tenia la instancia
	LoaderType    string `json:"loaderType,omitempty"`
	MCVersion     string `json:"mcVersion,omitempty"`
	LoaderVersion string `json:"loaderVersion,omitempty"`
	// lo que ocupa restaurada, y lo que sumo al repositorio
	Size  int64 `json:"size"`
	Added int64 `json:"added"`
	// los archivos que no se pudieron leer porque el servidor los tenia tomados
	Skipped []string `json:"skipped,omitempty"`
}

// Progress avisa cuantos bytes van de cuantos
type Progress func(done, total int64)

// Store son las copias de una instancia
type Store struct {
	// el ejecutable de restic
	Binary string
	// la carpeta de todas las copias, y la de esta instancia
	Root string
	Name string
	// el nombre del .jar del servidor, que no se copia
	JarName string
}

func (s Store) repository() string {
	return filepath.Join(s.Root, s.Name, "restic")
}

// Exists dice si ya se hizo alguna copia
func (s Store) Exists() bool {
	_, err := os.Stat(filepath.Join(s.repository(), "config"))
	return err == nil
}

// Bytes es lo que ocupan todas las copias juntas
func (s Store) Bytes() int64 {
	total, _ := files.Size(s.repository())
	return total
}

// Prepare deja listo el repositorio. la carpeta de las copias ya tiene que
// existir: si es un disco externo desconectado no hay que empezar otras de cero
func (s Store) Prepare() error {
	if info, err := os.Stat(s.Root); err != nil || !info.IsDir() {
		return i18n.NewError(CodeFolderMissing, i18n.Params{"path": s.Root})
	}
	if s.Exists() {
		return nil
	}
	if err := os.MkdirAll(s.repository(), 0755); err != nil {
		return err
	}
	_, err := s.run(context.Background(), runOptions{}, "init")
	return err
}

var snapshotID = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// find busca una copia por su ID completo
func (s Store) find(id string) (Copy, error) {
	missing := i18n.NewError(CodeNotFound, nil)
	if !snapshotID.MatchString(id) {
		return Copy{}, missing
	}
	copies, err := s.List()
	if err != nil {
		return Copy{}, err
	}
	index := slices.IndexFunc(copies, func(c Copy) bool { return c.ID == id })
	if index < 0 {
		return Copy{}, missing
	}
	return copies[index], nil
}

type snapshot struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Tags    []string  `json:"tags"`
	Summary struct {
		Size  int64 `json:"total_bytes_processed"`
		Added int64 `json:"data_added_packed"`
	} `json:"summary"`
}

// List son las copias guardadas, la mas nueva primero
func (s Store) List() ([]Copy, error) {
	if !s.Exists() {
		return []Copy{}, nil
	}
	// sin bloquear, para poder mirar mientras se hace otra
	out, err := s.run(context.Background(), runOptions{}, "snapshots", "--no-lock")
	if err != nil {
		return nil, err
	}
	var found []snapshot
	if err := json.Unmarshal(out, &found); err != nil {
		return nil, i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
	}
	copies := make([]Copy, 0, len(found))
	for _, each := range found {
		item := Copy{ID: each.ID, Time: each.Time, Size: each.Summary.Size, Added: each.Summary.Added}
		item.applyTags(each.Tags)
		copies = append(copies, item)
	}
	slices.SortFunc(copies, func(a, b Copy) int { return b.Time.Compare(a.Time) })
	return copies, nil
}

// Delete borra una copia y libera lo que solo usaba ella
func (s Store) Delete(id string) error {
	if _, err := s.find(id); err != nil {
		return err
	}
	return s.forget(id)
}

func (s Store) forget(ids ...string) error {
	s.unlock()
	_, err := s.run(context.Background(), runOptions{}, append([]string{"forget", "--prune"}, ids...)...)
	return err
}

// Pin fija una copia para que Clean no la borre, o la suelta. restic la vuelve a
// guardar con otro ID
func (s Store) Pin(id string, pinned bool) error {
	found, err := s.find(id)
	if err != nil || found.Pinned == pinned {
		return err
	}
	change := "--remove"
	if pinned {
		change = "--add"
	}
	s.unlock()
	_, err = s.run(context.Background(), runOptions{}, "tag", change, pinnedTag, id)
	return err
}

// Clean borra las copias automaticas que sobran: quedan las ultimas keep de cada
// tipo. las hechas a mano y las fijadas no se tocan. con keep 0 no borra nada
func (s Store) Clean(keep int) error {
	if keep <= 0 {
		return nil
	}
	copies, err := s.List()
	if err != nil {
		return err
	}
	if ids := excess(copies, keep); len(ids) > 0 {
		return s.forget(ids...)
	}
	return nil
}

// excess son las que borra Clean. copies viene con la mas nueva primero
func excess(copies []Copy, keep int) []string {
	var ids []string
	seen := map[Kind]int{}
	for _, each := range copies {
		if each.Pinned || !slices.Contains(automatic, each.Kind) {
			continue
		}
		if seen[each.Kind]++; seen[each.Kind] > keep {
			ids = append(ids, each.ID)
		}
	}
	return ids
}

// Changed dice si algun archivo de la instancia es mas nuevo que la ultima
// copia. sirve con el servidor detenido
func (s Store) Changed(dir string) (bool, error) {
	copies, err := s.List()
	if err != nil || len(copies) == 0 {
		return true, err
	}
	manifest, err := describe(dir)
	if err != nil {
		return true, err
	}
	latest := copies[0]
	if latest.LoaderType != manifest.LoaderType || latest.MCVersion != manifest.MCVersion || latest.LoaderVersion != manifest.LoaderVersion {
		return true, nil
	}
	names, err := topLevel(dir, s.JarName, manifest.LoaderType != "")
	if err != nil {
		return true, err
	}
	for _, name := range names {
		err := filepath.WalkDir(filepath.Join(dir, name), func(_ string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// borrar algo cambia la fecha de su carpeta
			info, err := entry.Info()
			if err == nil && info.ModTime().After(latest.Time) {
				return errChanged
			}
			return err
		})
		if errors.Is(err, errChanged) {
			return true, nil
		}
		if err != nil {
			return true, err
		}
	}
	return false, nil
}

var errChanged = errors.New("cambio")

// unlock saca los bloqueos que dejo un restic que se corto a la mitad
func (s Store) unlock() {
	_, _ = s.run(context.Background(), runOptions{}, "unlock")
}

// Archive escribe una copia como .zip. ready se llama recien cuando ya se sabe
// que existe, para poder responder con un error antes de empezar
func (s Store) Archive(ctx context.Context, id string, ready func(Copy) io.Writer) error {
	found, err := s.find(id)
	if err != nil {
		return err
	}
	_, err = s.run(ctx, runOptions{out: ready(found)}, "dump", "--archive", "zip", id, "/")
	return err
}

type runOptions struct {
	// donde corre: las rutas de una copia son relativas a la instancia
	dir   string
	stdin io.Reader
	// a donde va la salida. nil la devuelve
	out      io.Writer
	progress Progress
	// los archivos que no pudo leer. nil los toma como un error
	skipped *[]string
}

// message es una linea de restic con --json
type message struct {
	Type    string `json:"message_type"`
	Message string `json:"message"`
	Item    string `json:"item"`
	Total   int64  `json:"total_bytes"`
	// uno al guardar y el otro al restaurar
	Done     int64  `json:"bytes_done"`
	Restored int64  `json:"bytes_restored"`
	Snapshot string `json:"snapshot_id"`
}

// restic termina con esto si guardo la copia pero no pudo leer algun archivo
const exitIncomplete = 3

func (s Store) run(ctx context.Context, options runOptions, args ...string) ([]byte, error) {
	repository, err := filepath.Abs(s.repository())
	if err != nil {
		return nil, err
	}
	// las copias quedan en esta maquina, al lado del mundo sin cifrar: una clave
	// no protegeria nada y perderla las dejaria inservibles
	command := exec.CommandContext(ctx, s.Binary, append([]string{"--repo", repository, "--insecure-no-password", "--no-cache", "--json"}, args...)...)
	command.Dir = options.dir
	command.Stdin = options.stdin
	// lo que alguien tenga configurado para sus propias copias no va aca
	command.Env = append(slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(strings.ToUpper(entry), "RESTIC_")
	}), "RESTIC_PROGRESS_FPS=2")

	var kept, failures bytes.Buffer
	command.Stderr = &failures
	var output io.ReadCloser
	switch {
	case options.out != nil:
		command.Stdout = options.out
	case options.progress != nil:
		if output, err = command.StdoutPipe(); err != nil {
			return nil, err
		}
	default:
		command.Stdout = &kept
	}

	if err := command.Start(); err != nil {
		return nil, i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
	}
	if output != nil {
		readProgress(output, options.progress, &kept)
	}
	err = command.Wait()
	if err == nil {
		return kept.Bytes(), nil
	}

	reason, unread := readFailures(failures.Bytes())
	var exit *exec.ExitError
	if options.skipped != nil && errors.As(err, &exit) && exit.ExitCode() == exitIncomplete {
		*options.skipped = unread
		return kept.Bytes(), nil
	}
	if reason == "" {
		reason = err.Error()
	}
	return nil, i18n.Wrap(err, CodeFailed, i18n.Params{"error": reason})
}

func readProgress(output io.Reader, progress Progress, kept *bytes.Buffer) {
	scanner := bufio.NewScanner(output)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var line message
		if json.Unmarshal(scanner.Bytes(), &line) == nil && line.Type == "status" {
			progress(max(line.Done, line.Restored), line.Total)
			continue
		}
		kept.Write(scanner.Bytes())
		kept.WriteByte('\n')
	}
	// si no se vacia, restic queda trabado escribiendo
	_, _ = io.Copy(io.Discard, output)
}

// readFailures separa el motivo del fallo de los archivos que no pudo leer
func readFailures(output []byte) (reason string, unread []string) {
	for line := range strings.Lines(string(output)) {
		line = strings.TrimSpace(line)
		var parsed message
		if json.Unmarshal([]byte(line), &parsed) != nil {
			if reason == "" {
				reason = strings.TrimPrefix(line, "Fatal: ")
			}
			continue
		}
		switch parsed.Type {
		case "error":
			if parsed.Item != "" {
				unread = append(unread, filepath.ToSlash(parsed.Item))
			}
		case "exit_error":
			reason = strings.TrimPrefix(parsed.Message, "Fatal: ")
		}
	}
	return reason, unread
}
