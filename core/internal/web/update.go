package web

import (
	"net/http"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/relaunch"
	"minecraft-manager/internal/selfupdate"
	"minecraft-manager/internal/supervisor"
)

type updateCache struct {
	mu      sync.Mutex
	checked time.Time
	latest  *selfupdate.Release
}

// GitHub limita las consultas sin cuenta a 60 por hora
const updateCheckEvery = time.Hour

const (
	updateJob      = toolJobPrefix + "update"
	updatePatience = 30 * time.Minute
)

const (
	stepDownload   = "download"
	stepWaiting    = "waiting"
	stepWarning    = "warning"
	stepRestarting = "restarting"
)

type updateResult struct {
	Version string `json:"version"`
	Failed  bool   `json:"failed"`
}

type updateView struct {
	Current string `json:"current"`
	Newer   bool   `json:"newer"`
	Latest  string `json:"latest,omitempty"`
	URL     string `json:"url,omitempty"`
	// falso si hay que bajarla a mano, como cuando falta permiso para escribir
	CanInstall bool          `json:"canInstall"`
	Job        *Job          `json:"job,omitempty"`
	Boot       string        `json:"boot"`
	Result     *updateResult `json:"result,omitempty"`
}

func (s *Server) newerRelease() *selfupdate.Release {
	if s.store.Get().DisableUpdateCheck || s.version == "" || s.version == "dev" {
		return nil
	}
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	if time.Since(s.updates.checked) > updateCheckEvery {
		if latest, err := s.ops.latestRelease(); err == nil {
			s.updates.latest = latest
		}
		s.updates.checked = time.Now()
	}
	if s.updates.latest == nil || !selfupdate.IsNewer(s.updates.latest.Tag, s.version) {
		return nil
	}
	return s.updates.latest
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	view := updateView{Current: s.version, Boot: s.boot, Result: s.resumed}
	if latest := s.newerRelease(); latest != nil {
		view.Newer, view.Latest, view.URL, view.CanInstall = true, latest.Tag, latest.URL, s.ops.canUpdate(latest)
	}
	if job, running := s.jobs.current(updateJob); running {
		view.Job = &job
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	latest := s.newerRelease()
	// tiene que ser la que se mostro, y no una que salio despues
	if latest == nil || latest.Tag != body.Version || !s.ops.canUpdate(latest) {
		writeError(w, r, i18n.NewError(codeUpdateUnavailable, nil))
		return
	}
	job, err := s.jobs.start(updateJob, "update", languageOf(r), func(report func(JobProgress)) error {
		err := s.update(latest, report)
		if err != nil {
			s.jobs.thaw()
		}
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) update(latest *selfupdate.Release, report func(JobProgress)) error {
	failed := func(err error) error { return i18n.Wrap(err, codeUpdateFailed, i18n.Params{"error": err}) }

	report(JobProgress{Step: stepDownload})
	stop := watchDownloads(func(progress JobProgress) {
		progress.Step = stepDownload
		report(progress)
	}, "")
	path, err := s.ops.downloadUpdate(latest)
	stop()
	if err != nil {
		return failed(err)
	}

	for deadline := time.Now().Add(updatePatience); !s.jobs.freeze(updateJob); time.Sleep(time.Second) {
		if time.Now().After(deadline) {
			return i18n.NewError(codeUpdateBusy, nil)
		}
		report(JobProgress{Step: stepWaiting})
	}
	s.warnPlayers(report)

	report(JobProgress{Step: stepRestarting})
	state := relaunch.State{From: s.version, To: latest.Tag}
	for _, status := range s.servers.Statuses() {
		switch status.State {
		case supervisor.StateStarting, supervisor.StateRunning, supervisor.StateRestarting:
			state.Servers = append(state.Servers, status.Name)
		}
	}
	// antes de detener nada: si no se puede cambiar, todo sigue andando
	if state.Old, err = s.ops.installUpdate(path); err != nil {
		return failed(err)
	}
	if err := relaunch.Save(state); err != nil {
		logx.Warn("No se pudo anotar qué servidores volver a encender: %v", err)
	}
	s.restart <- struct{}{}
	return nil
}

const lastWarning = 10 * time.Second

func (s *Server) warnPlayers(report func(JobProgress)) {
	say := func(unit string, count int) (heard bool) {
		language := i18n.Language()
		remaining := i18n.T(language, "task.time_"+unit, i18n.Params{"count": count})
		for _, status := range s.servers.Statuses() {
			if status.State == supervisor.StateRunning && len(status.Players) > 0 {
				heard = true
				_ = s.servers.Send(status.Name, "say "+i18n.T(language, "task.restart_in", i18n.Params{"time": remaining}))
			}
		}
		return heard
	}
	if !say("minute", 1) {
		return
	}
	report(JobProgress{Step: stepWarning})
	time.Sleep(max(0, s.updateWarn-lastWarning))
	if say("seconds", int(lastWarning/time.Second)) {
		time.Sleep(min(lastWarning, s.updateWarn))
	}
}

func (s *Server) resume(state relaunch.State) {
	s.resumed = &updateResult{Version: state.To, Failed: state.Failed}
	if state.Failed {
		logx.Error("La versión %s no pudo abrir. Sigue la %s.", state.To, s.version)
	} else {
		logx.Success("Panel actualizado a la versión %s.", s.version)
	}
	for _, name := range state.Servers {
		// ya estaba encendido: quien lo inicio acepto el Java que tuviera
		if err := s.servers.Start(name, supervisor.StartOptions{IgnoreJavaMismatch: true}); err != nil {
			logx.Warn("No se pudo volver a encender %s: %v", name, err)
		}
	}
}
