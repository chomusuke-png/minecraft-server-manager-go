package web

import (
	"net/http"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/ngrok"
	"minecraft-manager/internal/playit"
	"minecraft-manager/internal/selfupdate"
	"strconv"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/eula"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/launch"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/service"
	"minecraft-manager/internal/skins"
	"minecraft-manager/internal/supervisor"
)

// operations son las que salen a internet o tardan, reemplazables en los tests
type operations struct {
	install           func(dir string, req service.InstallRequest, globalJava string) (*instance.InstanceMeta, error)
	resolveJava       func(req java.Requirement, candidate string) (string, error)
	mcVersions        func(loaderType string) (downloader.MCVersionList, error)
	loaderVersions    func(loaderType, mcVersion string) (downloader.LoaderVersionList, error)
	arclightBases     func(mcVersion string) ([]string, error)
	arclightVersions  func(mcVersion, base string) (downloader.LoaderVersionList, error)
	playitStatus      func(cfg *config.Config) playit.Status
	downloadPlayit    func(path string) error
	downloadNgrok     func(path string) error
	downloadTextures  func(dir string) error
	latestRelease     func() (*selfupdate.Release, error)
	installBackupTool func(path string) error
	playerHead        func(dir, name string) ([]byte, error)
	playerName        func(id string) (string, error)
	gameNames         func(language string) map[string]string
	backups           func(store backup.Store) backups
	portBusy          func(port int) bool
}

func defaultOperations() operations {
	accounts := skins.New()
	return operations{
		install:           service.InstallServer,
		resolveJava:       java.ResolveAuto,
		mcVersions:        downloader.MCVersionsFor,
		loaderVersions:    downloader.LoaderVersionsFor,
		arclightBases:     downloader.ArclightBasesFor,
		arclightVersions:  downloader.ArclightVersionsFor,
		playitStatus:      playit.CurrentStatus,
		downloadPlayit:    downloadPlayit,
		downloadNgrok:     ngrok.Download,
		downloadTextures:  downloader.DownloadBlockTextures,
		latestRelease:     selfupdate.FetchLatest,
		installBackupTool: backup.Install,
		playerHead:        accounts.Head,
		playerName:        accounts.Name,
		gameNames:         new(downloader.GameNames).In,
		backups:           func(store backup.Store) backups { return store },
		portBusy:          portBusy,
	}
}

// instanceView es una instancia como la ve el panel: su configuracion, si esta
// lista para arrancar y como esta corriendo
type instanceView struct {
	Name          string `json:"name"`
	LoaderType    string `json:"loaderType,omitempty"`
	MCVersion     string `json:"mcVersion,omitempty"`
	LoaderVersion string `json:"loaderVersion,omitempty"`
	// RAMGB es la propia de la instancia, 0 si usa la global. EffectiveRAMGB
	// es la que se va a usar
	RAMGB          int    `json:"ramGB"`
	EffectiveRAMGB int    `json:"effectiveRamGB"`
	Tunnel         string `json:"tunnel"`
	Domain         string `json:"domain,omitempty"`
	Port           int    `json:"port,omitempty"`
	JavaPath       string `json:"javaPath,omitempty"`

	Installed       bool `json:"installed"`
	PropertiesReady bool `json:"propertiesReady"`
	EULAAccepted    bool `json:"eulaAccepted"`

	Status supervisor.Status `json:"status"`
	Job    *Job              `json:"job,omitempty"`
	// "cli" o "panel" si otro proceso la esta usando, como el menu de consola
	LockedBy string `json:"lockedBy,omitempty"`
	// lo que puede hacer en ella quien pregunta
	Permissions []permission `json:"permissions"`
	// cambia con el icono, vacio si no tiene
	Icon string `json:"icon,omitempty"`
}

// visibleStatus deja el estado sin los jugadores ni el consumo si no los puede
// ver. que se cayo lo ve cualquiera, pero lo que sale del registro no
func visibleStatus(status supervisor.Status, id identity, language string) supervisor.Status {
	if status.Crash != nil {
		crash := *status.Crash
		crash.Message = i18n.T(language, crash.Code, crash.Params)
		if !id.can(status.Name, permConsoleRead) {
			crash.Report, crash.Reason, crash.HasLog = "", "", false
		}
		status.Crash = &crash
	}
	if !id.can(status.Name, permStats) {
		status.Players = []string{}
		status.MaxPlayers = 0
		status.MemoryBytes = 0
		status.CPUPercent = 0
	}
	return status
}

