package web

import (
	"context"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/launch"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/schedule"
	"minecraft-manager/internal/service"
	"minecraft-manager/internal/supervisor"
)

const (
	codeBackupNotReady      = "backup.not_ready"
	codeBackupSaveTimeout   = "backup.save_timeout"
	codeBackupServerChanged = "backup.server_changed"
	codeBackupNoServer      = "backup.restored_without_server"
	codeBackupNoteInvalid   = "backup.note_invalid"
	codeBackupTool          = "backup.tool_failed"
	codeBackupPluginChanged = "backup.plugin_changed"
	codeBackupBeforeInstall = "backup.before_install_failed"
	codeBackupSkipped       = "backup.skipped"
	codeBackupPathInvalid   = "settings.backups_path_invalid"
)

const maxBackupNote = 80

type backups interface {
	Exists() bool
	Bytes() int64
	List() ([]backup.Copy, error)
	Manifest(id string) (backup.Manifest, error)
	Create(dir string, options backup.CreateOptions, progress backup.Progress) ([]string, error)
	Restore(id, dir string, options backup.RestoreOptions, progress backup.Progress) (backup.Manifest, error)
	Delete(id string) error
	Pin(id string, pinned bool) error
	Clean(keep int) error
	Changed(dir string) (bool, error)
	LastCheck() backup.Check
	Verify(full bool) error
	Archive(ctx context.Context, id string, ready func(backup.Copy) io.Writer) error
}

const defaultBackupsFolder = "backups"

func backupsRoot(cfg *config.Config) string {
	if cfg.BackupsPath == "" {
		return approot.Path(defaultBackupsFolder)
	}
	return approot.Resolve(cfg.BackupsPath)
}

func (s *Server) backups(name string) backups {
	cfg := s.store.Get()
	return s.ops.backups(backup.Store{Binary: approot.Path(backup.BinaryName()), Root: backupsRoot(cfg), Name: name, JarName: cfg.JarName})
}

func (s *Server) needBackupTool(report func(JobProgress)) error {
	if report != nil && !fileExists(approot.Path(backup.BinaryName())) {
		defer watchDownloads(report, approot.Dir())()
	}
	if err := s.ops.installBackupTool(approot.Path(backup.BinaryName())); err != nil {
		return i18n.Wrap(err, codeBackupTool, i18n.Params{"error": err})
	}
	return nil
}

