package world

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/properties"
)

const (
	CodeNotFound    = "world.not_found"
	CodeExists      = "world.exists"
	CodeNameInvalid = "world.name_invalid"
	CodeNotZip      = "world.not_zip"
	CodeNoWorld     = "world.none_in_zip"
	CodeBedrock     = "world.bedrock"
	CodeNoSpace     = "world.no_space"
	CodeFailed      = "world.failed"
)

const maxName = 48

// Paper guarda el nether y el end en carpetas al lado del mundo; los demas,
// adentro de el
type dimension struct{ suffix, folder string }

var dimensions = []dimension{{"_nether", "DIM-1"}, {"_the_end", "DIM1"}}

type World struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
	// falso si es el que se va a crear al iniciar
	Exists bool  `json:"exists"`
	Bytes  int64 `json:"bytes"`
	Info
}

func List(instanceDir string) ([]World, error) {
	entries, err := os.ReadDir(instanceDir)
	if err != nil {
		return nil, err
	}
	active := activeName(instanceDir)
	var names []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") && hasLevel(filepath.Join(instanceDir, entry.Name())) {
			names = append(names, entry.Name())
		}
	}
	// server.properties se edita a mano y puede apuntar afuera de la instancia
	active, err = files.Clean(active)
	usable := err == nil && active != "."
	if usable && !slices.ContainsFunc(names, func(name string) bool { return sameFolder(instanceDir, name, active) }) {
		names = append(names, active)
	}

	worlds := []World{}
	for _, name := range names {
		if slices.ContainsFunc(names, func(base string) bool { return isDimensionOf(name, base) }) {
			continue
		}
		dir := filepath.Join(instanceDir, filepath.FromSlash(name))
		found := World{Name: name, Active: usable && (sameFolder(instanceDir, name, active)), Exists: hasLevel(dir)}
		if found.Exists {
			// uno danado se muestra igual, para poder borrarlo
			found.Info, _ = readDir(dir)
		}
		for _, folder := range folders(dir) {
			size, err := files.Size(folder)
			if err != nil {
				return nil, err
			}
			found.Bytes += size
		}
		worlds = append(worlds, found)
	}
	slices.SortStableFunc(worlds, func(a, b World) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return worlds, nil
}

// Active es el que dice server.properties, exista o no
func Active(instanceDir string) string { return activeName(instanceDir) }

func IsActive(instanceDir, name string) bool {
	return sameFolder(instanceDir, name, activeName(instanceDir))
}

func hasLevel(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "level.dat"))
	return err == nil && info.Mode().IsRegular()
}

// en Windows "World" y "world" son la misma
func sameFolder(instanceDir, a, b string) bool {
	if a == b {
		return true
	}
	first, err := os.Stat(filepath.Join(instanceDir, a))
	if err != nil {
		return false
	}
	second, err := os.Stat(filepath.Join(instanceDir, b))
	return err == nil && os.SameFile(first, second)
}

func isDimensionOf(name, base string) bool {
	return slices.ContainsFunc(dimensions, func(each dimension) bool { return name == base+each.suffix })
}

