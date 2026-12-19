// el paquete web es el panel: una API JSON con login, un stream en vivo de
// consolas y eventos, y (desde la etapa 4) el frontend embebido
package web

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/supervisor"
)

// Servers es lo que la API usa del supervisor, para poder probarla sin
// arrancar procesos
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
}

type Server struct {
	store   *config.Store
	version string
	servers Servers
	auth    *auth
	jobs    *jobs
	hub     *hub
	ops     operations
	mux     *http.ServeMux
	updates updateCache
}

// NewServer arma el panel. authPath es donde se guarda la cuenta de
// administrador
func NewServer(store *config.Store, version string, servers Servers, authPath string) (*Server, error) {
	a, err := newAuth(authPath)
	if err != nil {
		return nil, err
	}

	s := &Server{store: store, version: version, servers: servers, auth: a, ops: defaultOperations(), mux: http.NewServeMux()}
	s.hub = newHub(servers)
	s.jobs = newJobs(s.hub.publishJob)
	s.routes()
	go s.hub.run()
	go s.hub.pushStatuses()
	return s, nil
}

// SetupToken es el codigo de un solo uso para crear el administrador, vacio si
// ya existe
func (s *Server) SetupToken() string {
	return s.auth.SetupToken()
}

func (s *Server) routes() {
	public := func(pattern string, handler http.HandlerFunc) {
		s.mux.Handle(pattern, handler)
	}
	private := func(pattern string, handler http.HandlerFunc) {
		s.mux.Handle(pattern, s.requireSession(handler))
	}

	public("GET /api/health", s.handleHealth)
	public("GET /api/setup", s.handleSetupStatus)
	public("POST /api/setup", s.handleSetup)
	public("POST /api/login", s.handleLogin)
	public("POST /api/logout", s.handleLogout)
	private("GET /api/me", s.handleMe)

	private("GET /api/catalog/loaders", s.handleLoaders)
	private("GET /api/catalog/loaders/{loader}/mc-versions", s.handleMCVersions)
	private("GET /api/catalog/loaders/{loader}/mc-versions/{mc}/versions", s.handleLoaderVersions)
	private("GET /api/catalog/arclight/{mc}/bases", s.handleArclightBases)
	private("GET /api/catalog/world-types", s.handleWorldTypes)
	private("GET /api/catalog/properties-defaults", s.handleNewPropertiesDefaults)

	private("GET /api/instances", s.handleListInstances)
	private("POST /api/instances", s.handleCreateInstance)
	private("GET /api/instances/{name}", s.handleGetInstance)
	private("DELETE /api/instances/{name}", s.handleDeleteInstance)
	private("PATCH /api/instances/{name}/settings", s.handleUpdateSettings)
	private("POST /api/instances/{name}/install", s.handleInstall)
	private("POST /api/instances/{name}/java/repair", s.handleRepairJava)
	private("GET /api/instances/{name}/properties/defaults", s.handlePropertiesDefaults)
	private("POST /api/instances/{name}/properties", s.handleWriteProperties)
	private("POST /api/instances/{name}/eula", s.handleAcceptEULA)
	private("POST /api/instances/{name}/start", s.handleStart)
	private("POST /api/instances/{name}/stop", s.handleStop)
	private("POST /api/instances/{name}/restart", s.handleRestart)
	private("POST /api/instances/{name}/command", s.handleCommand)
	private("GET /api/instances/{name}/logs", s.handleLogs)
	private("GET /api/instances/{name}/events", s.handleEvents)
	private("GET /api/jobs/{id}", s.handleJob)
	private("GET /api/settings", s.handleGetSettings)
	private("PATCH /api/settings", s.handleUpdateSettingsGlobal)
	private("GET /api/tunnels/playit", s.handlePlayitStatus)
	private("POST /api/tools/{tool}/download", s.handleDownloadTool)
	private("GET /api/stream", s.handleStream)
	private("GET /api/update", s.handleUpdateCheck)
	private("GET /api/instances/{name}/backups", s.handleListBackups)
	private("POST /api/instances/{name}/backups", s.handleCreateBackup)
	private("GET /api/instances/{name}/backups/{file}", s.handleDownloadBackup)
	private("POST /api/instances/{name}/backups/{file}/restore", s.handleRestoreBackup)
	private("DELETE /api/instances/{name}/backups/{file}", s.handleDeleteBackup)
	private("GET /api/instances/{name}/addons", s.handleListAddons)
	private("POST /api/instances/{name}/addons/{kind}", s.handleUploadAddon)
	private("PATCH /api/instances/{name}/addons/{kind}/{file}", s.handleToggleAddon)
	private("DELETE /api/instances/{name}/addons/{kind}/{file}", s.handleDeleteAddon)
	private("GET /api/instances/{name}/properties", s.handleGetProperties)
	private("PATCH /api/instances/{name}/properties", s.handleUpdateProperties)
	private("GET /api/instances/{name}/players", s.handleListPlayers)
	private("POST /api/instances/{name}/players/{player}/{action}", s.handlePlayerAction)

	public("GET /", s.handleFrontend)
}

// ServeHTTP agrega los headers de seguridad y la revision de origen antes de
// pasarle la request a las rutas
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

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.auth.sessionFor(r); !ok {
			writeError(w, r, i18n.NewError(codeAuthRequired, nil))
			return
		}
		next(w, r)
	}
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
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}

	token, ttl, err := s.auth.login(clientIP(r), body.Username, body.Password, body.Remember)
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
	username, _ := s.auth.sessionFor(r)
	writeJSON(w, http.StatusOK, map[string]any{"username": username, "version": s.version})
}