func (s *Server) savedBackups(name string, report func(JobProgress)) (backups, error) {
	store := s.backups(name)
	if !store.Exists() {
		return nil, i18n.NewError(backup.CodeNotFound, nil)
	}
	return store, s.needBackupTool(report)
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	copies, bytes, check := []backup.Copy{}, int64(0), backup.Check{}
	if store := s.backups(summary.Name); store.Exists() {
		if err := s.needBackupTool(nil); err != nil {
			writeError(w, r, err)
			return
		}
		if copies, err = store.List(); err != nil {
			writeError(w, r, err)
			return
		}
		bytes, check = store.Bytes(), store.LastCheck()
	}
	plan, err := schedule.Load(summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	view := map[string]any{"backups": copies, "bytes": bytes, "keep": plan.Keep(), "damaged": check.Damaged}
	if !check.Time.IsZero() {
		view["checked"] = check.Time
	}
	if next := s.tasks.nextBackup(summary.Name, plan); !next.IsZero() {
		view["next"] = next
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleGetBackup(w http.ResponseWriter, r *http.Request) {
	store, err := s.savedBackups(r.PathValue("name"), nil)
	if err != nil {
		writeError(w, r, err)
		return
	}
	manifest, err := store.Manifest(r.PathValue("backup"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, manifest)
}

func backupProgress(report func(JobProgress)) backup.Progress {
	return func(done, total int64) { report(JobProgress{Read: done, Total: total}) }
}

// se puede con el servidor andando: se le pide que guarde el mundo y no lo toque
// mientras tanto
func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	if err := readOptionalJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	options := backup.CreateOptions{Kind: backup.KindManual, Note: strings.TrimSpace(body.Note)}
	if len([]rune(options.Note)) > maxBackupNote || strings.ContainsFunc(options.Note, unicode.IsControl) {
		writeError(w, r, i18n.NewError(codeBackupNoteInvalid, i18n.Params{"max": maxBackupNote}))
		return
	}

	job, err := s.startBackup(r.PathValue("name"), "backup", languageOf(r), options)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) startBackup(name, kind, language string, options backup.CreateOptions) (Job, error) {
	// se mira antes de que termine la tarea: despues ya puede haber otra
	due := false
	job, err := s.beginBackup(name, kind, language, options, func() { due = s.backups(name).LastCheck().Due() })
	if err == nil {
		go func() {
			if s.jobs.wait(job).State == jobSucceeded && due {
				_, _ = s.startCheck(name, "backup-check-auto", language, false)
			}
		}()
	}
	return job, err
}

func (s *Server) startCheck(name, kind, language string, full bool) (Job, error) {
	return s.jobs.start(name, kind, language, func(report func(JobProgress)) error {
		store, err := s.savedBackups(name, report)
		if err != nil {
			return err
		}
		return store.Verify(full)
	})
}

func (s *Server) handleCheckBackups(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := instance.Get(name); err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.startCheck(name, "backup-check", languageOf(r), true)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) beginBackup(name, kind, language string, options backup.CreateOptions, finished func()) (Job, error) {
	status := s.servers.Status(name)
	if !isActive(status.State) {
		summary, err := s.idle(name)
		if err != nil {
			return Job{}, err
		}
		return s.lockedJob(summary, kind, language, func(report func(JobProgress)) error {
			defer finished()
			return s.createBackup(summary, options, report)
		})
	}
	if status.State != supervisor.StateRunning {
		return Job{}, i18n.NewError(codeBackupNotReady, nil)
	}
	summary, err := instance.Get(name)
	if err != nil {
		return Job{}, err
	}
	options.Live = true
	options.Check = func() error {
		// si se apago o se cayo en el medio, escribio el mundo mientras se copiaba
		now := s.servers.Status(name)
		if now.State != supervisor.StateRunning || !now.StartedAt.Equal(status.StartedAt) {
			return i18n.NewError(codeBackupServerChanged, nil)
		}
		return nil
	}
	return s.jobs.start(name, kind, language, func(report func(JobProgress)) error {
		defer finished()
		skipped, err := s.saveLiveBackup(summary, options, report)
		if err != nil {
			return err
		}
		return s.finishBackup(summary, options.Kind, skipped)
	})
}

func (s *Server) finishBackup(summary instance.Summary, kind backup.Kind, skipped []string) error {
	store := s.backups(summary.Name)
	repeated := len(skipped) > 0 && skippedBefore(store, kind, skipped)
	s.cleanBackups(summary)
	if store.LastCheck().Damaged {
		return warned{i18n.NewError(backup.CodeDamaged, nil)}
	}
	if len(skipped) > 0 {
		return warned{i18n.NewError(codeBackupSkipped, i18n.Params{"files": backup.NameSome(skipped), "repeated": repeated})}
	}
	return nil
}

// si a la anterior ya le faltaba lo mismo, no hace falta avisar cada vez
func skippedBefore(store backups, kind backup.Kind, skipped []string) bool {
	copies, err := store.List()
	if err != nil || len(copies) == 0 {
		return false
	}
	for _, each := range copies[1:] {
		if each.Kind == kind {
			return slices.Equal(each.Skipped, skipped)
		}
	}
	return false
}

func (s *Server) saveLiveBackup(summary instance.Summary, options backup.CreateOptions, report func(JobProgress)) ([]string, error) {
	resume, err := s.pauseSaving(summary.Name)
	defer resume()
	if err != nil {
		return nil, err
	}
	return s.saveBackup(summary, options, report)
}

func (s *Server) createBackup(summary instance.Summary, options backup.CreateOptions, report func(JobProgress)) error {
	skipped, err := s.saveBackup(summary, options, report)
	if err != nil {
		return err
	}
	return s.finishBackup(summary, options.Kind, skipped)
}

func (s *Server) saveBackup(summary instance.Summary, options backup.CreateOptions, report func(JobProgress)) ([]string, error) {
	if err := s.needBackupTool(report); err != nil {
		return nil, err
	}
	if err := s.makeDefaultBackupsFolder(); err != nil {
		return nil, err
	}
	return s.backups(summary.Name).Create(summary.Dir, options, backupProgress(report))
}

// la copia nueva ya esta hecha: si no se puede, solo se avisa y se intenta de
// nuevo en la proxima
func (s *Server) cleanBackups(summary instance.Summary) {
	if s.backups(summary.Name).LastCheck().Damaged {
		// alguna de las viejas puede ser la unica que todavia sirve
		return
	}
	plan, err := schedule.Load(summary.Dir)
	if err == nil {
		err = s.backups(summary.Name).Clean(plan.Keep())
	}
	if err != nil {
		logx.Warn("No se pudieron borrar las copias viejas de %s: %v", summary.Name, err)
	}
}

func (s *Server) handleKeepBackups(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keep int `json:"keep"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := instance.Get(r.PathValue("name"))
	if err == nil {
		_, err = schedule.Update(summary.Dir, func(plan *schedule.Plan) error { return plan.SetKeep(body.Keep) })
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"keep": body.Keep})
}

func (s *Server) handlePinBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pinned bool `json:"pinned"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	name, id := r.PathValue("name"), r.PathValue("backup")
	if _, err := instance.Get(name); err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.jobs.start(name, "backup-pin", languageOf(r), func(report func(JobProgress)) error {
		store, err := s.savedBackups(name, report)
		if err != nil {
			return err
		}
		return store.Pin(id, body.Pinned)
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) makeDefaultBackupsFolder() error {
	// una elegida a mano no se crea: si no esta, puede ser un disco desconectado
	if s.store.Get().BackupsPath != "" {
		return nil
	}
	return os.MkdirAll(backupsRoot(s.store.Get()), 0755)
}

// las versiones viejas dicen world, y 26.4 le pone System chat adelante. la linea
// de un jugador trae su nombre antes
var savedLine = regexp.MustCompile(`\]: (?:System chat: )?Saved the (game|world)`)

// un mundo grande en un disco lento tarda en escribirse
const defaultSaveTimeout = 3 * time.Minute

func (s *Server) pauseSaving(name string) (resume func(), err error) {
	resume = func() {}
	if err := s.servers.Send(name, "save-off"); err != nil {
		return resume, err
	}
	resume = func() { _ = s.servers.Send(name, "save-on") }

	switch s.saveWorld(name, "save-all flush", s.saveTimeout) {
	case saveServerChanged:
		return resume, i18n.NewError(codeBackupServerChanged, nil)
	case saveNoAnswer:
		return resume, i18n.NewError(codeBackupSaveTimeout, nil)
	}
	return resume, nil
}

type saveResult int

const (
	saved saveResult = iota
	saveNoAnswer
	saveServerChanged
)

// de a uno por servidor: la respuesta no dice a cual pedido contesta
func (s *Server) saveWorld(name, command string, timeout time.Duration) saveResult {
	turn, _ := s.saving.LoadOrStore(name, &sync.Mutex{})
	turn.(*sync.Mutex).Lock()
	defer turn.(*sync.Mutex).Unlock()

	var last uint64
	if lines := s.servers.Logs(name, 0); len(lines) > 0 {
		last = lines[len(lines)-1].Seq
	}
	if err := s.servers.Send(name, command); err != nil {
		return saveServerChanged
	}
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		for _, line := range s.servers.Logs(name, last) {
			last = line.Seq
			if savedLine.MatchString(supervisor.PlainText(line.Text)) {
				return saved
			}
		}
		if s.servers.Status(name).State != supervisor.StateRunning {
			return saveServerChanged
		}
	}
	return saveNoAnswer
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SkipMissing bool `json:"skipMissing"`
	}
	if err := readOptionalJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := r.PathValue("backup")
	job, err := s.lockedJob(summary, "restore", languageOf(r), func(report func(JobProgress)) error {
		defer watchDownloads(report, summary.Dir, java.RuntimesRootDir)()
		store, err := s.savedBackups(summary.Name, report)
		if err != nil {
			return err
		}
		options := backup.RestoreOptions{SkipMissing: body.SkipMissing, Fetch: s.fetchBackupPlugin}
		manifest, err := store.Restore(id, summary.Dir, options, backupProgress(report))
		if err != nil {
			return err
		}
		s.cleanBackups(summary)
		return s.matchServer(summary, manifest)
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) fetchBackupPlugin(addon backup.Addon, destination string) error {
	var site pluginSource
	if addon.Origin != nil && addon.Origin.Downloadable(addon.SHA256) {
		site = s.pluginSource(addon.Origin.Source)
	}
	if site == nil {
		return i18n.NewError(codePluginNotAPlugin, i18n.Params{"name": addon.File})
	}
	release, err := site.release(string(addon.Origin.ID), string(addon.Origin.Version))
	if err != nil {
		return err
	}
	if err := site.fetch(release, destination); err != nil {
		return err
	}
	// tiene que ser el mismo que habia, aunque el sitio lo haya cambiado
	checksum, err := mods.Checksum(destination)
	if err == nil && !strings.EqualFold(checksum, addon.SHA256) {
		err = i18n.NewError(codeBackupPluginChanged, i18n.Params{"name": addon.File})
	}
	return err
}

// arrancar un mundo con una version mas vieja que la suya lo puede romper
func (s *Server) matchServer(before instance.Summary, manifest backup.Manifest) error {
	if manifest.LoaderType == "" {
		return nil
	}
	cfg := s.store.Get()
	meta, err := instance.LoadMeta(before.Dir)
	if err != nil {
		return err
	}
	same := before.Meta != nil && before.Meta.LoaderType == manifest.LoaderType &&
		before.Meta.MCVersion == manifest.MCVersion && before.Meta.LoaderVersion == manifest.LoaderVersion
	if same && launch.VerifyTarget(before.Dir, cfg.JarName, meta) == nil {
		return nil
	}
	if !same {
		// si la instalacion falla, sin el .jar viejo no se puede arrancar con ese
		if err := os.Remove(filepath.Join(before.Dir, cfg.JarName)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	request := service.InstallRequest{LoaderType: manifest.LoaderType, MCVersion: manifest.MCVersion, LoaderVersion: manifest.LoaderVersion}
	if _, err := s.ops.install(before.Dir, request, cfg.JavaPath); err != nil {
		return i18n.Wrap(err, codeBackupNoServer, i18n.Params{
			"loader": manifest.LoaderType, "version": strings.TrimSpace(manifest.MCVersion + " " + manifest.LoaderVersion), "error": err,
		})
	}
	return nil
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("name"), r.PathValue("backup")
	if _, err := instance.Get(name); err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.jobs.start(name, "backup-delete", languageOf(r), func(report func(JobProgress)) error {
		store, err := s.savedBackups(name, report)
		if err != nil {
			return err
		}
		return store.Delete(id)
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// trae todos los archivos, asi que ademas pide poder verlos
func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	store, err := s.savedBackups(name, nil)
	if err == nil && !who(r).can(name, permFiles) {
		err = i18n.NewError(codeForbidden, nil)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	started := false
	err = store.Archive(r.Context(), r.PathValue("backup"), func(item backup.Copy) io.Writer {
		started = true
		file := name + "-" + item.Time.Format("2006-01-02-1504") + ".zip"
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file}))
		w.Header().Set("Content-Type", "application/zip")
		return w
	})
	switch {
	case err != nil && started:
		// ya se mando una parte: se corta para que el navegador la de por fallida
		panic(http.ErrAbortHandler)
	case err != nil:
		writeError(w, r, err)
	}
}

func checkBackupsPath(path string) error {
	if path == "" {
		return nil
	}
	invalid := func(err error) error {
		return i18n.Wrap(err, codeBackupPathInvalid, i18n.Params{"path": path, "error": err})
	}
	full, err := filepath.Abs(approot.Resolve(path))
	if err != nil {
		return invalid(err)
	}
	instances, err := filepath.Abs(instance.InstancesRootDir)
	if err != nil {
		return invalid(err)
	}
	if inside, err := filepath.Rel(instances, full); err == nil && inside != ".." && !strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return i18n.NewError("settings.backups_path_inside", nil)
	}
	if err := os.MkdirAll(full, 0755); err != nil {
		return invalid(err)
	}
	return nil
}
