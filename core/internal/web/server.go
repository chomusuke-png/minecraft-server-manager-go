package web

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/cloudflare"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/hangar"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/modrinth"
	"minecraft-manager/internal/modsites"
	"minecraft-manager/internal/playitapi"
	"minecraft-manager/internal/spiget"
	"minecraft-manager/internal/supervisor"
)

type Servers interface {
	Start(name string, opts supervisor.StartOptions) error
	Stop(name string) error
	Restart(name string, opts supervisor.StartOptions) error
	Send(name, command string) error
	Status(name string) supervisor.Status
	Logs(name string, after uint64) []supervisor.Line
	Events(name string) []supervisor.Event
	Statuses() []supervisor.Status
	Subscribe() (<-chan supervisor.Notice, func())
	Note(name, code string, params i18n.Params)
}

type Server struct {
	store      *config.Store
	version    string
	servers    Servers
	auth       *auth
	jobs       *jobs
	hub        *hub
	ops        operations
	spiget     *spiget.Client
	hangar     *hangar.Client
	modrinth   *modrinth.Client
	modSites   map[string]modsites.Site
	domains    *domain.Client
	cloudflare *cloudflare.Client
	dns        *dnsKeeper
	playit     *playitapi.Client
	// de a un cambio por vez, para no crear dos veces el mismo tunel
	playitChanging sync.Mutex
	playitWait     time.Duration
	integrations   []integration.Integration
	embeds         embeds
	mux            *http.ServeMux
	texturesDir    string
	rules          map[string]access
	updates        updateCache
	restart        chan struct{}
	resumed        *updateResult
	// cambia en cada arranque: el navegador sabe asi que ya atiende el nuevo
	boot        string
	updateWarn  time.Duration
	sizes       sizeCache
	machine     machineCPU
	searches    pluginCache
	tasks       *taskRunner
	saveTimeout time.Duration
	saving      sync.Map // por instancia, un *sync.Mutex
}

func NewServer(store *config.Store, version string, servers Servers, authPath string) (*Server, error) {
	a, err := newAuth(authPath)
	if err != nil {
		return nil, err
	}

	s := &Server{store: store, version: version, servers: servers, auth: a, ops: defaultOperations(), hangar: hangar.New(), modrinth: modrinth.New(), domains: domain.New(), integrations: newIntegrations(), spiget: spiget.New(), mux: http.NewServeMux(), rules: map[string]access{}, texturesDir: approot.Path("textures"), saveTimeout: defaultSaveTimeout}
	s.modSites = map[string]modsites.Site{siteModrinth: modsites.NewModrinth(), siteCurseForge: modsites.NewCurseForge(s.curseForgeKey)}
	s.hub = newHub(servers, s.watchLine)
	s.jobs = newJobs(s.hub.publishJob)
	s.tasks = newTaskRunner(s)
	s.cloudflare = cloudflare.New(s.cloudflareToken)
	s.playit, s.playitWait = playitapi.New(func() string { return s.ops.playitSecret() }), defaultPlayitWait
	s.dns = &dnsKeeper{s: s, states: map[string]dnsState{}}
	s.restart, s.boot, s.updateWarn = make(chan struct{}, 1), randomToken(8), time.Minute
	s.routes()
	go s.hub.run()
	go s.hub.pushStatuses()
	return s, nil
}

func (s *Server) SetupToken() string {
	return s.auth.SetupToken()
}

