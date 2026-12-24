package config

import (
	"encoding/json"
	"minecraft-manager/internal/approot"
	"os"
	"runtime"
)

type Config struct {
	JavaPath       string `json:"java_path"`
	JarName        string `json:"jar_name"`
	RAMGB          int    `json:"ram_gb"`
	PlayitPath     string `json:"playit_path"`
	NgrokPath      string `json:"ngrok_path"`
	NgrokAuthToken string `json:"ngrok_authtoken,omitempty"`
	// donde se guardan los backups. vacio = backups/, al lado del programa
	BackupsPath string `json:"backups_path,omitempty"`
	// la clave para buscar mods en CurseForge, propia de cada uno
	CurseForgeAPIKey   string `json:"curseforge_api_key,omitempty"`
	DisableUpdateCheck bool   `json:"disable_update_check,omitempty"`
	// "es" o "en". vacio = el idioma del sistema (ingles si no esta traducido)
	Language string `json:"language,omitempty"`
}

func DefaultConfig() *Config {
	return &Config{
		JavaPath:   "java",
		JarName:    "server.jar",
		RAMGB:      4,
		PlayitPath: defaultPlayitPath(),
		NgrokPath:  defaultNgrokPath(),
	}
}

func defaultPlayitPath() string {
	if runtime.GOOS == "windows" {
		return "playit.exe"
	}
	return "playit"
}

func defaultNgrokPath() string {
	if runtime.GOOS == "windows" {
		return "ngrok.exe"
	}
	return "ngrok"
}

func Load() (*Config, error) {
	configPath := getConfigPath()

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		defaultCfg := DefaultConfig()
		if err := saveConfig(configPath, defaultCfg); err != nil {
			return nil, err
		}
		return anchorToolPaths(defaultCfg), nil
	}

	file, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(file, &cfg); err != nil {
		return nil, err
	}

	return anchorToolPaths(&cfg), nil
}

func saveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func getConfigPath() string {
	return approot.Path("config.json")
}

func anchorToolPaths(cfg *Config) *Config {
	cfg.PlayitPath = approot.Resolve(cfg.PlayitPath)
	cfg.NgrokPath = approot.Resolve(cfg.NgrokPath)
	return cfg
}
