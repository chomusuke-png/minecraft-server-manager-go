package web

import (
	"net/http"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/world"
)

// handleWorld devuelve los datos del mundo que muestra la consola
func (s *Server) handleWorld(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	info, err := world.Read(summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// con la semilla se encuentran los diamantes y las estructuras
	if !who(r).can(summary.Name, permProperties) {
		info.Seed = ""
	}
	writeJSON(w, http.StatusOK, info)
}
