package chunky

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/world"
)

// el servidor lo escribe al abrir cada mundo: con uno guardado que no abrio,
// Chunky no puede hacer nada
func loaded(instanceDir, name string, since time.Time) bool {
	main := filepath.Base(world.Dir(instanceDir))
	if belongs(name, main) || strings.Contains(name, ":") {
		return true
	}
	info, err := os.Stat(filepath.Join(instanceDir, filepath.FromSlash(name), "session.lock"))
	return err == nil && !info.ModTime().Before(since)
}

func belongs(name, worldName string) bool {
	rest, ok := strings.CutPrefix(name, worldName)
	return ok && (rest == "" || rest == "_nether" || rest == "_the_end" || strings.HasPrefix(rest, "/"))
}

// como mod, Chunky llama igual a las dimensiones de cualquier mundo
// ("minecraft:overworld"): las tareas del que se deja de usar se apartan, para que
// no parezcan del nuevo
func modTasks(instanceDir string) string { return filepath.Join(instanceDir, dataDirs[1], "tasks") }

func setAside(instanceDir, name string) string {
	return modTasks(instanceDir) + "-" + strings.ReplaceAll(name, "/", "_")
}

func move(from, to string) error {
	if _, err := os.Stat(from); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	return files.Rename(from, to)
}

func (*Chunky) WorldUsed(instanceDir, before, now string) error {
	if before == now {
		return nil
	}
	if err := move(modTasks(instanceDir), setAside(instanceDir, before)); err != nil {
		return err
	}
	return move(setAside(instanceDir, now), modTasks(instanceDir))
}

func (*Chunky) WorldRenamed(instanceDir, before, now string) error {
	if err := move(setAside(instanceDir, before), setAside(instanceDir, now)); err != nil {
		return err
	}
	return eachPluginTask(instanceDir, before, func(root, path, name string, data []byte) error {
		renamed := now + strings.TrimPrefix(name, before)
		to := filepath.Join(root, filepath.FromSlash(renamed)+".properties")
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(to, worldLine.ReplaceAllLiteral(data, []byte("world="+renamed)), 0644); err != nil {
			return err
		}
		return os.Remove(path)
	})
}

func (*Chunky) WorldDeleted(instanceDir, name string, active bool) error {
	dir := setAside(instanceDir, name)
	if active {
		dir = modTasks(instanceDir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return eachPluginTask(instanceDir, name, func(_, path, _ string, _ []byte) error { return os.Remove(path) })
}

var worldLine = regexp.MustCompile(`(?m)^world=[^\r\n]*`)

func eachPluginTask(instanceDir, worldName string, do func(root, path, name string, data []byte) error) error {
	root := filepath.Join(instanceDir, dataDirs[0], "tasks")
	// se junta antes de cambiar nada, para no volver a encontrar lo recien escrito
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".properties" {
			paths = append(paths, path)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(string(worldLine.Find(data)), "world=")
		if !belongs(name, worldName) {
			continue
		}
		if err := do(root, path, name, data); err != nil {
			return err
		}
	}
	return nil
}
