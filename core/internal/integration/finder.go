package integration

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"minecraft-manager/internal/mods"
)

// Finder busca el .jar de una integracion en las instancias
type Finder struct {
	// Plugin y Mod son su nombre como plugin, en minusculas, y su ID como mod
	Plugin, Mod string

	mu    sync.Mutex
	found map[string]Installed
}

// Installed es el .jar que hay en una instancia, vacio si no hay ninguno
type Installed struct {
	Jar    string
	Plugin bool
	// de cuando eran las carpetas al buscarlo
	seen [2]time.Time
}

// Find lo busca abriendo los .jar. las ventanas preguntan cada pocos segundos,
// asi que solo se vuelve a buscar si cambiaron las carpetas
func (f *Finder) Find(instanceDir string) Installed {
	var seen [2]time.Time
	for i, folder := range []mods.Kind{mods.KindPlugins, mods.KindMods} {
		if info, err := os.Stat(filepath.Join(instanceDir, string(folder))); err == nil {
			seen[i] = info.ModTime()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if found, ok := f.found[instanceDir]; ok && found.seen == seen {
		return found
	}
	found := Installed{seen: seen}
	if plugin := mods.InstalledPlugins(instanceDir)[f.Plugin]; plugin.Enabled {
		found.Jar, found.Plugin = plugin.Jar, true
	} else {
		found.Jar = mods.EnabledMod(instanceDir, f.Mod)
	}
	if f.found == nil {
		f.found = map[string]Installed{}
	}
	f.found[instanceDir] = found
	return found
}
