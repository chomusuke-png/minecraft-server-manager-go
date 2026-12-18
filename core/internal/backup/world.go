package backup

import (
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/properties"
)

// el mundo se guarda en la carpeta que dice level-name en server.properties,
// "world" si no dice nada. Paper y los demas forks de Bukkit guardan el nether
// y el end aparte, en <level-name>_nether y <level-name>_the_end; vanilla,
// Fabric y Forge los guardan adentro de la principal
const defaultLevelName = "world"

// LevelName es la carpeta del mundo de la instancia
func LevelName(serverDir string) (string, error) {
	value, ok := properties.Value(serverDir, "level-name")
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		return defaultLevelName, nil
	}
	if !validLevelName(value) {
		return "", i18n.NewError("backup.level_name_unsupported", i18n.Params{"level": value})
	}
	return value, nil
}

// validLevelName acepta un nombre de carpeta suelto: sin barras, sin ':' y sin
// '.' o '..', que harian que el backup leyera o escribiera fuera de la instancia
func validLevelName(name string) bool {
	if name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
		return false
	}
	for _, r := range name {
		if r < 0x20 {
			return false
		}
	}
	return true
}

// worldDirsFor son las tres carpetas de un mundo
func worldDirsFor(level string) []string {
	return []string{level, level + "_nether", level + "_the_end"}
}

// isDimensionDir dice si la carpeta es el nether o el end de otro mundo
func isDimensionDir(dir string) bool {
	return strings.HasSuffix(dir, "_nether") || strings.HasSuffix(dir, "_the_end")
}
