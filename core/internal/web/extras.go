package web

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// addonView suma a un plugin o mod su version y de donde se instalo
type addonView struct {
	mods.Addon
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
	// mods.Origin o mods.ModOrigin
	Origin any `json:"origin,omitempty"`
}

func pluginViews(dir string, list []mods.Addon) []addonView {
	byJar := map[string]mods.Plugin{}
	for _, plugin := range mods.InstalledPlugins(dir) {
		byJar[plugin.Jar] = plugin
	}
	origins := mods.Origins(dir)
	views := make([]addonView, len(list))
	for i, addon := range list {
		plugin := byJar[addon.Name]
		views[i] = addonView{Addon: addon, Title: plugin.Name, Version: plugin.Version}
		if origin, known := origins[strings.ToLower(plugin.Name)]; known {
			views[i].Origin = origin
		}
	}
	return views
}

type addonsView struct {
	Kinds   []mods.Kind `json:"kinds"`
	Plugins []addonView `json:"plugins"`
	Mods    []addonView `json:"mods"`
	// si se pueden buscar plugins para esta instancia
	PluginSearch bool `json:"pluginSearch"`
	// que integracion usa cada .jar
	Integrations map[string]string `json:"integrations"`
	// y mods
	ModSearch bool `json:"modSearch"`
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
	view := addonsView{Kinds: mods.KindsFor(loader), Plugins: []addonView{}, Mods: []addonView{}}
	view.PluginSearch = canSearchPlugins(summary.Meta)
	view.Integrations = s.integrationJars(summary.Dir)
	_, view.ModSearch = modTarget(summary.Meta)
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
			view.Plugins = pluginViews(summary.Dir, list)
		} else {
			view.Mods = modViews(summary.Dir, list)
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
		if kind == mods.KindMods {
			// este ya no es el que se bajo del buscador
			_ = mods.ForgetModOrigin(summary.Dir, part.FileName())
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
	s.sizes.forget(summary.Name)
	s.handleListAddons(w, r)
}

// handleBulkAddons hace lo mismo con varios .jar a la vez. si alguno falla
// sigue con el resto, y al final dice cuales fueron
func (s *Server) handleBulkAddons(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string   `json:"action"`
		Files  []string `json:"files"`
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

	var apply func(file string) error
	switch body.Action {
	case "enable", "disable":
		apply = func(file string) error { return mods.SetEnabled(summary.Dir, kind, file, body.Action == "enable") }
	case "delete":
		apply = func(file string) error { return mods.Remove(summary.Dir, kind, file) }
		defer s.sizes.forget(summary.Name)
	default:
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "action"}))
		return
	}

	var failed []string
	var firstErr error
	for _, file := range body.Files {
		if err := apply(file); err != nil {
			failed = append(failed, file)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if firstErr != nil {
		writeError(w, r, i18n.Wrap(firstErr, codeAddonBulkFailed, i18n.Params{"files": strings.Join(failed, ", "), "error": firstErr}))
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
