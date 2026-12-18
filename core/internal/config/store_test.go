package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreGetReturnsACopy(t *testing.T) {
	store := NewStore(&Config{RAMGB: 4}, "")
	got := store.Get()
	got.RAMGB = 99
	if store.Get().RAMGB != 4 {
		t.Error("cambiar la copia no deberia cambiar la configuracion")
	}
}

func TestStoreUpdatePersistsWithoutAnchoredPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := DefaultConfig()
	if err := saveConfig(path, original); err != nil {
		t.Fatal(err)
	}

	// en memoria las rutas quedan absolutas, como las deja Load
	loaded := *original
	loaded.PlayitPath = filepath.Join(t.TempDir(), "absoluta", "playit.exe")
	store := NewStore(&loaded, path)

	updated, err := store.Update(func(cfg *Config) error {
		cfg.RAMGB = 8
		cfg.NgrokAuthToken = "token"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.RAMGB != 8 || store.Get().NgrokAuthToken != "token" {
		t.Errorf("got %+v", updated)
	}
	if store.Get().PlayitPath != loaded.PlayitPath {
		t.Error("en memoria deberia seguir la ruta anclada")
	}

	raw, _ := os.ReadFile(path)
	var saved Config
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.RAMGB != 8 || saved.NgrokAuthToken != "token" {
		t.Errorf("no guardo el cambio: %s", raw)
	}
	if strings.Contains(string(raw), "absoluta") || saved.PlayitPath != original.PlayitPath {
		t.Errorf("no deberia guardar la ruta absoluta: %s", raw)
	}
}

func TestStoreUpdateErrorChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(&Config{RAMGB: 4}, path)

	_, err := store.Update(func(cfg *Config) error {
		cfg.RAMGB = 8
		return errors.New("invalido")
	})
	if err == nil {
		t.Fatal("deberia devolver el error")
	}
	if store.Get().RAMGB != 4 {
		t.Error("no deberia cambiar en memoria")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("no deberia escribir el archivo")
	}
}
