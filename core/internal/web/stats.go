package web

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"time"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/world"
)

const codePlayerNoStats = "player.no_stats"

const (
	// cuantos nombres se preguntan a Mojang por vez, que limita las consultas
	maxNameLookups = 20
	// lo que tarde mas se vera la proxima vez, porque queda guardado
	nameLookupWait = 3 * time.Second
)

// handleListStats lista a todos los que entraron alguna vez al mundo
func (s *Server) handleListStats(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	players, err := world.Players(summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// los que mas jugaron primero, tambien para preguntar sus nombres
	slices.SortFunc(players, func(a, b world.Player) int {
		return cmp.Or(cmp.Compare(b.PlayTime, a.PlayTime), cmp.Compare(a.ID, b.ID))
	})
	s.nameUnknown(players)
	writeJSON(w, http.StatusOK, map[string]any{"players": players})
}

func (s *Server) handleGetStats(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	stats, err := world.StatsOf(summary.Dir, r.PathValue("player"))
	if errors.Is(err, world.ErrUnknownPlayer) {
		writeError(w, r, i18n.NewError(codePlayerNoStats, nil))
		return
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	one := []world.Player{stats.Player}
	s.nameUnknown(one)
	stats.Player = one[0]

	names := s.ops.gameNames(languageOf(r))
	for group, counts := range stats.Top {
		kinds := []string{"item", "block"}
		switch group {
		case "mined":
			kinds = []string{"block"}
		case "killed", "killed_by":
			kinds = []string{"entity"}
		}
		for i := range counts {
			counts[i].Name = downloader.GameName(names, counts[i].ID, kinds...)
		}
	}
	writeJSON(w, http.StatusOK, stats)
}

// nameUnknown le pregunta a Mojang los nombres que el servidor ya no recuerda.
// solo sirve para cuentas de Java, que tienen un UUID de version 4
func (s *Server) nameUnknown(players []world.Player) {
	type answer struct {
		index int
		name  string
	}
	answers := make(chan answer, maxNameLookups)
	pending := 0
	for i, player := range players {
		if player.Name != "" || player.ID[14] != '4' {
			continue
		}
		if pending == maxNameLookups {
			break
		}
		pending++
		go func() {
			name, _ := s.ops.playerName(player.ID)
			answers <- answer{i, name}
		}()
	}
	timeout := time.After(nameLookupWait)
	for ; pending > 0; pending-- {
		select {
		case found := <-answers:
			players[found.index].Name = found.name
		case <-timeout:
			return
		}
	}
}
