// el paquete files da acceso a los archivos de una instancia desde el panel.
// todo pasa por os.Root, que no deja salir de la carpeta ni con ".." ni con un
// enlace simbolico
package files

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"minecraft-manager/internal/i18n"
)

const (
	// MaxTextBytes es lo mas grande que se abre para leer o editar. lo demas se
	// descarga
	MaxTextBytes = 1 << 20
	// MaxUploadBytes alcanza para subir un mundo comprimido
	MaxUploadBytes = 2 << 30
)

const (
	CodeNotFound    = "file.not_found"
	CodePathInvalid = "file.path_invalid"
	CodeNotText     = "file.not_text"
	CodeTooLarge    = "file.too_large"
	CodeExists      = "file.exists"
	CodeChanged     = "file.changed"
	CodeProtected   = "file.protected"
	CodeFailed      = "file.failed"
)

// el bloqueo entre el menu de consola y el panel: tocarlo dejaria que los dos
// usen la instancia a la vez
const lockFile = "instance.lock"

// Entry es un archivo o carpeta de la lista
type Entry struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Text es el contenido de un archivo de texto
type Text struct {
	Content  string    `json:"content"`
	Modified time.Time `json:"modified"`
}

// clean valida una ruta relativa a la instancia, con "/". "" es la raiz
func clean(name string) (string, error) {
	if name == "" {
		return ".", nil
	}
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, `\:`) {
		return "", i18n.NewError(CodePathInvalid, nil)
	}
	for part := range strings.SplitSeq(name, "/") {
		// Windows ignora el punto o el espacio del final: "a." seria otro nombre
		// para "a"
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || strings.ContainsFunc(part, func(r rune) bool { return r < ' ' }) {
			return "", i18n.NewError(CodePathInvalid, nil)
		}
	}
	return name, nil
}

// writable valida una ruta que se va a cambiar
func writable(name string) (string, error) {
	cleaned, err := clean(name)
	if err != nil {
		return "", err
	}
	if cleaned == "." || strings.EqualFold(cleaned, lockFile) {
		return "", i18n.NewError(CodeProtected, i18n.Params{"name": name})
	}
	return cleaned, nil
}

func translate(err error, name string) error {
	var translatable *i18n.Error
	switch {
	case err == nil || errors.As(err, &translatable):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return i18n.Wrap(err, CodeNotFound, i18n.Params{"name": name})
	}
	return i18n.Wrap(err, CodeFailed, i18n.Params{"name": name, "error": err})
}

// List devuelve lo que hay en una carpeta, primero las carpetas
func List(dir, name string) ([]Entry, error) {
	cleaned, err := clean(name)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, translate(err, name)
	}
	defer root.Close()

	folder, err := root.Open(cleaned)
	if err != nil {
		return nil, translate(err, name)
	}
	defer folder.Close()
	found, err := folder.ReadDir(-1)
	if err != nil {
		return nil, translate(err, name)
	}

	entries := make([]Entry, 0, len(found))
	for _, each := range found {
		info, err := each.Info()
		if err != nil {
			// el servidor lo borro recien
			continue
		}
		entry := Entry{Name: each.Name(), Dir: each.IsDir(), Modified: info.ModTime()}
		if !entry.Dir {
			entry.Size = info.Size()
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

// Open abre un archivo para descargarlo
func Open(dir, name string) (*os.File, os.FileInfo, error) {
	cleaned, err := clean(name)
	if err != nil {
		return nil, nil, err
	}
	file, err := os.OpenInRoot(dir, cleaned)
	if err != nil {
		return nil, nil, translate(err, name)
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = i18n.NewError(CodeNotFound, i18n.Params{"name": name})
	}
	if err != nil {
		file.Close()
		return nil, nil, translate(err, name)
	}
	return file, info, nil
}

// ReadText lee un archivo para mostrarlo o editarlo
func ReadText(dir, name string) (Text, error) {
	file, info, err := Open(dir, name)
	if err != nil {
		return Text{}, err
	}
	defer file.Close()
	// un log puede crecer mientras se lee: el limite va en la lectura
	data, err := io.ReadAll(io.LimitReader(file, MaxTextBytes+1))
	if err != nil {
		return Text{}, translate(err, name)
	}
	if len(data) > MaxTextBytes {
		return Text{}, i18n.NewError(CodeTooLarge, i18n.Params{"name": name, "maxMB": MaxTextBytes >> 20})
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return Text{}, i18n.NewError(CodeNotText, i18n.Params{"name": name})
	}
	return Text{Content: string(data), Modified: info.ModTime()}, nil
}

// WriteText guarda lo editado. modified es la fecha con que se abrio: si el
// archivo cambio despues, por ejemplo porque lo escribio el servidor, no se pisa
func WriteText(dir, name, content string, modified time.Time) (Text, error) {
	cleaned, err := writable(name)
	if err != nil {
		return Text{}, err
	}
	current, err := ReadText(dir, name)
	if err != nil {
		return Text{}, err
	}
	if !current.Modified.Equal(modified) {
		return Text{}, i18n.NewError(CodeChanged, i18n.Params{"name": name})
	}
	if len(content) > MaxTextBytes {
		return Text{}, i18n.NewError(CodeTooLarge, i18n.Params{"name": name, "maxMB": MaxTextBytes >> 20})
	}
	// el navegador siempre manda \n: se dejan los saltos que ya tenia
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.Contains(current.Content, "\r\n") {
		content = strings.ReplaceAll(content, "\n", "\r\n")
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return Text{}, translate(err, name)
	}
	defer root.Close()
	if err := replace(root, cleaned, strings.NewReader(content)); err != nil {
		return Text{}, translate(err, name)
	}
	return ReadText(dir, name)
}

// Save guarda un archivo subido en la carpeta folder. sin overwrite no pisa uno
// que ya exista
func Save(dir, folder, filename string, content io.Reader, overwrite bool) error {
	// antes de unirlas, porque path.Join arregla las rutas mal escritas
	parent, err := clean(folder)
	if err != nil {
		return err
	}
	if filename == "" || strings.Contains(filename, "/") {
		return i18n.NewError(CodePathInvalid, nil)
	}
	name, err := writable(path.Join(parent, filename))
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return translate(err, name)
	}
	defer root.Close()

	if existing, err := root.Stat(name); err == nil && (!overwrite || existing.IsDir()) {
		return i18n.NewError(CodeExists, i18n.Params{"name": name})
	}
	return translate(replace(root, name, content), name)
}

// replace escribe aparte y recien al final reemplaza, para que un corte a la
// mitad no deje el archivo roto
func replace(root *os.Root, name string, content io.Reader) error {
	mode := fs.FileMode(0644)
	if info, err := root.Stat(name); err == nil {
		mode = info.Mode().Perm()
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	temporary := path.Join(path.Dir(name), ".msm-"+hex.EncodeToString(suffix)+".tmp")

	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = root.Rename(temporary, name)
	}
	if err != nil {
		_ = root.Remove(temporary)
	}
	return err
}

// Remove borra un archivo, o una carpeta con todo lo que tiene
func Remove(dir, name string) error {
	cleaned, err := writable(name)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return translate(err, name)
	}
	defer root.Close()
	if _, err := root.Lstat(cleaned); err != nil {
		return translate(err, name)
	}
	return translate(root.RemoveAll(cleaned), name)
}

// Size suma lo que ocupan los archivos de una carpeta. no sigue enlaces, y
// saltea lo que el servidor borre mientras se recorre
func Size(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			if name == dir {
				return err
			}
			return nil
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}
