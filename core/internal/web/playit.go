package web

import (
	"context"
	"net/http"
	"slices"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/playitapi"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/supervisor"
)

const (
	codePlayitNotUsed  = "playit.not_used"
	codePlayitPending  = "playit.pending"
	codePlayitNotFound = "playit.not_found"
	codePlayitNothing  = "playit.nothing_to_fix"
)

const (
	playitTimeout = 45 * time.Second
	// la direccion llega un momento despues de crearlo
	defaultPlayitWait = 15 * time.Second
	playitPoll        = time.Second
)

const (
	// sin el agente vinculado, la direccion se pega a mano
	playitUnset = "unset"
	playitNone  = "none"
	// lleva a un puerto que no es el del servidor
	playitOtherPort = "port"
)

type playitTunnels []playitapi.Tunnel

func serverPort(summary instance.Summary) int {
	if summary.Port != 0 {
		return summary.Port
	}
	return properties.DefaultPort
}

func (a playitTunnels) find(matches func(playitapi.Tunnel) bool) *playitapi.Tunnel {
	var found *playitapi.Tunnel
	for i, tunnel := range a {
		if !matches(tunnel) {
			continue
		}
		if tunnel.State == playitapi.Ready {
			return &a[i]
		}
		if found == nil {
			found = &a[i]
		}
	}
	return found
}

func (a playitTunnels) forServer(summary instance.Summary) *playitapi.Tunnel {
	port := serverPort(summary)
	if summary.Meta != nil && summary.Meta.PlayitTunnel != "" {
		linked := a.find(func(tunnel playitapi.Tunnel) bool { return tunnel.ID == summary.Meta.PlayitTunnel })
		if linked != nil && (linked.LocalPort == port || !usedByAnother(*linked, summary.Name)) {
			return linked
		}
	}
	return a.find(func(tunnel playitapi.Tunnel) bool { return tunnel.Java && tunnel.LocalPort == port })
}

// dos servidores con el mismo puerto comparten tunel: si uno cambia de puerto,
// el tunel se queda con el otro
func usedByAnother(tunnel playitapi.Tunnel, name string) bool {
	summaries, _ := instance.List()
	return slices.ContainsFunc(summaries, func(other instance.Summary) bool {
		return other.Name != name && other.Meta != nil && other.Tunnel() == "playit" && serverPort(other) == tunnel.LocalPort
	})
}

// linkPlayit anota en el servidor cual es su tunel. asi se sabe de quien es
// aunque cambie el puerto, y su direccion queda para el dominio propio
func (s *Server) linkPlayit(summary instance.Summary, tunnel *playitapi.Tunnel) {
	// instalar tambien escribe ese archivo
	if s.jobs.busy(summary.Name) {
		return
	}
	meta, err := instance.LoadMeta(summary.Dir)
	if err != nil {
		if tunnel == nil {
			return
		}
		meta = &instance.InstanceMeta{}
	}
	before := [2]string{meta.PlayitTunnel, meta.TunnelAddress}
	if tunnel == nil {
		if meta.PlayitTunnel == "" {
			return
		}
		meta.PlayitTunnel, meta.TunnelAddress = "", ""
	} else {
		meta.PlayitTunnel = tunnel.ID
		if address, err := instance.CleanTunnelAddress(tunnel.Address); err == nil {
			meta.TunnelAddress = address
		}
	}
	if before == [2]string{meta.PlayitTunnel, meta.TunnelAddress} {
		return
	}
	if err := instance.SaveMeta(summary.Dir, *meta); err != nil {
		logx.Warn("No se pudo anotar el túnel de %s: %v", summary.Name, err)
	}
}

type playitView struct {
	State string `json:"state"`
	// si el agente esta vinculado, aunque este servidor no use Playit
	Managed bool `json:"managed"`
	// si lo que falte se hace en playit.gg, porque desde aca no deja
	WebOnly    bool   `json:"webOnly"`
	Reason     string `json:"reason,omitempty"`
	Address    string `json:"address,omitempty"`
	TunnelPort int    `json:"tunnelPort,omitempty"`
	Port       int    `json:"port"`
}

