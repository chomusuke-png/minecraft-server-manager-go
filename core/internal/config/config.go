package config

import (
	"encoding/json"
	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/private"
	"os"
	"runtime"
)

type Config struct {
	JavaPath         string `json:"java_path"`
	JarName          string `json:"jar_name"`
	RAMGB            int    `json:"ram_gb"`
	PlayitPath       string `json:"playit_path"`
	NgrokPath        string `json:"ngrok_path"`
	NgrokAuthToken   string `json:"ngrok_authtoken,omitempty"`
	BackupsPath      string `json:"backups_path,omitempty"`
	CurseForgeAPIKey string `json:"curseforge_api_key,omitempty"`
	CloudflareToken  string `json:"cloudflare_token,omitempty"`
	// las que se apagan, y no las activas: una nueva viene encendida
	DisabledIntegrations []string `json:"disabled_integrations,omitempty"`
	DisableUpdateCheck   bool     `json:"disable_update_check,omitempty"`
	Language             string   `json:"language,omitempty"`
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
	// las versiones anteriores la dejaban legible para todos, y tiene claves
	_ = private.Protect(configPath)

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
	return private.WriteFile(path, data)
}

func getConfigPath() string {
	return approot.Path("config.json")
}

func anchorToolPaths(cfg *Config) *Config {
	cfg.PlayitPath = approot.Resolve(cfg.PlayitPath)
	cfg.NgrokPath = approot.Resolve(cfg.NgrokPath)
	return cfg
}
