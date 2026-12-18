package config

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

// Store guarda la configuracion que comparten el panel y el supervisor. el
// panel la cambia mientras los servidores corren, asi que nadie lee el struct
// directo: Get da una copia y Update cambia y guarda de una sola vez
type Store struct {
	mu   sync.RWMutex
	cfg  Config
	path string
}

// NewStore envuelve una configuracion ya cargada. path es donde se guarda al
// cambiarla; vacio la deja solo en memoria, para los tests
func NewStore(cfg *Config, path string) *Store {
	return &Store{cfg: *cfg, path: path}
}

// Path es donde vive config.json
func Path() string {
	return getConfigPath()
}

// Get devuelve una copia: cambiarla no cambia la configuracion
func (s *Store) Get() *Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copied := s.cfg
	return &copied
}

// Update aplica change sobre la configuracion y la guarda en config.json. si
// change devuelve error no se cambia nada
func (s *Store) Update(change func(*Config) error) (*Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	updated := s.cfg
	if err := change(&updated); err != nil {
		return nil, err
	}

	if s.path != "" {
		if err := s.persist(change); err != nil {
			return nil, err
		}
	}

	s.cfg = updated
	copied := updated
	return &copied, nil
}

// persist aplica el cambio sobre el archivo tal cual esta en disco, y no sobre
// la copia en memoria: esa tiene las rutas de playit y ngrok ya ancladas a la
// carpeta del programa, y guardarlas asi dejaria config.json atado a una ruta
// absoluta
func (s *Store) persist(change func(*Config) error) error {
	stored := DefaultConfig()
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, stored); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}

	if err := change(stored); err != nil {
		return err
	}
	return saveConfig(s.path, stored)
}
