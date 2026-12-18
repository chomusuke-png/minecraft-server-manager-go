package web

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/selfupdate"
)

// watchDownloads pasa a report el avance de las descargas que caen dentro de
// alguna de las carpetas. "" acepta cualquier descarga. devuelve como dejar de
// escuchar
func watchDownloads(report func(JobProgress), dirs ...string) func() {
	roots := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir == "" {
			roots = append(roots, "")
			continue
		}
		if absolute, err := filepath.Abs(dir); err == nil {
			roots = append(roots, absolute+string(filepath.Separator))
		}
	}

	return httpx.OnProgress(func(progress httpx.Progress) {
		path, err := filepath.Abs(progress.Path)
		if err != nil {
			return
		}
		for _, root := range roots {
			if root == "" || strings.HasPrefix(path, root) {
				report(JobProgress{File: filepath.Base(path), Read: progress.Read, Total: progress.Total})
				return
			}
		}
	})
}

func (s *Server) backupManager(summary instance.Summary) *backup.BackupManager {
	cfg := s.store.Get()
	keepMin := cfg.BackupKeepMin
	if summary.Meta != nil && summary.Meta.BackupKeepMin > 0 {
		keepMin = summary.Meta.BackupKeepMin
	}
	return backup.New(summary.Dir, summary.Name, cfg.BackupRetentionDays, keepMin)
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	backups, err := backup.List(summary.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, backups)
}

// handleCreateBackup respalda el mundo ahora. con el servidor corriendo el
// mundo puede estar a medio guardar, asi que solo se permite detenido
func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.jobs.start(summary.Name, "backup", languageOf(r), func(func(JobProgress)) error {
		name, err := s.backupManager(summary).Create()
		if err != nil {
			return i18n.Wrap(err, "backup.failed", i18n.Params{"error": err})
		}
		if name == "" {
			return i18n.NewError("backup.no_world", nil)
		}
		return nil
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	file := r.PathValue("file")
	if _, err := backup.Path(summary.Name, file); err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.jobs.start(summary.Name, "restore", languageOf(r), func(func(JobProgress)) error {
		_, err := s.backupManager(summary).Restore(file)
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := backup.Delete(summary.Name, r.PathValue("file")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	file := r.PathValue("file")
	path, err := backup.Path(summary.Name, file)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+summary.Name+"-"+file+`"`)
	w.Header().Set("Content-Type", "application/zip")
	http.ServeFile(w, r, path)
}

type addonsView struct {
	Kinds   []mods.Kind  `json:"kinds"`
	Plugins []mods.Addon `json:"plugins"`
	Mods    []mods.Addon `json:"mods"`
}

func (s *Server) handleListAddons(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	loader := ""
	if summary.Meta != nil {
		loader = summary.Meta.LoaderType
	}
	view := addonsView{Kinds: mods.KindsFor(loader), Plugins: []mods.Addon{}, Mods: []mods.Addon{}}
	if view.Kinds == nil {
		view.Kinds = []mods.Kind{}
	}
	for _, kind := range view.Kinds {
		list, err := mods.List(summary.Dir, kind)
		if err != nil {
			writeError(w, r, err)
			return
		}
		if kind == mods.KindPlugins {
			view.Plugins = list
		} else {
			view.Mods = list
		}
	}
	writeJSON(w, http.StatusOK, view)
}

func addonKind(r *http.Request) (mods.Kind, error) {
	kind, ok := mods.ValidKind(r.PathValue("kind"))
	if !ok {
		return "", i18n.NewError("addon.kind_invalid", i18n.Params{"kind": r.PathValue("kind")})
	}
	return kind, nil
}

// handleUploadAddon recibe un .jar. se puede subir con el servidor andando:
// se carga en el proximo reinicio
func (s *Server) handleUploadAddon(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	kind, err := addonKind(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if s.jobs.busy(summary.Name) {
		writeError(w, r, i18n.NewError(codeInstanceBusy, i18n.Params{"name": summary.Name}))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, mods.MaxUploadBytes+1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()}))
		return
	}
	saved := 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, r, uploadError(err))
			return
		}
		if part.FormName() != "file" {
			continue
		}
		if err := mods.Save(summary.Dir, kind, part.FileName(), part); err != nil {
			writeError(w, r, uploadError(err))
			return
		}
		saved++
	}
	if saved == 0 {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "file"}))
		return
	}
	s.handleListAddons(w, r)
}

func uploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return i18n.NewError("addon.too_large", i18n.Params{"maxMB": mods.MaxUploadBytes >> 20})
	}
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return err
	}
	return i18n.Wrap(err, "addon.upload_failed", i18n.Params{"error": err})
}

// cambiar o borrar un .jar con el servidor corriendo no hace efecto hasta
// reiniciar, y en Windows falla porque el archivo esta en uso
func (s *Server) handleToggleAddon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	kind, err := addonKind(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := mods.SetEnabled(summary.Dir, kind, r.PathValue("file"), body.Enabled); err != nil {
		writeError(w, r, err)
		return
	}
	s.handleListAddons(w, r)
}

func (s *Server) handleDeleteAddon(w http.ResponseWriter, r *http.Request) {
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	kind, err := addonKind(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := mods.Remove(summary.Dir, kind, r.PathValue("file")); err != nil {
		writeError(w, r, err)
		return
	}
	s.handleListAddons(w, r)
}

func (s *Server) handleGetProperties(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	entries, err := properties.Read(summary.Dir)
	if err != nil {
		writeError(w, r, i18n.Wrap(err, "properties.missing", nil))
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// handleUpdateProperties cambia claves de server.properties. con el servidor
// corriendo se aplica en el proximo arranque
func (s *Server) handleUpdateProperties(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes map[string]string `json:"changes"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if s.jobs.busy(summary.Name) {
		writeError(w, r, i18n.NewError(codeInstanceBusy, i18n.Params{"name": summary.Name}))
		return
	}
	if err := properties.Set(summary.Dir, body.Changes); err != nil {
		writeError(w, r, err)
		return
	}
	s.handleGetProperties(w, r)
}

// updateCache guarda la consulta a GitHub una hora, para no preguntar en cada
// carga del panel
type updateCache struct {
	mu      sync.Mutex
	checked time.Time
	latest  *selfupdate.Release
}

const updateCheckEvery = time.Hour

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	result := map[string]any{"current": s.version, "newer": false}
	if s.store.Get().DisableUpdateCheck || s.version == "" || s.version == "dev" {
		writeJSON(w, http.StatusOK, result)
		return
	}

	s.updates.mu.Lock()
	if time.Since(s.updates.checked) > updateCheckEvery {
		if latest, err := s.ops.latestRelease(); err == nil {
			s.updates.latest = latest
		}
		s.updates.checked = time.Now()
	}
	latest := s.updates.latest
	s.updates.mu.Unlock()

	if latest != nil && selfupdate.IsNewer(latest.Tag, s.version) {
		result["newer"] = true
		result["latest"] = latest.Tag
		result["url"] = latest.URL
	}
	writeJSON(w, http.StatusOK, result)
}
