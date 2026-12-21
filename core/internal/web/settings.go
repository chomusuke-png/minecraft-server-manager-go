package web

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/playit"
)

// settingsView es config.json como lo ve el panel. el token de ngrok nunca se
// devuelve, solo si esta puesto
type settingsView struct {
	JavaPath            string `json:"javaPath"`
	RAMGB               int    `json:"ramGB"`
	BackupRetentionDays int    `json:"backupRetentionDays"`
	BackupKeepMin       int    `json:"backupKeepMin"`
	Language            string `json:"language"`
	// SystemLanguage es el idioma que usa la consola cuando Language esta vacio
	SystemLanguage     string `json:"systemLanguage"`
	DisableUpdateCheck bool   `json:"disableUpdateCheck"`
	NgrokTokenSet      bool   `json:"ngrokTokenSet"`

	Playit playit.Status `json:"playit"`
	Ngrok  struct {
		Installed bool `json:"installed"`
	} `json:"ngrok"`
}

func (s *Server) settingsView() settingsView {
	cfg := s.store.Get()
	view := settingsView{
		JavaPath:            cfg.JavaPath,
		RAMGB:               cfg.RAMGB,
		BackupRetentionDays: cfg.BackupRetentionDays,
		BackupKeepMin:       cfg.BackupKeepMin,
		Language:            cfg.Language,
		SystemLanguage:      i18n.SystemLanguage(),
		DisableUpdateCheck:  cfg.DisableUpdateCheck,
		NgrokTokenSet:       cfg.NgrokAuthToken != "",
		Playit:              s.ops.playitStatus(cfg),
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
		JavaPath            *string `json:"javaPath"`
		RAMGB               *int    `json:"ramGB"`
		BackupRetentionDays *int    `json:"backupRetentionDays"`
		BackupKeepMin       *int    `json:"backupKeepMin"`
		Language            *string `json:"language"`
		DisableUpdateCheck  *bool   `json:"disableUpdateCheck"`
		// vacio lo borra
		NgrokAuthToken *string `json:"ngrokAuthToken"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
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
		if body.BackupRetentionDays != nil {
			if *body.BackupRetentionDays <= 0 {
				return i18n.NewError("settings.retention_invalid", nil)
			}
			cfg.BackupRetentionDays = *body.BackupRetentionDays
		}
		if body.BackupKeepMin != nil {
			if *body.BackupKeepMin < 0 {
				return i18n.NewError("settings.keep_min_invalid", nil)
			}
			cfg.BackupKeepMin = *body.BackupKeepMin
		}
		if body.Language != nil {
			language := strings.TrimSpace(*body.Language)
			if language != "" && i18n.Normalize(language) != language {
				return i18n.NewError("settings.language_invalid", i18n.Params{"language": language})
			}
			cfg.Language = language
		}
		if body.DisableUpdateCheck != nil {
			cfg.DisableUpdateCheck = *body.DisableUpdateCheck
		}
		if body.NgrokAuthToken != nil {
			cfg.NgrokAuthToken = strings.TrimSpace(*body.NgrokAuthToken)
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
	// el idioma de los mensajes de la consola cambia al toque, sin reiniciar
	i18n.SetLanguage(updated.Language)
	writeJSON(w, http.StatusOK, s.settingsView())
}

func (s *Server) handlePlayitStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.ops.playitStatus(s.store.Get()))
}

// handleDownloadTool descarga playit o ngrok donde dice config.json, igual
// que ofrece el CLI cuando faltan
func (s *Server) handleDownloadTool(w http.ResponseWriter, r *http.Request) {
	tool := r.PathValue("tool")
	cfg := s.store.Get()

	var work func() error
	switch tool {
	case "playit":
		work = func() error { return s.ops.downloadPlayit(cfg.PlayitPath) }
	case "ngrok":
		work = func() error { return s.ops.downloadNgrok(cfg.NgrokPath) }
	default:
		writeError(w, r, i18n.NewError("tool.unknown", i18n.Params{"tool": tool}))
		return
	}

	job, err := s.jobs.start("tool:"+tool, "download", languageOf(r), func(report func(JobProgress)) error {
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
