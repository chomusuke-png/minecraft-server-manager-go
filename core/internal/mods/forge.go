package mods

import (
	"archive/zip"
	"io"
	"minecraft-manager/internal/i18n"

	"github.com/BurntSushi/toml"
)

type forgeDependency struct {
	ModID string `toml:"modId"`
	Side  string `toml:"side"`
	// Forge y NeoForge viejo usan mandatory; NeoForge nuevo, type
	Mandatory *bool  `toml:"mandatory"`
	Type      string `toml:"type"`
}

type forgeMod struct {
	ModID       string `toml:"modId"`
	Version     string `toml:"version"`
	DisplayName string `toml:"displayName"`
}

type forgeModsToml struct {
	// la marca oficial de Forge desde 1.20.2: el mod no se carga en un servidor
	ClientSideOnly bool `toml:"clientSideOnly"`
	// "javafml", o el ID de otro mod que sabe cargar a este
	ModLoader string `toml:"modLoader"`

	Mods         []forgeMod                   `toml:"mods"`
	Dependencies map[string][]forgeDependency `toml:"dependencies"`
}

func getForgeModEnvironment(jarPath string) (string, error) {
	meta, err := readForgeModsToml(jarPath)
	if err != nil {
		return "", err
	}
	if isForgeModClientOnly(meta) {
		return "client", nil
	}
	return "*", nil
}

func readForgeModsToml(jarPath string) (forgeModsToml, error) {
	zipReader, err := zip.OpenReader(jarPath)
	if err != nil {
		return forgeModsToml{}, err
	}
	defer zipReader.Close()

	for _, name := range []string{"META-INF/neoforge.mods.toml", "META-INF/mods.toml"} {
		for _, zipEntry := range zipReader.File {
			if zipEntry.Name != name {
				continue
			}
			return parseForgeModsToml(zipEntry)
		}
	}

	return forgeModsToml{}, i18n.Errorf("mods.toml no encontrado")
}

func parseForgeModsToml(zipEntry *zip.File) (forgeModsToml, error) {
	entryReader, err := zipEntry.Open()
	if err != nil {
		return forgeModsToml{}, err
	}
	defer entryReader.Close()

	content, err := io.ReadAll(entryReader)
	if err != nil {
		return forgeModsToml{}, err
	}

	var meta forgeModsToml
	err = toml.Unmarshal(content, &meta)
	return meta, err
}

func isForgeModClientOnly(meta forgeModsToml) bool {
	if meta.ClientSideOnly {
		return true
	}
	if len(meta.Mods) == 0 {
		return false
	}

	for _, mod := range meta.Mods {
		if !selfDeclaresClientOnly(meta.Dependencies[mod.ModID], mod.ModID) {
			return false
		}
	}
	return true
}

func selfDeclaresClientOnly(deps []forgeDependency, modID string) bool {
	for _, dep := range deps {
		if dep.ModID == modID && dep.Side == "CLIENT" {
			return true
		}
	}
	return false
}
