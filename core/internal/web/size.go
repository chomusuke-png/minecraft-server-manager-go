package web

import (
	"net/http"
	"sync"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/instance"
)

// un mundo grande tiene miles de archivos: no se recorre en cada pedido
const sizeMaxAge = time.Minute

// sizeCache guarda la ultima medida de cada instancia
type sizeCache struct {
	mu    sync.Mutex
	sizes map[string]*measuredSize
}

type measuredSize struct {
	// se tiene mientras se mide, para que dos pedidos a la vez midan una sola vez
	mu    sync.Mutex
	at    time.Time
	bytes int64
}

func (c *sizeCache) get(name, dir string) (int64, error) {
	c.mu.Lock()
	if c.sizes == nil {
		c.sizes = map[string]*measuredSize{}
	}
	entry := c.sizes[name]
	if entry == nil {
		entry = &measuredSize{}
		c.sizes[name] = entry
	}
	c.mu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if !entry.at.IsZero() && time.Since(entry.at) < sizeMaxAge {
		return entry.bytes, nil
	}
	bytes, err := files.Size(dir)
	if err != nil {
		return 0, err
	}
	entry.bytes, entry.at = bytes, time.Now()
	return bytes, nil
}

// forget obliga a medir de nuevo, despues de un cambio hecho desde el panel
func (c *sizeCache) forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sizes, name)
}

func (s *Server) handleSize(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	bytes, err := s.sizes.get(summary.Name, summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"bytes": bytes})
}
