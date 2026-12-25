package web

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/playit"
)

// los tokens y claves nunca se devuelven, solo si estan puestos
type settingsView struct {
	JavaPath           string `json:"javaPath"`
	RAMGB              int    `json:"ramGB"`
	Language           string `json:"language"`
	SystemLanguage     string `json:"systemLanguage"`
	DisableUpdateCheck bool   `json:"disableUpdateCheck"`
	NgrokTokenSet      bool   `json:"ngrokTokenSet"`
	BackupsPath        string `json:"backupsPath"`
	DefaultBackupsPath string `json:"defaultBackupsPath"`
	CurseForgeKeySet   bool   `json:"curseForgeKeySet"`
	CloudflareTokenSet bool   `json:"cloudflareTokenSet"`
	PlayitLinked       bool   `json:"playitLinked"`

	Integrations []integrationSetting `json:"integrations"`

	Playit playit.Status `json:"playit"`
	Ngrok  struct {
		Installed bool `json:"installed"`
	} `json:"ngrok"`
}

func (s *Server) settingsView() settingsView {
	cfg := s.store.Get()
	view := settingsView{
		JavaPath:           cfg.JavaPath,
		RAMGB:              cfg.RAMGB,
		Language:           cfg.Language,
		SystemLanguage:     i18n.SystemLanguage(),
		DisableUpdateCheck: cfg.DisableUpdateCheck,
		NgrokTokenSet:      cfg.NgrokAuthToken != "",
		BackupsPath:        cfg.BackupsPath,
		DefaultBackupsPath: approot.Path(defaultBackupsFolder),
		CurseForgeKeySet:   cfg.CurseForgeAPIKey != "",
		CloudflareTokenSet: cfg.CloudflareToken != "",
		PlayitLinked:       s.playit.Linked(),
		Integrations:       s.integrationSettings(),
		Playit:             s.ops.playitStatus(cfg),
	}
	view.Ngrok.Installed = fileExists(cfg.NgrokPath)
	return view
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.settingsView())
}

func (s *Server) handleUpdateSettingsGlobal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JavaPath           *string `json:"javaPath"`
		RAMGB              *int    `json:"ramGB"`
		Language           *string `json:"language"`
		DisableUpdateCheck *bool   `json:"disableUpdateCheck"`
		NgrokAuthToken     *string `json:"ngrokAuthToken"`
		BackupsPath        *string `json:"backupsPath"`
		CurseForgeKey      *string `json:"curseForgeKey"`
		CloudflareToken    *string `json:"cloudflareToken"`

		DisabledIntegrations *[]string `json:"disabledIntegrations"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}

	if body.BackupsPath != nil {
		*body.BackupsPath = strings.TrimSpace(*body.BackupsPath)
		if err := checkBackupsPath(*body.BackupsPath); err != nil {
			writeError(w, r, err)
			return
		}
	}

	if body.DisabledIntegrations != nil {
		if err := s.checkIntegrations(*body.DisabledIntegrations); err != nil {
			writeError(w, r, err)
			return
		}
	}
	if body.CloudflareToken != nil {
		*body.CloudflareToken = strings.TrimSpace(*body.CloudflareToken)
		if token := *body.CloudflareToken; token != "" {
			if _, err := s.cloudflare.WithToken(token).Zones(r.Context()); err != nil {
				writeError(w, r, err)
				return
			}
		}
	}

	updated, err := s.store.Update(func(cfg *config.Config) error {
		if body.JavaPath != nil {
			javaPath := strings.TrimSpace(*body.JavaPath)
			if javaPath == "" {
				return i18n.NewError("settings.java_empty", nil)
			}
			cfg.JavaPath = javaPath
		}
		if body.RAMGB != nil {
			if *body.RAMGB <= 0 {
				return i18n.NewError("settings.global_ram_invalid", nil)
			}
			cfg.RAMGB = *body.RAMGB
		}
		if body.Language != nil {
			language := strings.TrimSpace(*body.Language)
			if language != "" && i18n.Normalize(language) != language {
				return i18n.NewError("settings.language_invalid", i18n.Params{"language": language})
			}
			cfg.Language = language
		}
		if body.DisabledIntegrations != nil {
			cfg.DisabledIntegrations = *body.DisabledIntegrations
		}
		if body.DisableUpdateCheck != nil {
			cfg.DisableUpdateCheck = *body.DisableUpdateCheck
		}
		if body.BackupsPath != nil {
			cfg.BackupsPath = *body.BackupsPath
		}
		if body.NgrokAuthToken != nil {
			cfg.NgrokAuthToken = strings.TrimSpace(*body.NgrokAuthToken)
		}
		if body.CurseForgeKey != nil {
			cfg.CurseForgeAPIKey = strings.TrimSpace(*body.CurseForgeKey)
		}
		if body.CloudflareToken != nil {
			cfg.CloudflareToken = *body.CloudflareToken
		}
		return nil
	})
	if err != nil {
		var translatable *i18n.Error
		if !errors.As(err, &translatable) {
			err = i18n.Wrap(err, "settings.save_failed", i18n.Params{"error": err})
		}
		writeError(w, r, err)
		return
	}
	i18n.SetLanguage(updated.Language)
	writeJSON(w, http.StatusOK, s.settingsView())
}

func (s *Server) handlePlayitStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.ops.playitStatus(s.store.Get()))
}

// toolJobPrefix distingue las tareas de herramientas de las de instancias, que
// no pueden llevar ":" en el nombre
const toolJobPrefix = "tool:"

func (s *Server) handleDownloadTool(w http.ResponseWriter, r *http.Request) {
	tool := r.PathValue("tool")
	cfg := s.store.Get()

	var work func() error
	switch tool {
	case "playit":
		work = func() error { return s.ops.downloadPlayit(cfg.PlayitPath) }
	case "ngrok":
		work = func() error { return s.ops.downloadNgrok(cfg.NgrokPath) }
	case "textures":
		work = func() error { return s.ops.downloadTextures(s.texturesDir) }
	default:
		writeError(w, r, i18n.NewError("tool.unknown", i18n.Params{"tool": tool}))
		return
	}

	job, err := s.jobs.start(toolJobPrefix+tool, "download", languageOf(r), func(report func(JobProgress)) error {
		// ngrok se baja a un temporal y despues se extrae: se sigue cualquier
		// descarga mientras dure esta tarea
		defer watchDownloads(report, "")()
		if err := work(); err != nil {
			return i18n.Wrap(err, "tool.download_failed", i18n.Params{"tool": tool, "error": err})
		}
		return nil
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func downloadPlayit(path string) error {
	return downloader.New("", "").DownloadPlayit(path)
}
