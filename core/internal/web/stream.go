package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"minecraft-manager/internal/supervisor"
)

// hub junta lo que hay que mandar en vivo al panel: los avisos del supervisor y
// los cambios de las tareas
type hub struct {
	servers Servers

	mu      sync.Mutex
	clients map[chan streamItem]struct{}
}

type streamItem struct {
	kind     string
	instance string
	payload  func(language string) any
}

func newHub(servers Servers) *hub {
	return &hub{servers: servers, clients: map[chan streamItem]struct{}{}}
}

func (h *hub) publishJob(job Job) {
	h.broadcast(streamItem{kind: "job", instance: job.Instance, payload: func(string) any { return job }})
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
			h.broadcast(streamItem{kind: "line", instance: notice.Instance, payload: func(string) any {
				return map[string]any{"instance": notice.Instance, "seq": line.Seq, "time": line.Time, "text": line.Text}
			}})
		case notice.Event != nil:
			event := *notice.Event
			h.broadcast(streamItem{kind: "event", instance: notice.Instance, payload: func(language string) any {
				view := newEventView(event, language)
				return map[string]any{"event": view, "status": h.servers.Status(event.Instance)}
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
			h.broadcast(streamItem{kind: "status", instance: current.Name, payload: func(string) any { return current }})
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
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case item := <-client:
			if only != "" && item.instance != only {
				continue
			}
			data, err := json.Marshal(item.payload(language))
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", item.kind, data)
			flusher.Flush()
		}
	}
}
