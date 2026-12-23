package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
)

// hub junta lo que hay que mandar en vivo al panel: los avisos del supervisor y
// los cambios de las tareas
type hub struct {
	servers Servers
	// mira cada linea de consola, por si hay algo que avisar
	watch func(instance, line string) *integration.Alert

	mu      sync.Mutex
	clients map[chan streamItem]struct{}
}

type streamItem struct {
	kind     string
	instance string
	// lo que se manda depende de quien lo recibe
	payload func(language string, id identity) (kind string, body any)
}

// visibleTo dice si el usuario puede recibir este aviso. las lineas son la
// consola, y las descargas de Playit y ngrok no son de ninguna instancia
func (item streamItem) visibleTo(id identity) bool {
	switch {
	case strings.HasPrefix(item.instance, toolJobPrefix):
		return id.admin
	case item.kind == "line":
		return id.can(item.instance, permConsoleRead)
	}
	return id.can(item.instance, permView)
}

func newHub(servers Servers, watch func(instance, line string) *integration.Alert) *hub {
	return &hub{servers: servers, watch: watch, clients: map[chan streamItem]struct{}{}}
}

func (h *hub) publishJob(job Job) {
	h.broadcast(streamItem{kind: "job", instance: job.Instance, payload: func(string, identity) (string, any) { return "job", job }})
}

func (h *hub) publishAlert(instance string, alert integration.Alert) {
	h.broadcast(streamItem{kind: "alert", instance: instance, payload: func(string, identity) (string, any) {
		return "alert", map[string]any{"instance": instance, "code": alert.Code, "params": alert.Params}
	}})
}

func (h *hub) broadcast(item streamItem) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		select {
		case client <- item:
		default:
			// un navegador lento pierde avisos en vez de trabar al resto. al
			// reconectar recupera la consola con /logs?after=
		}
	}
}

func (h *hub) add() chan streamItem {
	client := make(chan streamItem, 512)
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()
	return client
}

func (h *hub) remove(client chan streamItem) {
	h.mu.Lock()
	delete(h.clients, client)
	h.mu.Unlock()
}

// run reparte los avisos del supervisor hasta que se cierre su suscripcion
func (h *hub) run() {
	notices, _ := h.servers.Subscribe()
	for notice := range notices {
		switch {
		case notice.Line != nil:
			line := *notice.Line
			h.broadcast(streamItem{kind: "line", instance: notice.Instance, payload: func(string, identity) (string, any) {
				return "line", map[string]any{"instance": notice.Instance, "seq": line.Seq, "time": line.Time, "text": line.Text}
			}})
			if alert := h.watch(notice.Instance, line.Text); alert != nil {
				h.publishAlert(notice.Instance, *alert)
			}
		case notice.Event != nil:
			event := *notice.Event
			h.broadcast(streamItem{kind: "event", instance: notice.Instance, payload: func(language string, id identity) (string, any) {
				status := visibleStatus(h.servers.Status(event.Instance), id, language)
				if !id.can(event.Instance, permStats) {
					// el evento puede nombrar a un jugador: solo se cuenta como quedo
					return "status", status
				}
				return "event", map[string]any{"event": newEventView(event, language), "status": status}
			}})
		}
	}
}

const heartbeatEvery = 25 * time.Second

// statusEvery es cada cuanto se manda el estado de los servidores que estan
// corriendo, para que el panel muestre su consumo y sus jugadores al dia
const statusEvery = 5 * time.Second

func (h *hub) pushStatuses() {
	ticker := time.NewTicker(statusEvery)
	defer ticker.Stop()
	for range ticker.C {
		for _, status := range h.servers.Statuses() {
			switch status.State {
			case supervisor.StateStopped, supervisor.StateCrashed:
				continue
			}
			current := status
			h.broadcast(streamItem{kind: "status", instance: current.Name, payload: func(language string, id identity) (string, any) {
				return "status", visibleStatus(current, id, language)
			}})
		}
	}
}

// handleStream manda en vivo, con Server-Sent Events, las lineas de consola,
// los eventos (con el estado nuevo del servidor) y las tareas. ?instance=
// filtra una sola instancia, para la pantalla de consola
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming no soportado", http.StatusInternalServerError)
		return
	}

	only := r.URL.Query().Get("instance")
	if only != "" && !who(r).can(only, permView) {
		writeError(w, r, i18n.NewError("instance.not_found", i18n.Params{"name": only}))
		return
	}
	language := languageOf(r)

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Accel-Buffering", "no")
	// se suscribe antes de avisar que esta conectado: si no, lo que pase entre
	// el aviso y la suscripcion se pierde
	client := s.hub.add()
	defer s.hub.remove(client)

	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": conectado\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, ok := s.auth.sessionFor(r); !ok {
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case item := <-client:
			if only != "" && item.instance != only {
				continue
			}
			// se revisa en cada aviso: la cuenta pudo perder el acceso o cerrar la
			// sesion con el stream abierto
			id, ok := s.auth.sessionFor(r)
			if !ok || id.mustChange {
				return
			}
			if !item.visibleTo(id) {
				continue
			}
			kind, body := item.payload(language, id)
			data, err := json.Marshal(body)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
			flusher.Flush()
		}
	}
}
