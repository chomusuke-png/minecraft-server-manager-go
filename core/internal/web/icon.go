package web

import (
	"bytes"
	"errors"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
)

const (
	iconFile = "server-icon.png"
	// la medida que exige Minecraft: con otra ignora el icono
	iconSize     = 64
	maxIconBytes = 256 << 10
)

// iconVersion cambia cuando cambia el icono, para que el navegador lo vuelva a
// pedir. vacio si la instancia no tiene
func iconVersion(dir string) string {
	info, err := os.Stat(filepath.Join(dir, iconFile))
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return strconv.FormatInt(info.ModTime().UnixMilli(), 36)
}

func (s *Server) handleGetIcon(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	file, info, err := files.Open(summary.Dir, iconFile)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "image/png")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

// handleSetIcon recibe el PNG ya recortado por el panel. se revisa entero, para
// no dejarle a Minecraft algo que no pueda leer
func (s *Server) handleSetIcon(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxIconBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = i18n.NewError(codeIconInvalid, nil)
		}
		writeError(w, r, err)
		return
	}
	// primero la medida: decodificar una imagen enorme gastaria mucha memoria
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err == nil && (config.Width != iconSize || config.Height != iconSize) {
		err = errors.New("medida")
	}
	if err == nil {
		_, err = png.Decode(bytes.NewReader(data))
	}
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeIconInvalid, nil))
		return
	}
	if err := files.Save(summary.Dir, "", iconFile, bytes.NewReader(data), true); err != nil {
		writeError(w, r, err)
		return
	}
	s.respondInstance(w, r, summary.Name)
}

func (s *Server) handleDeleteIcon(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := files.Remove(summary.Dir, iconFile); err != nil {
		writeError(w, r, err)
		return
	}
	s.respondInstance(w, r, summary.Name)
}
