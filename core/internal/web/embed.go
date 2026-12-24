package web

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
)

const codeIntegrationNoPage = "integration.no_page"

// permTabs es lo que hace falta para ver las pestañas de las integraciones. no
// es el de manejarlas, que mandan comandos
const permTabs = permStats

const (
	embedTTL = 24 * time.Hour
	// lo que se lee de una pagina para sumarle memoryStorage
	embedPageLimit = 1 << 20
)

// embeds son las paginas de las integraciones que se estan mirando por el panel.
// no son de fiar: las sirve un plugin, y desde el sitio del panel podrian usar la
// sesion de quien mira. por eso van aisladas (ver embedPolicy), y como asi el
// navegador no manda la cookie, la direccion lleva una clave
type embeds struct {
	mu   sync.Mutex
	open map[string]openPage
}

type openPage struct {
	// de que sesion es: si se cierra o pierde el permiso, deja de servir
	session               string
	instance, integration string
	expires               time.Time
}

// ticket da la clave de una pagina, la misma mientras dure para que el navegador
// aproveche lo que ya bajo
func (e *embeds) ticket(wanted openPage, now time.Time) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for token, found := range e.open {
		if now.After(found.expires) {
			delete(e.open, token)
		} else if found.session == wanted.session && found.instance == wanted.instance && found.integration == wanted.integration && found.expires.Sub(now) > embedTTL/2 {
			return token
		}
	}
	if e.open == nil {
		e.open = map[string]openPage{}
	}
	wanted.expires = now.Add(embedTTL)
	token := randomToken(32)
	e.open[token] = wanted
	return token
}

func (e *embeds) find(token string, now time.Time) (openPage, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	found, ok := e.open[token]
	return found, ok && now.Before(found.expires)
}

// handleListTabs dice que integraciones tienen una pestaña en la instancia
func (s *Server) handleListTabs(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	ids := []string{}
	for _, item := range s.integrations {
		if _, ok := item.(integration.Page); ok && integration.Available(item, summary.Dir) {
			ids = append(ids, item.ID())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tabs": ids})
}

func (s *Server) integrationPage(r *http.Request) (integration.Page, integration.Target, error) {
	found, target, err := s.integrationTarget(r)
	if err != nil {
		return nil, target, err
	}
	page, ok := found.(integration.Page)
	if !ok {
		return nil, target, i18n.NewError(codeIntegrationNotFound, nil)
	}
	return page, target, nil
}

func (s *Server) handleTabState(w http.ResponseWriter, r *http.Request) {
	page, target, err := s.integrationPage(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	state, err := page.Page(target)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// handleOpenTab da la direccion para mostrar la pagina de una integracion
func (s *Server) handleOpenTab(w http.ResponseWriter, r *http.Request) {
	page, target, err := s.integrationPage(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		writeError(w, r, i18n.NewError(codeAuthRequired, nil))
		return
	}
	if page.Address(target) == "" {
		writeError(w, r, i18n.NewError(codeIntegrationNoPage, nil))
		return
	}
	token := s.embeds.ticket(openPage{session: hashToken(cookie.Value), instance: target.Name, integration: r.PathValue("integration")}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"url": "/embed/" + token + "/"})
}

// embedPolicy aisla la pagina aunque se abra en su propia pestaña: queda como si
// fuera de otro sitio, sin la sesion del panel ni forma de llamar a su API
const embedPolicy = "sandbox allow-scripts; frame-ancestors 'self'"

// aislada tampoco tiene donde guardar sus preferencias, y al intentarlo falla. se
// le da un lugar que dura lo que la pagina abierta
const memoryStorage = `<script>for (const name of ['localStorage', 'sessionStorage']) {
  const saved = new Map()
  Object.defineProperty(window, name, { value: {
    getItem: (key) => saved.get(String(key)) ?? null,
    setItem: (key, value) => void saved.set(String(key), String(value)),
    removeItem: (key) => void saved.delete(String(key)),
    clear: () => saved.clear(),
    key: (index) => [...saved.keys()][index] ?? null,
    get length() { return saved.size },
  } })
}</script>`

// embedHeaders es lo unico que se le pasa: nada de cookies ni de donde viene
var embedHeaders = []string{"Accept", "Accept-Encoding", "Accept-Language", "Cache-Control", "If-Modified-Since", "If-None-Match", "Last-Event-Id", "Range"}

// handleEmbed trae la pagina de una integracion, que atiende solo en esta
// maquina. la ruta es publica porque la sesion se revisa con la clave
func (s *Server) handleEmbed(w http.ResponseWriter, r *http.Request) {
	open, ok := s.embeds.find(r.PathValue("token"), time.Now())
	if !ok {
		http.NotFound(w, r)
		return
	}
	id, ok := s.auth.sessionByKey(open.session)
	if !ok || on(permTabs).check(id, open.instance) != nil {
		http.NotFound(w, r)
		return
	}
	found, err := s.findIntegration(open.integration)
	summary, missing := instance.Get(open.instance)
	page, isPage := found.(integration.Page)
	if err != nil || missing != nil || !isPage {
		http.NotFound(w, r)
		return
	}
	address := page.Address(integration.Target{Name: summary.Name, Dir: summary.Dir, Servers: s.servers})
	if address == "" {
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		return
	}

	path := r.PathValue("path")
	home := path == "" || path == "index.html"
	header := w.Header()
	header.Set("Content-Security-Policy", embedPolicy)
	header.Set("Access-Control-Allow-Origin", "*")
	header.Del("X-Frame-Options")
	proxy := httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL = &url.URL{Scheme: "http", Host: address, Path: "/" + path, RawQuery: r.URL.RawQuery}
			request.Out.Host = address
			request.Out.Header = http.Header{}
			for _, name := range embedHeaders {
				if values := r.Header.Values(name); len(values) > 0 {
					request.Out.Header[name] = values
				}
			}
			if home {
				// hay que poder leerla entera
				for _, name := range []string{"Accept-Encoding", "Range", "If-None-Match", "If-Modified-Since"} {
					request.Out.Header.Del(name)
				}
			}
		},
		ModifyResponse: func(response *http.Response) error {
			for _, name := range []string{"Set-Cookie", "Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Access-Control-Allow-Origin", "Referrer-Policy", "Location"} {
				response.Header.Del(name)
			}
			// lo ve quien tiene permiso: que no lo guarde nadie en el camino
			if cache := response.Header.Get("Cache-Control"); cache != "" {
				response.Header.Set("Cache-Control", strings.ReplaceAll(cache, "public", "private"))
			}
			if !home || response.StatusCode != http.StatusOK {
				return nil
			}
			return addMemoryStorage(response)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	proxy.ServeHTTP(w, r)
}

func addMemoryStorage(response *http.Response) error {
	content, err := io.ReadAll(io.LimitReader(response.Body, embedPageLimit))
	response.Body.Close()
	if err != nil {
		return err
	}
	content = bytes.Replace(content, []byte("<head>"), []byte("<head>"+memoryStorage), 1)
	response.Body = io.NopCloser(bytes.NewReader(content))
	response.ContentLength = int64(len(content))
	response.Header.Set("Content-Length", strconv.Itoa(len(content)))
	response.Header.Set("Cache-Control", "no-store")
	response.Header.Del("Etag")
	response.Header.Del("Last-Modified")
	return nil
}
