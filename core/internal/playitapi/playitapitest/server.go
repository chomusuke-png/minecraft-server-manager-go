// Package playitapitest imita la parte de la API de playit.gg que usa el panel
package playitapitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
)

const (
	Key   = "buena"
	Agent = "agente-1"
)

type Tunnel struct {
	ID, Name, Type, PortType, Agent string
	Port                            int
	Enabled                         bool
	Reasons                         []string
	Extra                           map[string]string
}

type Server struct {
	mu      sync.Mutex
	Tunnels []Tunnel
	// si al agente solo le deja ver lo que usa para funcionar, y se maneja en la web
	WebOnly bool
	// lo que contesta al crear, en vez de hacerlo
	Refuse string
	Calls  []string
}

func (s *Server) Add(tunnel Tunnel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Tunnels = append(s.Tunnels, tunnel)
}

func (s *Server) List() []Tunnel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.Tunnels)
}

func (s *Server) Called(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, call := range s.Calls {
		if call == path {
			count++
		}
	}
	return count
}

func respond(w http.ResponseWriter, status string, data any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "data": data})
}

func refuse(w http.ResponseWriter, kind, message string) {
	w.WriteHeader(http.StatusBadRequest)
	respond(w, "error", map[string]any{"type": kind, "message": message})
}

type fields []struct{ Name, Value string }

func (f fields) port() int {
	for _, each := range f {
		if each.Name == "local_port" {
			port, _ := strconv.Atoi(each.Value)
			return port
		}
	}
	return 0
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls = append(s.Calls, r.URL.Path)
	if r.Header.Get("Authorization") != "Agent-Key "+Key {
		refuse(w, "auth", "InvalidAgentKey")
		return
	}
	var body struct {
		Name     string
		Protocol *struct {
			Type    string
			Details json.RawMessage
		}
		Origin struct {
			Data struct {
				AgentID *string `json:"agent_id"`
				Config  struct{ Fields fields }
			}
		}
		TunnelID  string                  `json:"tunnel_id"`
		NewConfig struct{ Fields fields } `json:"new_config"`
		Enabled   bool
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		refuse(w, "validation", err.Error())
		return
	}
	at := slices.IndexFunc(s.Tunnels, func(t Tunnel) bool { return t.ID == body.TunnelID })
	if s.WebOnly && r.URL.Path != "/v1/agents/rundata" {
		refuse(w, "auth", "AgentNotSelfManaged")
		return
	}
	switch r.URL.Path {
	case "/v1/agents/rundata":
		tunnels, pending := []any{}, []any{}
		for _, tunnel := range s.Tunnels {
			if tunnel.Agent != Agent {
				continue
			}
			if slices.Contains(tunnel.Reasons, "AgentOverLimit") {
				pending = append(pending, map[string]any{"id": tunnel.ID, "name": tunnel.Name, "tunnel_type": tunnel.kind(), "port_type": tunnel.PortType, "status_msg": "account over port limit"})
				continue
			}
			tunnels = append(tunnels, tunnel.run())
		}
		respond(w, "success", map[string]any{"agent_id": Agent, "tunnels": tunnels, "pending": pending, "permissions": map[string]any{"is_self_managed": !s.WebOnly}})
	case "/v1/tunnels/list":
		listed := make([]any, len(s.Tunnels))
		for i, tunnel := range s.Tunnels {
			listed[i] = tunnel.view()
		}
		respond(w, "success", map[string]any{"tunnels": listed})
	case "/v1/tunnels/create":
		asked := body.Protocol
		if asked == nil || body.Origin.Data.AgentID != nil {
			refuse(w, "validation", "missing field")
			return
		}
		if s.Refuse != "" {
			w.WriteHeader(http.StatusBadRequest)
			respond(w, "fail", s.Refuse)
			return
		}
		tunnel := Tunnel{ID: fmt.Sprintf("tunel-%d", len(s.Tunnels)+1), Name: body.Name, PortType: "udp", Agent: Agent, Port: body.Origin.Data.Config.Fields.port(), Enabled: body.Enabled}
		if asked.Type == "tunnel-type" {
			tunnel.PortType = "tcp"
			_ = json.Unmarshal(asked.Details, &tunnel.Type)
		}
		s.Tunnels = append(s.Tunnels, tunnel)
		respond(w, "success", map[string]string{"id": tunnel.ID})
	case "/v1/tunnels/config":
		if at < 0 {
			respond(w, "fail", map[string]string{"error": "TunnelNotFound"})
			return
		}
		s.Tunnels[at].Port, s.Tunnels[at].Extra = body.NewConfig.Fields.port(), map[string]string{}
		for _, each := range body.NewConfig.Fields {
			if each.Name != "local_port" {
				s.Tunnels[at].Extra[each.Name] = each.Value
			}
		}
		respond(w, "success", nil)
	case "/tunnels/enable":
		if at < 0 {
			respond(w, "fail", "TunnelNotFound")
			return
		}
		s.Tunnels[at].Enabled = body.Enabled
		respond(w, "success", nil)
	default:
		refuse(w, "path-not-found", r.URL.Path)
	}
}

func (t Tunnel) config() map[string]any {
	fields := []map[string]string{{"name": "local_port", "value": strconv.Itoa(t.Port)}}
	for name, value := range t.Extra {
		fields = append(fields, map[string]string{"name": name, "value": value})
	}
	return map[string]any{"fields": fields}
}

func (t Tunnel) kind() any {
	if t.Type == "" {
		return nil
	}
	return t.Type
}

func (t Tunnel) host() string {
	if t.Type == "minecraft-java" {
		return t.ID + ".gl.joinmc.link"
	}
	return t.ID + ".gl.at.ply.gg"
}

func (t Tunnel) run() map[string]any {
	address, disabled := t.host(), any(nil)
	if t.Type != "minecraft-java" {
		address += ":41203"
	}
	if !t.Enabled {
		disabled = "Disabled by user"
	}
	return map[string]any{"id": t.ID, "name": t.Name, "display_address": address, "port_type": t.PortType, "tunnel_type": t.kind(), "agent_config": t.config(), "disabled_reason": disabled}
}

func (t Tunnel) view() map[string]any {
	kind, host := t.kind(), t.host()
	return map[string]any{
		"id": t.ID, "name": t.Name, "tunnel_type": kind, "port_type": t.PortType, "port_count": 1,
		"user_enabled": t.Enabled, "offline_reasons": t.Reasons, "port_allocation_requests": []any{},
		"origin":             map[string]any{"type": "agent", "details": map[string]any{"agent_id": t.Agent, "name": "PC " + t.Agent, "config_data": t.config()}},
		"public_allocations": []any{map[string]any{"type": "PortAllocation", "details": map[string]any{"auto_domain": host, "ip": "192.0.2.1", "port": 41203}}},
		"connect_addresses":  []any{map[string]any{"type": "addr4", "value": map[string]any{"address": "192.0.2.1:41203"}}, map[string]any{"type": "auto", "value": map[string]any{"address": host}}},
	}
}