// view arma la instancia como la ve ese usuario
func (s *Server) view(summary instance.Summary, id identity, language string) instanceView {
	meta := summary.Meta
	if meta == nil {
		meta = &instance.InstanceMeta{}
	}
	cfg := s.store.Get()

	view := instanceView{
		Name:            summary.Name,
		LoaderType:      meta.LoaderType,
		MCVersion:       meta.MCVersion,
		LoaderVersion:   meta.LoaderVersion,
		RAMGB:           meta.RAMGB,
		EffectiveRAMGB:  launch.RAM(cfg, meta),
		Tunnel:          summary.Tunnel(),
		Domain:          meta.Domain,
		Port:            summary.Port,
		JavaPath:        launch.JavaPath(cfg, meta),
		Installed:       launch.VerifyTarget(summary.Dir, cfg.JarName, meta) == nil,
		PropertiesReady: properties.Exists(summary.Dir),
		EULAAccepted:    eula.Accepted(summary.Dir),
		Status:          visibleStatus(s.servers.Status(summary.Name), id, language),
	}
	view.Permissions = id.permissions(summary.Name)
	view.Icon = iconVersion(summary.Dir)
	if !id.can(summary.Name, permInstall) {
		// es una ruta de esta maquina
		view.JavaPath = ""
	}
	if job, ok := s.jobs.current(summary.Name); ok {
		view.Job = &job
	}
	if owner, held := lock.HeldBy(summary.Dir); held {
		view.LockedBy = string(owner)
	}
	return view
}

func (s *Server) handleListInstances(w http.ResponseWriter, r *http.Request) {
	summaries, err := instance.List()
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := who(r)
	views := make([]instanceView, 0, len(summaries))
	for _, summary := range summaries {
		if id.can(summary.Name, permView) {
			views = append(views, s.view(summary, id, languageOf(r)))
		}
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleGetInstance(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.view(summary, who(r), languageOf(r)))
}

func (s *Server) handleCreateInstance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		RAMGB  int    `json:"ramGB"`
		Tunnel string `json:"tunnel"`
		// solo con el tunel domain
		Domain string `json:"domain"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}

	if body.RAMGB < 0 {
		writeError(w, r, i18n.NewError("settings.ram_invalid", nil))
		return
	}
	if body.Tunnel == "" {
		body.Tunnel = instance.DefaultTunnel
	}
	if !instance.ValidTunnel(body.Tunnel) {
		writeError(w, r, i18n.NewError("settings.tunnel_unknown", i18n.Params{"tunnel": body.Tunnel}))
		return
	}

	if body.Tunnel != instance.DomainTunnel {
		body.Domain = ""
	} else if body.Domain == "" {
		writeError(w, r, i18n.NewError("settings.domain_missing", nil))
		return
	} else if cleaned, err := instance.CleanDomain(body.Domain); err != nil {
		writeError(w, r, err)
		return
	} else {
		body.Domain = cleaned
	}

	// pudo haber otra con este nombre, borrada desde el menu de consola
	if _, err := instance.Get(body.Name); err != nil {
		if err := s.auth.forgetInstance(body.Name); err != nil {
			writeError(w, r, err)
			return
		}
	}
	if _, err := instance.Create(body.Name, instance.InstanceMeta{RAMGB: body.RAMGB, TunnelProvider: body.Tunnel, Domain: body.Domain}); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := instance.Get(body.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.view(summary, who(r), languageOf(r)))
}

// idle revisa que la instancia exista y que no este corriendo ni tenga una
// tarea en curso, que es lo que hace falta para tocar sus archivos
func (s *Server) idle(name string) (instance.Summary, error) {
	summary, err := instance.Get(name)
	if err != nil {
		return instance.Summary{}, err
	}
	if s.jobs.busy(name) || isActive(s.servers.Status(name).State) {
		return instance.Summary{}, i18n.NewError(codeInstanceBusy, i18n.Params{"name": name})
	}
	if _, held := lock.HeldBy(summary.Dir); held {
		// Acquire arma el mensaje que dice quien la tiene
		if _, err := lock.Acquire(summary.Dir, name, lock.OwnerPanel); err != nil {
			return instance.Summary{}, err
		}
	}
	return summary, nil
}

// lockedJob es una tarea que toca los archivos de la instancia: la toma
// mientras dura, para que el menu de consola no la arranque a la mitad
func (s *Server) lockedJob(summary instance.Summary, kind, language string, work func(report func(JobProgress)) error) (Job, error) {
	instanceLock, err := lock.Acquire(summary.Dir, summary.Name, lock.OwnerPanel)
	if err != nil {
		return Job{}, err
	}
	job, err := s.jobs.start(summary.Name, kind, language, func(report func(JobProgress)) error {
		defer instanceLock.Release()
		// instalar cambia lo que ocupa
		defer s.sizes.forget(summary.Name)
		return work(report)
	})
	if err != nil {
		instanceLock.Release()
	}
	return job, err
}

func isActive(state supervisor.State) bool {
	switch state {
	case supervisor.StateStopped, supervisor.StateCrashed, "":
		return false
	}
	return true
}

func (s *Server) handleDeleteInstance(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body struct {
		// el nombre escrito de nuevo, igual que pide el CLI
		Confirm string `json:"confirm"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if body.Confirm != name {
		writeError(w, r, i18n.NewError(codeConfirmMismatch, nil))
		return
	}
	if _, err := s.idle(name); err != nil {
		writeError(w, r, err)
		return
	}
	if err := instance.Remove(name); err != nil {
		writeError(w, r, err)
		return
	}
	s.sizes.forget(name)
	if err := s.auth.forgetInstance(name); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RAMGB  *int    `json:"ramGB"`
		Tunnel *string `json:"tunnel"`
		Domain *string `json:"domain"`
		Port   *int    `json:"port"`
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
	id := who(r)
	if ((body.RAMGB != nil || body.Port != nil) && !id.can(summary.Name, permSettings)) ||
		((body.Tunnel != nil || body.Domain != nil) && !id.can(summary.Name, permTunnel)) {
		writeError(w, r, i18n.NewError(codeForbidden, nil))
		return
	}

	settings := service.Settings{RAMGB: body.RAMGB, TunnelProvider: body.Tunnel, Domain: body.Domain, Port: body.Port}
	if _, err := service.UpdateSettings(summary.Dir, settings); err != nil {
		writeError(w, r, err)
		return
	}
	s.respondInstance(w, r, summary.Name)
}