// las que existan de un mundo: la suya y las de sus dimensiones
func folders(dir string) []string {
	var found []string
	for _, suffix := range []string{"", dimensions[0].suffix, dimensions[1].suffix} {
		if isDir(dir + suffix) {
			found = append(found, dir+suffix)
		}
	}
	return found
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// solo se toca lo que sale en la lista, asi un nombre inventado no llega a otra
// carpeta
func find(instanceDir, name string) (World, error) {
	worlds, err := List(instanceDir)
	if err != nil {
		return World{}, err
	}
	for _, each := range worlds {
		if each.Name == name && each.Exists {
			return each, nil
		}
	}
	return World{}, i18n.NewError(CodeNotFound, i18n.Params{"name": name})
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)

// de estas el servidor carga programas o configuracion: con un mundo que se llame
// asi se podria dejar un plugin sin tener permiso
var reserved = []string{
	"plugins", "mods", "config", "defaultconfigs", "kubejs", "scripts", "libraries", "versions", "cache", "bundler",
	"logs", "crash-reports", "debug", "datapacks", "resourcepacks", "bluemap", "global_packs", "openloader",
}

func allowedName(name string) bool {
	return len(name) <= maxName && validName.MatchString(name) && !strings.HasSuffix(name, ".") &&
		!slices.Contains(reserved, strings.ToLower(name)) &&
		!slices.ContainsFunc(dimensions, func(each dimension) bool { return strings.HasSuffix(strings.ToLower(name), each.suffix) })
}

func taken(instanceDir, name string) bool {
	for _, suffix := range []string{"", dimensions[0].suffix, dimensions[1].suffix} {
		if _, err := os.Lstat(filepath.Join(instanceDir, name+suffix)); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

func checkNewName(instanceDir, name string) error {
	if !allowedName(name) {
		return i18n.NewError(CodeNameInvalid, i18n.Params{"max": maxName})
	}
	if taken(instanceDir, name) {
		return i18n.NewError(CodeExists, i18n.Params{"name": name})
	}
	return nil
}

var notAllowed = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func freeName(instanceDir, wanted string) string {
	base := strings.Trim(notAllowed.ReplaceAllString(wanted, "_"), "._")
	// deja lugar para el numero
	base = strings.TrimRight(base[:min(len(base), maxName-4)], ".")
	if base == "" {
		base = "world"
	}
	if !allowedName(base) {
		base += "_1"
	}
	name := base
	for i := 2; taken(instanceDir, name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}

func Create(instanceDir, name, seed, levelType string) error {
	if err := checkNewName(instanceDir, name); err != nil {
		return err
	}
	return properties.NewWorld(instanceDir, name, seed, levelType)
}

func Use(instanceDir, name string) error {
	if _, err := find(instanceDir, name); err != nil {
		return err
	}
	return properties.UseWorld(instanceDir, name)
}

func Rename(instanceDir, name, wanted string) error {
	found, err := find(instanceDir, name)
	if err != nil {
		return err
	}
	if err := checkNewName(instanceDir, wanted); err != nil {
		return err
	}
	from, to := filepath.Join(instanceDir, filepath.FromSlash(name)), filepath.Join(instanceDir, wanted)
	undo, err := moveAll(from, to)
	if err == nil && found.Active {
		err = properties.UseWorld(instanceDir, wanted)
	}
	if err != nil {
		undo()
		return failed(name, err)
	}
	return nil
}

func moveAll(from, to string) (undo func(), err error) {
	var done []string
	undo = func() {
		for _, suffix := range done {
			_ = files.Rename(to+suffix, from+suffix)
		}
	}
	for _, folder := range folders(from) {
		suffix := strings.TrimPrefix(folder, from)
		if err := files.Rename(folder, to+suffix); err != nil {
			return undo, err
		}
		done = append(done, suffix)
	}
	return undo, nil
}

func Delete(instanceDir, name string) error {
	if _, err := find(instanceDir, name); err != nil {
		return err
	}
	trash, err := os.MkdirTemp(instanceDir, workPrefix+"*")
	if err != nil {
		return failed(name, err)
	}
	// primero se saca entero: si algo lo esta usando falla aca, y no a medio borrar
	undo, err := moveAll(filepath.Join(instanceDir, filepath.FromSlash(name)), filepath.Join(trash, "world"))
	if err != nil {
		undo()
		// solo si quedo vacia: si no se pudo volver atras, ahi esta el mundo
		_ = os.Remove(trash)
		return failed(name, err)
	}
	if err := os.RemoveAll(trash); err != nil {
		return failed(name, err)
	}
	return nil
}

func failed(name string, err error) error {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return err
	}
	return i18n.Wrap(err, CodeFailed, i18n.Params{"name": name, "error": err})
}
