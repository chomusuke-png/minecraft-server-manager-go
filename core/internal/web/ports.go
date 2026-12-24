package web

import (
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
)

// de donde salen los puertos al azar: arriba de los conocidos y abajo de los que
// el sistema reparte solo
const (
	randomPortFrom = 20000
	randomPortTo   = 32767
	randomPortTry  = 50
)

const portDialTimeout = 250 * time.Millisecond

// portBusy dice si algun programa de este equipo atiende en ese puerto. se prueba
// entrando, porque abrirlo haria saltar el aviso del firewall de Windows
func portBusy(port int) bool {
	answers := make(chan bool, 2)
	for _, host := range []string{"127.0.0.1", "::1"} {
		go func() {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), portDialTimeout)
			if err == nil {
				conn.Close()
			}
			answers <- err == nil
		}()
	}
	return <-answers || <-answers
}

const (
	portUsedByInstance = "instance"
	portUsedByProgram  = "program"
)

type portView struct {
	Port int `json:"port"`
	// quien lo usa, vacio si esta libre
	UsedBy string `json:"usedBy,omitempty"`
	// si es una instancia, cual. vacio si quien pregunta no la puede ver
	Instance string `json:"instance,omitempty"`
}

// handlePort dice si el puerto de ?port= esta libre para una instancia. sin el
// parametro, elige uno libre al azar. en el asistente la instancia puede no
// existir todavia
func (s *Server) handlePort(w http.ResponseWriter, r *http.Request) {
	self := r.PathValue("name")
	if self == "" {
		self = r.URL.Query().Get("instance")
	}
	summaries, err := instance.List()
	if err != nil {
		writeError(w, r, err)
		return
	}

	wanted := r.URL.Query().Get("port")
	if wanted == "" {
		for range randomPortTry {
			port := randomPortFrom + rand.IntN(randomPortTo-randomPortFrom+1)
			if view := s.portUse(port, self, summaries); view.UsedBy == "" {
				writeJSON(w, http.StatusOK, view)
				return
			}
		}
		writeError(w, r, errors.New("no hay un puerto libre"))
		return
	}
	port, err := strconv.Atoi(wanted)
	if err != nil || port <= 0 || port > 65535 {
		writeError(w, r, i18n.NewError("properties.port_invalid", i18n.Params{"port": wanted}))
		return
	}
	view := s.portUse(port, self, summaries)
	if !who(r).can(view.Instance, permView) {
		view.Instance = ""
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) portUse(port int, self string, summaries []instance.Summary) portView {
	view := portView{Port: port}
	own := false
	for _, summary := range summaries {
		if summary.Port != port {
			continue
		}
		if strings.EqualFold(summary.Name, self) {
			own = isActive(s.servers.Status(summary.Name).State)
			continue
		}
		view.UsedBy, view.Instance = portUsedByInstance, summary.Name
		return view
	}
	// si esta encendida, la que atiende ahi es ella misma
	if !own && s.ops.portBusy(port) {
		view.UsedBy = portUsedByProgram
	}
	return view
}
