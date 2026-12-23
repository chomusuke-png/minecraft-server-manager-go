package web

import (
	"net/http"
	"slices"

	"minecraft-manager/internal/downloader"
)

// handleListTextures dice que bloques se pueden poner de fondo y si ya estan
// descargados
func (s *Server) handleListTextures(w http.ResponseWriter, r *http.Request) {
	installed := !slices.ContainsFunc(downloader.BlockTextures, func(block string) bool {
		return !fileExists(downloader.TexturePath(s.texturesDir, block))
	})
	// quien las bajo con una version anterior no tiene el fuego
	fire := fileExists(downloader.TexturePath(s.texturesDir, downloader.FireTexture))
	writeJSON(w, http.StatusOK, map[string]any{"installed": installed, "fire": fire, "blocks": downloader.BlockTextures})
}

// handleGetTexture es publica porque el fondo tambien se ve al iniciar sesion.
// solo sirve los bloques de la lista y el fuego: el nombre nunca llega a ser una ruta
func (s *Server) handleGetTexture(w http.ResponseWriter, r *http.Request) {
	block := r.PathValue("block")
	if block != downloader.FireTexture && !slices.Contains(downloader.BlockTextures, block) {
		http.NotFound(w, r)
		return
	}
	path := downloader.TexturePath(s.texturesDir, block)
	if !fileExists(path) {
		http.NotFound(w, r)
		return
	}
	// se guarda en el navegador para que el fondo no parpadee al recargar
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Type", "image/png")
	http.ServeFile(w, r, path)
}