func (s *Server) routes() {
	handle := func(pattern string, rule access, handler http.HandlerFunc) {
		s.rules[pattern] = rule
		s.mux.Handle(pattern, s.guard(rule, handler))
	}

	handle("GET /api/health", public, s.handleHealth)
	handle("GET /api/setup", public, s.handleSetupStatus)
	handle("POST /api/setup", public, s.handleSetup)
	handle("POST /api/login", public, s.handleLogin)
	handle("POST /api/logout", public, s.handleLogout)
	handle("GET /api/me", self, s.handleMe)
	handle("POST /api/me/password", self, s.handleChangePassword)

	handle("GET /api/me/security", self, s.handleSecurity)
	handle("DELETE /api/me/sessions", self, s.handleCloseOtherSessions)
	handle("DELETE /api/me/sessions/{id}", self, s.handleCloseSession)
	handle("POST /api/me/two-factor", self, s.handleStartTwoFactor)
	handle("POST /api/me/two-factor/confirm", self, s.handleConfirmTwoFactor)
	handle("POST /api/me/two-factor/recovery", self, s.handleNewRecoveryCodes)
	handle("DELETE /api/me/two-factor", self, s.handleRemoveTwoFactor)

	handle("GET /api/me/appearance", self, s.handleGetAppearance)
	handle("PUT /api/me/appearance", self, s.handleSetAppearance)

	handle("GET /api/users", admin, s.handleListUsers)
	handle("POST /api/users", admin, s.handleCreateUser)
	handle("PATCH /api/users/{user}", admin, s.handleUpdateUser)
	handle("DELETE /api/users/{user}", admin, s.handleDeleteUser)

	handle("GET /api/roles", admin, s.handleListRoles)
	handle("POST /api/roles", admin, s.handleCreateRole)
	handle("PATCH /api/roles/{role}", admin, s.handleUpdateRole)
	handle("DELETE /api/roles/{role}", admin, s.handleDeleteRole)

	handle("GET /api/catalog/loaders", member, s.handleLoaders)
	handle("GET /api/catalog/loaders/{loader}/mc-versions", member, s.handleMCVersions)
	handle("GET /api/catalog/loaders/{loader}/mc-versions/{mc}/versions", member, s.handleLoaderVersions)
	handle("GET /api/catalog/arclight/{mc}/bases", member, s.handleArclightBases)
	handle("GET /api/catalog/world-types", member, s.handleWorldTypes)
	handle("GET /api/catalog/domain", admin, s.handleNewDomainRecords)
	handle("POST /api/catalog/domain/check", admin, s.handleCheckNewDomain)
	handle("GET /api/catalog/port", admin, s.handlePort)
	handle("GET /api/catalog/properties-defaults", admin, s.handleNewPropertiesDefaults)

	handle("GET /api/instances", member, s.handleListInstances)
	handle("GET /api/machine", member, s.handleMachine)
	handle("GET /api/disk", admin, s.handleDisk)
	handle("POST /api/instances", admin, s.handleCreateInstance)
	handle("GET /api/instances/{name}", on(permView), s.handleGetInstance)
	handle("DELETE /api/instances/{name}", on(permDelete), s.handleDeleteInstance)
	handle("PATCH /api/instances/{name}/settings", on(permView), s.handleUpdateSettings)
	handle("POST /api/instances/{name}/install", on(permInstall), s.handleInstall)
	handle("POST /api/instances/{name}/java/repair", on(permInstall), s.handleRepairJava)
	handle("GET /api/instances/{name}/port", on(permSettings), s.handlePort)
	handle("GET /api/instances/{name}/properties/defaults", on(permProperties), s.handlePropertiesDefaults)
	handle("POST /api/instances/{name}/properties", on(permProperties), s.handleWriteProperties)
	handle("POST /api/instances/{name}/eula", on(permInstall), s.handleAcceptEULA)
	handle("POST /api/instances/{name}/start", on(permStart), s.handleStart)
	handle("POST /api/instances/{name}/stop", on(permStop), s.handleStop)
	handle("POST /api/instances/{name}/restart", on(permRestart), s.handleRestart)
	handle("POST /api/instances/{name}/command", on(permConsoleSend), s.handleCommand)
	handle("GET /api/instances/{name}/logs", on(permConsoleRead), s.handleLogs)
	handle("GET /api/instances/{name}/crash", on(permConsoleRead), s.handleCrash)
	handle("GET /api/instances/{name}/icon", on(permView), s.handleGetIcon)
	handle("PUT /api/instances/{name}/icon", on(permProperties), s.handleSetIcon)
	handle("DELETE /api/instances/{name}/icon", on(permProperties), s.handleDeleteIcon)
	handle("GET /api/instances/{name}/size", on(permStats), s.handleSize)
	handle("GET /api/instances/{name}/world", on(permStats), s.handleWorld)
	// las integraciones mandan comandos al servidor
	handle("GET /api/instances/{name}/integrations", on(permConsoleSend), s.handleListIntegrations)
	handle("GET /api/instances/{name}/integrations/{integration}", on(permConsoleSend), s.handleIntegrationState)
	handle("POST /api/instances/{name}/integrations/{integration}/{action}", on(permConsoleSend), s.handleIntegrationAction)
	// lo que muestran en su pestaña lo ve mas gente, pero no se maneja desde ahi
	handle("GET /api/instances/{name}/tabs", on(permTabs), s.handleListTabs)
	handle("GET /api/instances/{name}/tabs/{integration}", on(permTabs), s.handleTabState)
	handle("POST /api/instances/{name}/tabs/{integration}/open", on(permTabs), s.handleOpenTab)
	handle("GET /embed/{token}/{path...}", public, s.handleEmbed)
	handle("GET /api/instances/{name}/stats", on(permStats), s.handleListStats)
	handle("GET /api/instances/{name}/stats/{player}", on(permStats), s.handleGetStats)
	handle("GET /api/instances/{name}/events", on(permStats), s.handleEvents)
	handle("GET /api/jobs/{id}", member, s.handleJob)
	handle("GET /api/settings", admin, s.handleGetSettings)
	handle("PATCH /api/settings", admin, s.handleUpdateSettingsGlobal)
	handle("GET /api/cloudflare/zones", admin, s.handleCloudflareZones)
	handle("GET /api/tunnels/playit", admin, s.handlePlayitStatus)
	handle("GET /api/tunnels/playit/list", admin, s.handlePlayitTunnels)
	handle("GET /api/instances/{name}/playit", on(permTunnel), s.handlePlayitTunnel)
	handle("POST /api/instances/{name}/playit", on(permTunnel), s.handleEnsurePlayitTunnel)
	handle("POST /api/instances/{name}/playit/voice", on(permTunnel), s.handlePlayitVoice)
	handle("POST /api/tools/{tool}/download", admin, s.handleDownloadTool)
	handle("GET /api/textures", member, s.handleListTextures)
	handle("GET /api/textures/{block}", public, s.handleGetTexture)
	handle("GET /api/stream", member, s.handleStream)
	handle("GET /api/update", admin, s.handleUpdateCheck)
	handle("POST /api/update", admin, s.handleUpdate)
	handle("GET /api/instances/{name}/addons", on(permAddons), s.handleListAddons)
	handle("POST /api/instances/{name}/addons/{kind}", on(permAddons), s.handleUploadAddon)
	handle("GET /api/instances/{name}/plugins/search", on(permAddons), s.handleSearchPlugins)
	handle("GET /api/instances/{name}/plugins/{source}/{project}/versions", on(permAddons), s.handlePluginVersions)
	handle("POST /api/instances/{name}/plugins/{source}/{project}/install", on(permAddons), s.handleInstallPlugin)
	handle("GET /api/instances/{name}/mods/search", on(permAddons), s.handleSearchMods)
	handle("GET /api/instances/{name}/mods/{source}/{project}/versions", on(permAddons), s.handleModVersions)
	handle("POST /api/instances/{name}/mods/{source}/{project}/install", on(permAddons), s.handleInstallMod)
	handle("POST /api/instances/{name}/addons/{kind}/bulk", on(permAddons), s.handleBulkAddons)
	handle("PATCH /api/instances/{name}/addons/{kind}/{file}", on(permAddons), s.handleToggleAddon)
	handle("DELETE /api/instances/{name}/addons/{kind}/{file}", on(permAddons), s.handleDeleteAddon)
	handle("GET /api/instances/{name}/properties", on(permProperties), s.handleGetProperties)
	handle("PATCH /api/instances/{name}/properties", on(permProperties), s.handleUpdateProperties)
	handle("GET /api/instances/{name}/files", on(permFiles), s.handleListFiles)
	handle("POST /api/instances/{name}/files", on(permEditFiles), s.handleUploadFile)
	handle("DELETE /api/instances/{name}/files", on(permEditFiles), s.handleDeleteFile)
	handle("GET /api/instances/{name}/files/content", on(permFiles), s.handleReadFile)
	handle("PUT /api/instances/{name}/files/content", on(permEditFiles), s.handleWriteFile)
	handle("GET /api/instances/{name}/files/download", on(permFiles), s.handleDownloadFile)
	handle("GET /api/instances/{name}/domain", on(permTunnel), s.handleDomainRecords)
	handle("POST /api/instances/{name}/domain/records", on(permTunnel), s.handleApplyDomain)
	handle("POST /api/instances/{name}/domain/check", on(permTunnel), s.handleCheckDomain)
	handle("GET /api/instances/{name}/worlds", on(permWorlds), s.handleListWorlds)
	handle("POST /api/instances/{name}/worlds", on(permWorlds), s.handleCreateWorld)
	handle("POST /api/instances/{name}/worlds/upload", on(permWorlds), s.handleUploadWorld)
	handle("PATCH /api/instances/{name}/worlds/{world}", on(permWorlds), s.handleRenameWorld)
	handle("DELETE /api/instances/{name}/worlds/{world}", on(permWorlds), s.handleDeleteWorld)
	handle("POST /api/instances/{name}/worlds/{world}/use", on(permWorlds), s.handleUseWorld)
	handle("GET /api/instances/{name}/worlds/{world}/download", on(permWorlds), s.handleDownloadWorld)
	handle("GET /api/instances/{name}/rules", on(permConsoleSend), s.handleListRules)
	handle("PATCH /api/instances/{name}/rules", on(permConsoleSend), s.handleChangeRules)
	handle("GET /api/instances/{name}/backups", on(permBackups), s.handleListBackups)
	handle("POST /api/instances/{name}/backups", on(permBackups), s.handleCreateBackup)
	handle("POST /api/instances/{name}/backups/check", on(permRestore), s.handleCheckBackups)
	handle("PATCH /api/instances/{name}/backups", on(permRestore), s.handleKeepBackups)
	handle("GET /api/instances/{name}/backups/{backup}", on(permBackups), s.handleGetBackup)
	handle("PATCH /api/instances/{name}/backups/{backup}", on(permRestore), s.handlePinBackup)
	handle("GET /api/instances/{name}/backups/{backup}/download", on(permBackups), s.handleDownloadBackup)
	handle("POST /api/instances/{name}/backups/{backup}/restore", on(permRestore), s.handleRestoreBackup)
	handle("DELETE /api/instances/{name}/backups/{backup}", on(permRestore), s.handleDeleteBackup)
	handle("GET /api/instances/{name}/tasks", on(permTasks), s.handleListTasks)
	handle("POST /api/instances/{name}/tasks", on(permTasks), s.handleCreateTask)
	handle("PUT /api/instances/{name}/tasks/{task}", on(permTasks), s.handleUpdateTask)
	handle("DELETE /api/instances/{name}/tasks/{task}", on(permTasks), s.handleDeleteTask)
	handle("GET /api/instances/{name}/players", on(permStats), s.handleListPlayers)
	handle("GET /api/instances/{name}/players/{player}/head", on(permStats), s.handlePlayerHead)
	handle("POST /api/instances/{name}/players/{player}/{action}", on(permPlayers), s.handlePlayerAction)

	handle("GET /", public, s.handleFrontend)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		header.Set("Cache-Control", "no-store")
	}

	if isMutation(r.Method) && !sameOrigin(r) {
		writeError(w, r, i18n.NewError(codeForbiddenOrigin, nil))
		return
	}
	s.mux.ServeHTTP(w, r)
}

func isMutation(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// sameOrigin frena el CSRF: toda request que cambia algo tiene que traer el
// header X-Requested-With, que un formulario o un <img> de otro sitio no
// pueden poner sin pasar por CORS, y si trae Origin tiene que ser este mismo
// sitio
func sameOrigin(r *http.Request) bool {
	if r.Header.Get("X-Requested-With") != "msm" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host == r.Host
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version})
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"needsSetup": s.auth.needsSetup(), "languages": i18n.Languages()})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.auth.setup(strings.TrimSpace(body.Token), body.Username, body.Password); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body loginRequest
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}

	token, ttl, err := s.auth.login(r, body)
	if err != nil {
		writeError(w, r, err)
		return
	}

	cookie := &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	}
	if body.Remember {
		cookie.MaxAge = int(ttl / time.Second)
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]any{"username": body.Username})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.logout(r)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	id := who(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"username": id.username, "admin": id.admin, "mustChange": id.mustChange, "version": s.version,
	})
}
