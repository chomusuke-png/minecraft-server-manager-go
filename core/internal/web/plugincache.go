package web

import (
	"sync"
	"time"
)

const (
	pluginCacheAge = 5 * time.Minute
	// cuantas busquedas distintas se guardan
	pluginCacheSize = 200
)

type pluginQuery struct {
	source, text, mcVersion string
	page                    int
}

// pluginCache guarda las ultimas busquedas. Hangar tarda cerca de un segundo en
// contestar cada una
type pluginCache struct {
	mu      sync.Mutex
	entries map[pluginQuery]*cachedSearch
}

type cachedSearch struct {
	// se tiene mientras se busca, para que dos pedidos iguales hagan uno solo
	mu   sync.Mutex
	at   time.Time
	hits []pluginHit
	more bool
}

// get da la busqueda guardada, o la hace. los resultados son compartidos: quien
// los cambie tiene que copiarlos
func (c *pluginCache) get(query pluginQuery, search func() ([]pluginHit, bool, error)) ([]pluginHit, bool, error) {
	c.mu.Lock()
	entry := c.entries[query]
	if entry == nil {
		if c.entries == nil || len(c.entries) >= pluginCacheSize {
			c.entries = map[pluginQuery]*cachedSearch{}
		}
		entry = &cachedSearch{}
		c.entries[query] = entry
	}
	c.mu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if !entry.at.IsZero() && time.Since(entry.at) < pluginCacheAge {
		return entry.hits, entry.more, nil
	}
	hits, more, err := search()
	if err != nil {
		return nil, false, err
	}
	entry.hits, entry.more, entry.at = hits, more, time.Now()
	return hits, more, nil
}
