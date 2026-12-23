package web

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/properties"
)

const (
	codePlayerInvalid       = "player.name_invalid"
	codePlayerActionInvalid = "player.action_invalid"
	codePlayerReasonInvalid = "player.reason_invalid"
	codePlayerNoHead        = "player.no_head"
)

// playerNamePattern acepta los nombres de Java (3 a 16 letras, numeros y _) y
// los de Bedrock que entran por Floodgate, que llevan un prefijo como "." o
// "*". se valida para que el nombre no pueda colar otro comando
var playerNamePattern = regexp.MustCompile(`^[.*]?[A-Za-z0-9_]{1,16}$`)

const maxReasonLength = 200

// playerCommands son las acciones rapidas de la pestaña Jugadores. las que
// aceptan motivo lo llevan al final, como en la consola del servidor
var playerCommands = map[string]struct {
	command    string
	withReason bool
}{
	"kick":             {"kick", true},
	"ban":              {"ban", true},
	"pardon":           {"pardon", false},
	"op":               {"op", false},
	"deop":             {"deop", false},
	"whitelist-add":    {"whitelist add", false},
	"whitelist-remove": {"whitelist remove", false},
}

// listedPlayer es una entrada de ops.json, banned-players.json o
// whitelist.json. los tres archivos comparten name, y cada uno suma lo suyo
type listedPlayer struct {
	Name   string `json:"name"`
	Level  int    `json:"level,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type playersView struct {
	Online           []string       `json:"online"`
	Ops              []listedPlayer `json:"ops"`
	Banned           []listedPlayer `json:"banned"`
	Whitelist        []listedPlayer `json:"whitelist"`
	WhitelistEnabled bool           `json:"whitelistEnabled"`
}

// readPlayerList lee una de las listas que escribe el servidor. si todavia no
// existe, porque el servidor nunca arranco, la lista esta vacia
func readPlayerList(dir, file string) ([]listedPlayer, error) {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return []listedPlayer{}, nil
	}
	if err != nil {
		return nil, err
	}
	list := []listedPlayer{}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return list, nil
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Server) handleListPlayers(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	view := playersView{Online: s.servers.Status(summary.Name).Players}
	if view.Online == nil {
		view.Online = []string{}
	}
	lists := []struct {
		file   string
		target *[]listedPlayer
	}{
		{"ops.json", &view.Ops},
		{"banned-players.json", &view.Banned},
		{"whitelist.json", &view.Whitelist},
	}
	for _, list := range lists {
		players, err := readPlayerList(summary.Dir, list.file)
		if err != nil {
			writeError(w, r, err)
			return
		}
		*list.target = players
	}
	if value, ok := properties.Value(summary.Dir, "white-list"); ok {
		view.WhitelistEnabled = strings.TrimSpace(value) == "true"
	}
	writeJSON(w, http.StatusOK, view)
}

// handlePlayerHead da la cabeza de un jugador, sacada de su skin. la pide el
// panel y no el navegador, para que Mojang no vea quien lo usa
func (s *Server) handlePlayerHead(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	head, err := s.ops.playerHead(summary.Dir, r.PathValue("player"))
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codePlayerNoHead, nil))
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(head)
}

// handlePlayerAction manda a la consola del servidor el comando de una accion
// rapida. necesita el servidor corriendo, igual que escribirlo a mano
func (s *Server) handlePlayerAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(w, r, &body); err != nil {
			writeError(w, r, err)
			return
		}
	}

	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	// op y deop equivalen a mandar comandos: con op se tiene la consola del juego
	action := r.PathValue("action")
	if (action == "op" || action == "deop") && !who(r).can(summary.Name, permConsoleSend) {
		writeError(w, r, i18n.NewError(codeForbidden, nil))
		return
	}
	command, err := playerCommand(action, r.PathValue("player"), body.Reason)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.servers.Send(summary.Name, command); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// playerCommand arma el comando de una accion, separado del handler para
// probar la validacion sin servidor
func playerCommand(action, player, reason string) (string, error) {
	spec, ok := playerCommands[action]
	if !ok {
		return "", i18n.NewError(codePlayerActionInvalid, i18n.Params{"action": action})
	}
	if !playerNamePattern.MatchString(player) {
		return "", i18n.NewError(codePlayerInvalid, i18n.Params{"name": player})
	}

	command := spec.command + " " + player
	reason = strings.TrimSpace(reason)
	if reason == "" || !spec.withReason {
		return command, nil
	}
	if len([]rune(reason)) > maxReasonLength || strings.ContainsAny(reason, "\r\n") {
		return "", i18n.NewError(codePlayerReasonInvalid, i18n.Params{"max": maxReasonLength})
	}
	return command + " " + reason, nil
}