func newPlayitView(summary instance.Summary, tunnel *playitapi.Tunnel, webOnly bool) playitView {
	view := playitView{State: playitNone, Managed: true, WebOnly: webOnly, Port: serverPort(summary)}
	if tunnel == nil {
		return view
	}
	view.State, view.Reason, view.Address, view.TunnelPort = string(tunnel.State), tunnel.Reason, tunnel.Address, tunnel.LocalPort
	if (tunnel.State == playitapi.Ready || tunnel.State == playitapi.Pending) && tunnel.LocalPort != view.Port {
		view.State = playitOtherPort
	}
	return view
}

func (s *Server) serverTunnel(ctx context.Context, summary instance.Summary) (tunnel *playitapi.Tunnel, webOnly bool, err error) {
	agent, err := s.playit.Agent(ctx)
	if err != nil {
		return nil, false, err
	}
	return playitTunnels(agent.Tunnels).forServer(summary), agent.WebOnly, nil
}

func (s *Server) handlePlayitTunnel(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if !s.playit.Linked() || summary.Tunnel() != "playit" {
		writeJSON(w, http.StatusOK, playitView{State: playitUnset, Managed: s.playit.Linked(), Port: serverPort(summary)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playitTimeout)
	defer cancel()
	tunnel, webOnly, err := s.serverTunnel(ctx, summary)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.linkPlayit(summary, tunnel)
	writeJSON(w, http.StatusOK, newPlayitView(summary, tunnel, webOnly))
}

func (s *Server) playitInstance(r *http.Request) (instance.Summary, error) {
	summary, err := instance.Get(r.PathValue("name"))
	switch {
	case err != nil:
		return summary, err
	case !s.playit.Linked():
		return summary, i18n.NewError(playitapi.CodeUnlinked, nil)
	case summary.Tunnel() != "playit":
		return summary, i18n.NewError(codePlayitNotUsed, nil)
	}
	return summary, nil
}

// ensure crea el tunel que falta, o arregla el que hay: apretar dos veces no
// deja dos
func (s *Server) handleEnsurePlayitTunnel(w http.ResponseWriter, r *http.Request) {
	summary, err := s.playitInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playitTimeout)
	defer cancel()
	s.playitChanging.Lock()
	defer s.playitChanging.Unlock()

	tunnel, webOnly, err := s.serverTunnel(ctx, summary)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if webOnly {
		s.linkPlayit(summary, tunnel)
		writeJSON(w, http.StatusOK, newPlayitView(summary, tunnel, webOnly))
		return
	}
	port, id := serverPort(summary), ""
	if tunnel == nil {
		if id, err = s.playit.CreateJava(ctx, summary.Name, port); err != nil {
			writeError(w, r, err)
			return
		}
	} else if id, err = s.repairPlayit(ctx, *tunnel, port); err != nil {
		writeError(w, r, err)
		return
	}
	tunnel, err = s.waitPlayit(ctx, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.linkPlayit(summary, tunnel)
	writeJSON(w, http.StatusOK, newPlayitView(summary, tunnel, webOnly))
}

func (s *Server) repairPlayit(ctx context.Context, tunnel playitapi.Tunnel, port int) (id string, err error) {
	if tunnel.State == playitapi.Limit || tunnel.State == playitapi.Problem {
		return "", i18n.NewError(codePlayitNothing, nil)
	}
	if tunnel.LocalPort != port {
		if err := s.playit.SetPort(ctx, tunnel, port); err != nil {
			return "", err
		}
	}
	if tunnel.State == playitapi.Disabled {
		if err := s.playit.Enable(ctx, tunnel.ID); err != nil {
			return "", err
		}
	}
	return tunnel.ID, nil
}

// si no llega a tener direccion se devuelve igual, como pendiente
func (s *Server) waitPlayit(ctx context.Context, id string) (*playitapi.Tunnel, error) {
	for deadline := time.Now().Add(s.playitWait); ; {
		agent, err := s.playit.Agent(ctx)
		if err != nil {
			return nil, err
		}
		tunnels := agent.Tunnels
		at := slices.IndexFunc(tunnels, func(tunnel playitapi.Tunnel) bool { return tunnel.ID == id })
		settled := at >= 0 && tunnels[at].State != playitapi.Pending
		if settled || time.Now().After(deadline) {
			if at < 0 {
				return &playitapi.Tunnel{ID: id, State: playitapi.Pending}, nil
			}
			return &tunnels[at], nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(playitPoll):
		}
	}
}

// la voz va por UDP y necesita el suyo. devuelve la direccion para ponerla en la
// configuracion del plugin
func (s *Server) handlePlayitVoice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Port int `json:"port"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.playitInstance(r)
	if err == nil && (body.Port <= 0 || body.Port > 65535) {
		err = i18n.NewError("properties.port_invalid", i18n.Params{"port": body.Port})
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playitTimeout)
	defer cancel()
	s.playitChanging.Lock()
	defer s.playitChanging.Unlock()

	address, err := s.voiceTunnel(ctx, summary, body.Port)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"address": address})
}

func (s *Server) voiceTunnel(ctx context.Context, summary instance.Summary, port int) (address string, err error) {
	agent, err := s.playit.Agent(ctx)
	if err != nil {
		return "", err
	}
	id := ""
	if found := playitTunnels(agent.Tunnels).find(func(tunnel playitapi.Tunnel) bool { return tunnel.UDP && tunnel.LocalPort == port }); found != nil {
		id, err = s.repairPlayit(ctx, *found, port)
	} else if agent.WebOnly {
		return "", i18n.NewError(codePlayitNotFound, i18n.Params{"port": port})
	} else {
		id, err = s.playit.CreateUDP(ctx, summary.Name+" voice", "Minecraft voice chat", port)
	}
	if err != nil {
		return "", err
	}
	tunnel, err := s.waitPlayit(ctx, id)
	switch {
	case err != nil:
		return "", err
	case tunnel.State == playitapi.Limit:
		return "", i18n.NewError(playitapi.CodeLimit, nil)
	case tunnel.State != playitapi.Ready:
		return "", i18n.NewError(codePlayitPending, nil)
	}
	return tunnel.Address, nil
}

type agentTunnel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Port    int    `json:"port"`
	UDP     bool   `json:"udp"`
	Address string `json:"address"`
	Server  string `json:"server,omitempty"`
	Voice   bool   `json:"voice,omitempty"`
}

func (s *Server) handlePlayitTunnels(w http.ResponseWriter, r *http.Request) {
	if !s.playit.Linked() {
		writeError(w, r, i18n.NewError(playitapi.CodeUnlinked, nil))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playitTimeout)
	defer cancel()
	agent, err := s.playit.Agent(ctx)
	if err != nil {
		writeError(w, r, err)
		return
	}
	found := agent.Tunnels
	summaries, err := instance.List()
	if err != nil {
		writeError(w, r, err)
		return
	}
	views := make([]agentTunnel, len(found))
	for i, tunnel := range found {
		views[i] = agentTunnel{ID: tunnel.ID, Name: tunnel.Name, State: string(tunnel.State), Port: tunnel.LocalPort, UDP: tunnel.UDP, Address: tunnel.Address}
	}
	mark := func(tunnel *playitapi.Tunnel, server string, voice bool) {
		if tunnel == nil {
			return
		}
		at := slices.IndexFunc(views, func(view agentTunnel) bool { return view.ID == tunnel.ID })
		views[at].Server, views[at].Voice = server, voice
	}
	for _, summary := range summaries {
		if summary.Tunnel() != "playit" {
			continue
		}
		mark(playitTunnels(found).forServer(summary), summary.Name, false)
		for _, extra := range s.ExtraPorts(summary.Dir) {
			if extra.Protocol == supervisor.UDP {
				mark(playitTunnels(found).find(func(tunnel playitapi.Tunnel) bool { return tunnel.UDP && tunnel.LocalPort == extra.Number }), summary.Name, true)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": views})
}
