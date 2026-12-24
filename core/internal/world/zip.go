package world

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/procstats"
)

// el mismo comienzo que las carpetas de trabajo de las copias, que no se guardan
const workPrefix = ".msm-world-"

// lo que se corto junto con el panel deja su archivo o su carpeta
const staleAfter = 24 * time.Hour

func NewUpload(instanceDir string) (*os.File, error) {
	entries, err := os.ReadDir(instanceDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && strings.HasPrefix(entry.Name(), workPrefix) && time.Since(info.ModTime()) > staleAfter {
			_ = os.RemoveAll(filepath.Join(instanceDir, entry.Name()))
		}
	}
	return os.CreateTemp(instanceDir, workPrefix+"*.zip")
}

type packed struct {
	name string
	// carpeta adentro del zip, terminada en / o vacia
	root string
	// las dimensiones que vienen al lado, como las guarda Paper
	apart []dimension
}

type entry struct {
	path string
	file *zip.File
}

func readEntries(archive *zip.Reader) []entry {
	var entries []entry
	for _, file := range archive.File {
		// algunos programas de Windows ponen \ en vez de /
		name := strings.TrimPrefix(strings.ReplaceAll(file.Name, `\`, "/"), "./")
		if strings.HasSuffix(name, "/") || !file.Mode().IsRegular() || strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == "session.lock" {
			continue
		}
		entries = append(entries, entry{name, file})
	}
	return entries
}

func findPacked(entries []entry) ([]packed, error) {
	has := func(prefix string) bool {
		return slices.ContainsFunc(entries, func(each entry) bool { return strings.HasPrefix(each.path, prefix) })
	}
	var roots []string
	for _, each := range entries {
		if folder, file := path.Split(each.path); file == "level.dat" {
			roots = append(roots, folder)
		}
	}
	var found []packed
	for _, root := range roots {
		if slices.ContainsFunc(roots, func(other string) bool {
			return root != other && (strings.HasPrefix(root, other) || isDimensionOf(strings.TrimSuffix(root, "/"), strings.TrimSuffix(other, "/")))
		}) {
			continue
		}
		if has(root+"db/") && has(root+"levelname.txt") {
			return nil, i18n.NewError(CodeBedrock, nil)
		}
		item := packed{name: path.Base(strings.TrimSuffix(root, "/")), root: root}
		if root == "" {
			item.name = ""
		} else {
			for _, each := range dimensions {
				if has(strings.TrimSuffix(root, "/") + each.suffix + "/" + each.folder + "/") {
					item.apart = append(item.apart, each)
				}
			}
		}
		found = append(found, item)
	}
	if len(found) == 0 {
		return nil, i18n.NewError(CodeNoWorld, nil)
	}
	return found, nil
}

// destination dice donde queda un archivo del zip. apart es si el servidor guarda
// las dimensiones al lado; si no, se meten adentro del mundo. al reves no hace
// falta: Paper las saca solo al iniciar
func (p packed) destination(name, file string, apart bool) (string, bool) {
	if rest, ok := strings.CutPrefix(file, p.root); ok {
		replaced := slices.ContainsFunc(p.apart, func(each dimension) bool { return strings.HasPrefix(rest, each.folder+"/") })
		return name + "/" + rest, !replaced
	}
	for _, each := range p.apart {
		rest, ok := strings.CutPrefix(file, strings.TrimSuffix(p.root, "/")+each.suffix+"/")
		if !ok {
			continue
		}
		if apart {
			return name + each.suffix + "/" + rest, true
		}
		return name + "/" + rest, strings.HasPrefix(rest, each.folder+"/")
	}
	return "", false
}

type ImportOptions struct {
	// como se llamaba el zip, para cuando el mundo viene suelto
	Filename string
	Apart    bool
	Progress func(done, total int64)
}

func Import(instanceDir, archivePath string, options ImportOptions) error {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return i18n.Wrap(err, CodeNotZip, nil)
	}
	defer archive.Close()
	entries := readEntries(&archive.Reader)
	worlds, err := findPacked(entries)
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp(instanceDir, workPrefix+"*")
	if err != nil {
		return failed(options.Filename, err)
	}
	defer os.RemoveAll(work)
	root, err := os.OpenRoot(work)
	if err != nil {
		return failed(options.Filename, err)
	}
	defer root.Close()

	type copyOf struct {
		entry
		to string
	}
	var pending []copyOf
	var total int64
	for i, each := range worlds {
		for _, item := range entries {
			if to, ok := each.destination(fmt.Sprint(i), item.path, options.Apart); ok {
				pending = append(pending, copyOf{item, to})
				total += int64(item.file.UncompressedSize64)
			}
		}
	}
	if free, size, err := procstats.DiskSpace(instanceDir); err == nil && size > 0 && total >= 0 && uint64(total) > free {
		return i18n.NewError(CodeNoSpace, i18n.Params{"needMB": total >> 20, "freeMB": free >> 20})
	}

	var done int64
	for _, item := range pending {
		if err := unpack(root, item.file, item.to); err != nil {
			return failed(item.path, err)
		}
		done += int64(item.file.UncompressedSize64)
		options.Progress(done, total)
	}
	// Windows no deja mover una carpeta con algo abierto adentro
	root.Close()
	for i, each := range worlds {
		wanted := each.name
		if wanted == "" {
			wanted = strings.TrimSuffix(options.Filename, filepath.Ext(options.Filename))
		}
		name := freeName(instanceDir, wanted)
		if undo, err := moveAll(filepath.Join(work, fmt.Sprint(i)), filepath.Join(instanceDir, name)); err != nil {
			undo()
			return failed(name, err)
		}
	}
	return nil
}

func unpack(root *os.Root, file *zip.File, to string) error {
	name, err := files.Clean(to)
	if err != nil {
		return err
	}
	if err := root.MkdirAll(path.Dir(name), 0755); err != nil {
		return err
	}
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.Create(name)
	if err != nil {
		return err
	}
	// el tamano lo dice el zip: uno que mienta podria llenar el disco
	size := int64(file.UncompressedSize64)
	written, err := io.Copy(out, io.LimitReader(in, size+1))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil && written != size {
		err = zip.ErrFormat
	}
	return err
}

// Export deja las dimensiones adentro del mundo, como las guarda el juego: asi
// sirve igual en un solo jugador, en cualquier servidor y para volver a subirlo.
// check se llama antes de cada archivo
func Export(instanceDir, name string, apart bool, ready func() io.Writer, check func() error) error {
	if _, err := find(instanceDir, name); err != nil {
		return err
	}
	dir := filepath.Join(instanceDir, filepath.FromSlash(name))
	base := path.Base(name)
	parts := []struct{ from, to string }{{dir, base}}
	var skipped []string
	for _, each := range dimensions {
		inside, beside := filepath.Join(dir, each.folder), filepath.Join(dir+each.suffix, each.folder)
		if isDir(beside) && (apart || !isDir(inside)) {
			parts = append(parts, struct{ from, to string }{beside, base + "/" + each.folder})
			skipped = append(skipped, each.folder)
		}
	}

	out := zip.NewWriter(ready())
	for i, part := range parts {
		// puede ser un enlace a otro disco, y WalkDir no los sigue
		from, err := filepath.EvalSymlinks(part.from)
		if err != nil {
			return err
		}
		err = filepath.WalkDir(from, func(file string, item fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			inner, err := filepath.Rel(from, file)
			if err != nil {
				return err
			}
			if item.IsDir() {
				if i == 0 && slices.Contains(skipped, inner) {
					return filepath.SkipDir
				}
				return nil
			}
			if !item.Type().IsRegular() || item.Name() == "session.lock" {
				return nil
			}
			if err := check(); err != nil {
				return err
			}
			return pack(out, file, part.to+"/"+filepath.ToSlash(inner))
		})
		if err != nil {
			return err
		}
	}
	return out.Close()
}

func pack(out *zip.Writer, source, name string) error {
	in, err := os.Open(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name, header.Method = name, zip.Deflate
	// ya vienen comprimidos por dentro
	if extension := filepath.Ext(name); extension == ".mca" || extension == ".mcc" || extension == ".dat" {
		header.Method = zip.Store
	}
	to, err := out.CreateHeader(header)
	if err == nil {
		_, err = io.Copy(to, in)
	}
	return err
}
