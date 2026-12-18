package instance

import (
	"encoding/json"
	"minecraft-manager/internal/i18n"
	"os"
	"path/filepath"
)

type InstanceMeta struct {
	LoaderType     string   `json:"loader_type"`               // "paper", "fabric", "quilt", "forge", "neoforge", "arclight", "vanilla"
	MCVersion      string   `json:"mc_version"`                //
	LoaderVersion  string   `json:"loader_version,omitempty"`  // build de Paper, versión de loader de Fabric/Quilt/Forge/NeoForge, <base>-<versión> en Arclight; vacío en Vanilla
	RAMGB          int      `json:"ram_gb,omitempty"`          // 0 = usar el valor global de config.json
	LaunchArgs     []string `json:"launch_args,omitempty"`     // reemplaza el ejecutable de arranque si el loader no produce su .jar
	JavaPath       string   `json:"java_path,omitempty"`       // pisa el path de java por si la instalacion requiere otra version
	JavaMajor      int      `json:"java_major,omitempty"`      // el java que pide mojang para mc_version; 0 = usar la tabla interna
	BackupKeepMin  int      `json:"backup_keep_min,omitempty"` // BackupKeepMin pisa el backup_keep_min global. 0 = usar el valor global.
	TunnelProvider string   `json:"tunnel_provider,omitempty"` // "playit", "ngrok", "none".
}

func SaveMeta(instanceDir string, meta InstanceMeta) error {
	path := filepath.Join(instanceDir, "instance.json")
	data, err := json.MarshalIndent(meta, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func LoadMeta(instanceDir string) (*InstanceMeta, error) {
	path := filepath.Join(instanceDir, "instance.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, i18n.Errorf("no se encontró metadata de la instancia: %w", err)
	}
	var meta InstanceMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// Installed son los datos que deja una instalacion de loader, los que hay que
// guardar en instance.json para poder arrancarla despues
type Installed struct {
	LoaderType    string
	MCVersion     string
	LoaderVersion string
	LaunchArgs    []string
	JavaPath      string
	JavaMajor     int
}

// ApplyInstall pisa los datos de la instalacion anterior y deja intacto lo
// demas (RAM, tunel, minimo de backups)
func (m *InstanceMeta) ApplyInstall(installed Installed) {
	m.LoaderType = installed.LoaderType
	m.MCVersion = installed.MCVersion
	m.LoaderVersion = installed.LoaderVersion
	m.LaunchArgs = installed.LaunchArgs
	m.JavaPath = installed.JavaPath
	m.JavaMajor = installed.JavaMajor
}