func (s *Server) respondInstance(w http.ResponseWriter, r *http.Request, name string) {
	summary, err := instance.Get(name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.view(summary, who(r), languageOf(r)))
}

func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LoaderType    string `json:"loaderType"`
		MCVersion     string `json:"mcVersion"`
		LoaderVersion string `json:"loaderVersion"`
		ArclightBase  string `json:"arclightBase"`
		// lo que pide el asistente de una instancia nueva: el server.properties
		// y el EULA quedan listos apenas termina la instalacion
		Properties *propertiesBody `json:"properties"`
		AcceptEULA bool            `json:"acceptEula"`
		// no copiar lo que habia antes de cambiar el servidor
		SkipBackup bool `json:"skipBackup"`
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
	if body.Properties != nil {
		if !who(r).can(summary.Name, permProperties) {
			writeError(w, r, i18n.NewError(codeForbidden, nil))
			return
		}
		// se revisa antes de instalar para no bajar nada si el mundo viene mal.
		// el level-type exacto depende de la version, que se sabe al final
		if properties.Exists(summary.Dir) {
			writeError(w, r, i18n.Wrap(properties.ErrAlreadyConfigured, "properties.already_configured", nil))
			return
		}
		if _, err := body.Properties.settings(""); err != nil {
			writeError(w, r, err)
			return
		}
	}

	request := service.InstallRequest{
		LoaderType: body.LoaderType, MCVersion: body.MCVersion,
		LoaderVersion: body.LoaderVersion, ArclightBase: body.ArclightBase,
	}
	job, err := s.lockedJob(summary, "install", languageOf(r), func(report func(JobProgress)) error {
		// otra version puede convertir el mundo, y no hay vuelta atras
		if !body.SkipBackup && summary.Meta != nil && summary.Meta.LoaderType != "" {
			// sin archivo, el panel sabe que todavia es la copia
			report(JobProgress{})
			if err := s.createBackup(summary, backup.CreateOptions{Kind: backup.KindBeforeInstall}, report); err != nil {
				return i18n.Wrap(err, codeBackupBeforeInstall, i18n.Params{"error": err})
			}
		}
		// el loader se baja en la instancia y el JDK, si hace falta, en runtimes/
		defer watchDownloads(report, summary.Dir, java.RuntimesRootDir)()
		meta, err := s.ops.install(summary.Dir, request, s.store.Get().JavaPath)
		if err != nil {
			return err
		}
		if body.Properties != nil && !properties.Exists(summary.Dir) {
			mcVersion := ""
			if meta != nil {
				mcVersion = meta.MCVersion
			}
			settings, err := body.Properties.settings(mcVersion)
			if err != nil {
				return err
			}
			if err := properties.WriteInitial(summary.Dir, settings); err != nil {
				return err
			}
		}
		if body.AcceptEULA {
			return eula.Accept(summary.Dir)
		}
		return nil
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// handleRepairJava consigue un java que cumpla lo que pide la instancia (uno ya
// descargado o el de Adoptium) y lo deja guardado en su instance.json
func (s *Server) handleRepairJava(w http.ResponseWriter, r *http.Request) {
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	job, err := s.lockedJob(summary, "java", languageOf(r), func(report func(JobProgress)) error {
		defer watchDownloads(report, java.RuntimesRootDir)()
		meta, err := instance.LoadMeta(summary.Dir)
		if err != nil {
			meta = &instance.InstanceMeta{}
		}
		resolved, err := s.ops.resolveJava(launch.Requirement(meta), "")
		if err != nil {
			return err
		}
		meta.JavaPath = resolved
		if err := instance.SaveMeta(summary.Dir, *meta); err != nil {
			return i18n.Wrap(err, "instance.meta_save_failed", i18n.Params{"error": err})
		}
		return nil
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handlePropertiesDefaults(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	mcVersion := ""
	if summary.Meta != nil {
		mcVersion = summary.Meta.MCVersion
	}
	writeJSON(w, http.StatusOK, defaultProperties(mcVersion, summary.Name))
}

// handleNewPropertiesDefaults son los valores del mundo para una instancia que
// todavia no existe, la del asistente
func (s *Server) handleNewPropertiesDefaults(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, defaultProperties("", ""))
}

func defaultProperties(mcVersion, self string) propertiesBody {
	defaults := properties.DefaultSettings(mcVersion)
	return propertiesBody{
		MOTD: defaults.MOTD, Difficulty: defaults.Difficulty, Hardcore: defaults.Hardcore,
		WorldType: properties.WorldTypeKeys()[0], MaxPlayers: defaults.MaxPlayers,
		OnlineMode: defaults.OnlineMode, Port: freePort(self),
	}
}

// freePort es el primer puerto desde el de Minecraft que no usa otra instancia,
// para que dos servidores no choquen al arrancar juntos
func freePort(self string) int {
	used := map[int]bool{}
	if summaries, err := instance.List(); err == nil {
		for _, summary := range summaries {
			if summary.Name != self && summary.Port > 0 {
				used[summary.Port] = true
			}
		}
	}
	port := properties.DefaultPort
	for used[port] && port < 65535 {
		port++
	}
	return port
}

type propertiesBody struct {
	MOTD       string `json:"motd"`
	Difficulty string `json:"difficulty"`
	Hardcore   bool   `json:"hardcore"`
	WorldType  string `json:"worldType"`
	MaxPlayers int    `json:"maxPlayers"`
	OnlineMode bool   `json:"onlineMode"`
	Port       int    `json:"port"`
	Seed       string `json:"seed"`
}

// settings arma y valida lo que se escribe en server.properties
func (body propertiesBody) settings(mcVersion string) (properties.Settings, error) {
	levelType, err := properties.LevelType(body.WorldType, mcVersion)
	if err != nil {
		return properties.Settings{}, err
	}
	settings := properties.Settings{
		MOTD: body.MOTD, Difficulty: body.Difficulty, Hardcore: body.Hardcore, LevelType: levelType,
		MaxPlayers: body.MaxPlayers, OnlineMode: body.OnlineMode, Port: body.Port, Seed: body.Seed,
	}
	return settings, settings.Validate()
}

func (s *Server) handleWriteProperties(w http.ResponseWriter, r *http.Request) {
	var body propertiesBody
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	mcVersion := ""
	if summary.Meta != nil {
		mcVersion = summary.Meta.MCVersion
	}
	settings, err := body.settings(mcVersion)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := properties.WriteInitial(summary.Dir, settings); err != nil {
		writeError(w, r, err)
		return
	}
	s.respondInstance(w, r, summary.Name)
}

func (s *Server) handleAcceptEULA(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Accepted bool `json:"accepted"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if !body.Accepted {
		writeError(w, r, i18n.NewError(codeEULARequired, nil))
		return
	}
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := eula.Accept(summary.Dir); err != nil {
		writeError(w, r, err)
		return
	}
	s.respondInstance(w, r, summary.Name)
}

type startBody struct {
	IgnoreJavaMismatch bool `json:"ignoreJavaMismatch"`
}

// readOptionalJSON acepta un cuerpo vacio, para las acciones que casi nunca
// llevan opciones
func readOptionalJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.ContentLength == 0 {
		return nil
	}
	return readJSON(w, r, target)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var body startBody
	if err := readOptionalJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	name := r.PathValue("name")
	if s.jobs.busy(name) {
		writeError(w, r, i18n.NewError(codeInstanceBusy, i18n.Params{"name": name}))
		return
	}
	if err := s.servers.Start(name, supervisor.StartOptions{IgnoreJavaMismatch: body.IgnoreJavaMismatch}); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, visibleStatus(s.servers.Status(name), who(r), languageOf(r)))
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.servers.Stop(name); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, visibleStatus(s.servers.Status(name), who(r), languageOf(r)))
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	var body startBody
	if err := readOptionalJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	name := r.PathValue("name")
	if s.jobs.busy(name) {
		writeError(w, r, i18n.NewError(codeInstanceBusy, i18n.Params{"name": name}))
		return
	}
	if !isActive(s.servers.Status(name).State) && !who(r).can(name, permStart) {
		// reiniciar uno detenido lo enciende
		writeError(w, r, i18n.NewError(codeForbidden, nil))
		return
	}
	// Restart espera a que termine el apagado, que puede tardar: se responde
	// al toque y el resultado llega por el stream
	go func() {
		_ = s.servers.Restart(name, supervisor.StartOptions{IgnoreJavaMismatch: body.IgnoreJavaMismatch})
	}()
	writeJSON(w, http.StatusAccepted, visibleStatus(s.servers.Status(name), who(r), languageOf(r)))
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Command string `json:"command"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.servers.Send(r.PathValue("name"), body.Command); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := instance.Get(name); err != nil {
		writeError(w, r, err)
		return
	}
	var after uint64
	if raw := r.URL.Query().Get("after"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			writeError(w, r, i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()}))
			return
		}
		after = parsed
	}
	lines := s.servers.Logs(name, after)
	if lines == nil {
		lines = []supervisor.Line{}
	}
	writeJSON(w, http.StatusOK, lines)
}

// handleCrash devuelve el informe de la ultima caida, o el final de la consola
func (s *Server) handleCrash(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	source, text, ok := supervisor.CrashLog(summary.Dir)
	if !ok {
		writeError(w, r, i18n.NewError(codeNoCrashLog, nil))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"source": source, "text": text})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := instance.Get(name); err != nil {
		writeError(w, r, err)
		return
	}
	language := languageOf(r)
	events := s.servers.Events(name)
	views := make([]eventView, 0, len(events))
	for _, event := range events {
		views = append(views, newEventView(event, language))
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobs.get(r.PathValue("id"))
	if !ok || !(streamItem{kind: "job", instance: job.Instance}).visibleTo(who(r)) {
		writeError(w, r, i18n.NewError(codeJobNotFound, nil))
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// eventView es un evento con el mensaje ya traducido, de respaldo
type eventView struct {
	supervisor.Event
	Message string `json:"message"`
}

func newEventView(event supervisor.Event, language string) eventView {
	return eventView{Event: event, Message: event.Message(language)}
}
