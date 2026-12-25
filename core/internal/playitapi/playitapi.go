// Package playitapi maneja los tuneles de playit.gg con la clave del agente de
// esta maquina, como sus plugins. arrancar el agente va en playit
package playitapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
)

const (
	CodeFailed   = "playit.failed"
	CodeUnlinked = "playit.unlinked"
	// playit no deja hacerlo con esta clave, solo desde su pagina
	CodeWebOnly     = "playit.web_only"
	CodeLimit       = "playit.limit"
	CodePremium     = "playit.premium"
	CodeUnverified  = "playit.unverified"
	CodeAgentTooOld = "playit.agent_too_old"
)

// se cambia al compilar para probar contra un servidor propio
var defaultAPI = "https://api.playit.gg"

const (
	javaType = "minecraft-java"
	javaPort = 25565
	// las cuentas gratis solo pueden usar esta
	anyRegion = "global"
)

type Client struct {
	API  string
	key  func() string
	http *http.Client
}

func New(key func() string) *Client {
	return &Client{API: defaultAPI, key: key, http: &http.Client{Timeout: 20 * time.Second}}
}

// Linked es si el agente ya esta vinculado a una cuenta
func (c *Client) Linked() bool { return c.key() != "" }

type State string

const (
	Ready    State = "ready"
	Disabled State = "disabled"
	// todavia no tiene direccion
	Pending State = "pending"
	Limit   State = "limit"
	Problem State = "problem"
)

type Tunnel struct {
	ID        string
	Name      string
	Java      bool
	UDP       bool
	State     State
	Reason    string
	LocalPort int
	Address   string

	fields []field
}

type field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type config struct {
	Fields []field `json:"fields"`
}

type listedTunnel struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"tunnel_type"`
	PortType    string            `json:"port_type"`
	UserEnabled bool              `json:"user_enabled"`
	Reasons     []json.RawMessage `json:"offline_reasons"`
	Origin      struct {
		Details struct {
			AgentID string `json:"agent_id"`
			Config  config `json:"config_data"`
		} `json:"details"`
	} `json:"origin"`
	Requests []struct {
		Status json.RawMessage `json:"status"`
	} `json:"port_allocation_requests"`
	Allocations []struct {
		Details struct {
			AutoDomain string `json:"auto_domain"`
			Hostname   string `json:"hostname"`
			Port       int    `json:"port"`
		} `json:"details"`
	} `json:"public_allocations"`
	Addresses []struct {
		Type  string `json:"type"`
		Value struct {
			Address string `json:"address"`
			Domain  string `json:"domain"`
		} `json:"value"`
	} `json:"connect_addresses"`
}

// Agent es lo que playit deja ver del agente de esta maquina
type Agent struct {
	Tunnels []Tunnel
	// los vinculados desde el programa de playit se manejan en su pagina: con su
	// clave se puede mirar, pero no crear ni cambiar
	WebOnly bool
}

// lo que el agente pide para funcionar: a esto siempre tiene permiso
type runData struct {
	AgentID string `json:"agent_id"`
	Tunnels []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Address  string `json:"display_address"`
		PortType string `json:"port_type"`
		Type     string `json:"tunnel_type"`
		Config   config `json:"agent_config"`
		Disabled string `json:"disabled_reason"`
	} `json:"tunnels"`
	Pending []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		PortType string `json:"port_type"`
		Type     string `json:"tunnel_type"`
		Status   string `json:"status_msg"`
	} `json:"pending"`
	Permissions struct {
		SelfManaged bool `json:"is_self_managed"`
	} `json:"permissions"`
}

// Agent trae solo sus tuneles, no los de toda la cuenta
func (c *Client) Agent(ctx context.Context) (Agent, error) {
	var run runData
	if err := c.call(ctx, "/v1/agents/rundata", struct{}{}, &run); err != nil {
		return Agent{}, translate(err)
	}
	tunnels, webOnly := run.tunnels(), !run.Permissions.SelfManaged

	// esta trae mas detalle, pero puede no estar permitida para el agente
	var answer struct {
		Tunnels []listedTunnel `json:"tunnels"`
	}
	err := c.call(ctx, "/v1/tunnels/list", struct{}{}, &answer)
	var refused *refusal
	if errors.As(err, &refused) && refused.kind == "auth" {
		return Agent{tunnels, webOnly}, nil
	}
	if err != nil {
		return Agent{}, translate(err)
	}
	for _, listed := range answer.Tunnels {
		if listed.Origin.Details.AgentID != run.AgentID {
			continue
		}
		tunnel := listed.tunnel()
		at := slices.IndexFunc(tunnels, func(known Tunnel) bool { return known.ID == tunnel.ID })
		if at < 0 {
			tunnels = append(tunnels, tunnel)
			continue
		}
		if shown := tunnels[at].Address; shown != "" {
			tunnel.Address = shown
			if tunnel.State == Pending {
				tunnel.State = Ready
			}
		}
		tunnels[at] = tunnel
	}
	return Agent{tunnels, webOnly}, nil
}

func (r runData) tunnels() []Tunnel {
	tunnels := []Tunnel{}
	for _, each := range r.Tunnels {
		listed := listedTunnel{ID: each.ID, Name: each.Name, Type: each.Type, PortType: each.PortType, UserEnabled: true}
		listed.Origin.Details.Config = each.Config
		tunnel := listed.tunnel()
		tunnel.Address, tunnel.State = each.Address, Ready
		switch {
		case strings.Contains(strings.ToLower(each.Disabled), "user"):
			tunnel.State = Disabled
		case each.Disabled != "":
			tunnel.State, tunnel.Reason = Problem, each.Disabled
		case each.Address == "":
			tunnel.State = Pending
		}
		tunnels = append(tunnels, tunnel)
	}
	for _, each := range r.Pending {
		tunnel := listedTunnel{ID: each.ID, Name: each.Name, Type: each.Type, PortType: each.PortType, UserEnabled: true}.tunnel()
		// de estos no dice a que puerto van
		tunnel.LocalPort, tunnel.State = 0, Pending
		if strings.Contains(strings.ToLower(each.Status), "limit") {
			tunnel.State = Limit
		}
		tunnels = append(tunnels, tunnel)
	}
	return tunnels
}

func (l listedTunnel) tunnel() Tunnel {
	tunnel := Tunnel{
		ID: l.ID, Name: l.Name, Java: l.Type == javaType,
		UDP:     l.Type != javaType && (l.PortType == "udp" || l.PortType == "both"),
		Address: l.address(), fields: l.Origin.Details.Config.Fields,
	}
	for _, each := range tunnel.fields {
		if each.Name == "local_port" {
			tunnel.LocalPort, _ = strconv.Atoi(each.Value)
		}
	}
	if tunnel.LocalPort == 0 && tunnel.Java {
		tunnel.LocalPort = javaPort
	}
	tunnel.State, tunnel.Reason = l.state(tunnel.Address)
	return tunnel
}

func (l listedTunnel) state(address string) (State, string) {
	if !l.UserEnabled {
		return Disabled, ""
	}
	for _, request := range l.Requests {
		if strings.Contains(string(request.Status), "AccountPortLimitReached") {
			return Limit, ""
		}
	}
	for _, raw := range l.Reasons {
		switch reason := strings.Trim(string(raw), `"`); reason {
		case "TunnelDisabled", "TunnelDisabledByUser":
			return Disabled, ""
		case "AgentOverLimit":
			return Limit, ""
		case "PublicAllocationPending", "PublicAllocationMissing":
			return Pending, ""
		default:
			return Problem, reason
		}
	}
	if address == "" {
		return Pending, ""
	}
	return Ready, ""
}

// un dominio propio va antes que el nombre que da playit
func (l listedTunnel) address() string {
	port := 0
	fallback := ""
	for _, allocation := range l.Allocations {
		if port = allocation.Details.Port; port != 0 {
			fallback = allocation.Details.AutoDomain
			break
		}
		if fallback == "" {
			fallback = allocation.Details.Hostname
		}
	}
	found := ""
	for _, each := range l.Addresses {
		if each.Type == "domain" {
			if found = each.Value.Domain; found == "" {
				found = each.Value.Address
			}
			break
		}
		if each.Type == "auto" && found == "" {
			found = each.Value.Address
		}
	}
	if found == "" {
		found = fallback
	}
	// Minecraft Java encuentra solo el puerto; los demas lo necesitan
	if found != "" && l.Type != javaType && port != 0 {
		if _, _, err := net.SplitHostPort(found); err != nil {
			found = net.JoinHostPort(found, strconv.Itoa(port))
		}
	}
	return found
}

func localTo(port int) config {
	return config{Fields: []field{{"local_ip", "127.0.0.1"}, {"local_port", strconv.Itoa(port)}}}
}

type tagged struct {
	Type    string `json:"type"`
	Details any    `json:"details"`
}

type origin struct {
	Type string `json:"type"`
	Data struct {
		// null es el agente que lo pide
		AgentID *string `json:"agent_id"`
		Config  config  `json:"config"`
	} `json:"data"`
}

type rawPorts struct {
	PortType    string `json:"port_type"`
	PortCount   int    `json:"port_count"`
	Description string `json:"software_description"`
}

type region struct {
	Region string `json:"region"`
	Port   *int   `json:"port"`
}

type createRequest struct {
	Name     string `json:"name"`
	Protocol tagged `json:"protocol"`
	Origin   origin `json:"origin"`
	Endpoint tagged `json:"endpoint"`
	Enabled  bool   `json:"enabled"`
}

func (c *Client) CreateJava(ctx context.Context, name string, port int) (id string, err error) {
	return c.create(ctx, name, port, tagged{"tunnel-type", javaType})
}

func (c *Client) CreateUDP(ctx context.Context, name, description string, port int) (id string, err error) {
	return c.create(ctx, name, port, tagged{"raw-ports", rawPorts{"udp", 1, description}})
}

func (c *Client) create(ctx context.Context, name string, port int, protocol tagged) (string, error) {
	from := origin{Type: "agent"}
	from.Data.Config = localTo(port)
	where := tagged{"region", region{Region: anyRegion}}
	var created struct {
		ID string `json:"id"`
	}
	err := c.call(ctx, "/v1/tunnels/create", createRequest{cleanName(name), protocol, from, where, true}, &created)
	if err != nil {
		return "", translate(err)
	}
	return created.ID, nil
}

const maxName = 64

// playit solo acepta ASCII, con tres caracteres como minimo
func cleanName(name string) string {
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, name))
	if len(cleaned) < 3 {
		cleaned = "server-" + cleaned
	}
	return strings.TrimSpace(cleaned[:min(len(cleaned), maxName)])
}

// SetPort conserva lo demas que tenga configurado: el pedido reemplaza todo
func (c *Client) SetPort(ctx context.Context, tunnel Tunnel, port int) error {
	fields := slices.DeleteFunc(slices.Clone(tunnel.fields), func(each field) bool { return each.Name == "local_port" })
	body := struct {
		ID     string  `json:"tunnel_id"`
		Agent  *string `json:"new_agent_id"`
		Config config  `json:"new_config"`
	}{ID: tunnel.ID, Config: config{Fields: append(fields, field{"local_port", strconv.Itoa(port)})}}
	return translate(c.call(ctx, "/v1/tunnels/config", body, nil))
}

func (c *Client) Enable(ctx context.Context, id string) error {
	return translate(c.call(ctx, "/tunnels/enable", map[string]any{"tunnel_id": id, "enabled": true}, nil))
}

// refusal es lo que contesta playit cuando no hace lo pedido. kind va vacio si
// es un motivo propio de ese pedido
type refusal struct{ kind, reason string }

func (r *refusal) Error() string { return strings.TrimSpace(r.kind + " " + r.reason) }

func translate(err error) error {
	var refused *refusal
	if !errors.As(err, &refused) {
		return err
	}
	switch refused.reason {
	case "AccountTunnelLimitReached", "AccountUnassignedTunnelLimitReached", "AccountPortLimitReached":
		return i18n.NewError(CodeLimit, nil)
	case "RequiresPlayitPremium", "RegionRequiresPlayitPremium", "PublicPortRequiresPlayitPremium":
		return i18n.NewError(CodePremium, nil)
	case "RequiresVerifiedAccount", "EmailMustBeVerified", "GuestAccountNotAllowed":
		return i18n.NewError(CodeUnverified, nil)
	case "AgentVersionTooOld", "AgentVersionUnknown":
		return i18n.NewError(CodeAgentTooOld, nil)
	case "InvalidAgentKey", "NoLongerValid", "AgentNotFound", "AuthRequired":
		return i18n.NewError(CodeUnlinked, nil)
	}
	// lo demas de auth es que la clave sirve, pero no para eso
	if refused.kind == "auth" || refused.reason == "EndpointNotAllowedForLinkedAgent" {
		return i18n.NewError(CodeWebOnly, nil)
	}
	return failed(refused)
}

func failed(err error) error {
	return i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
}

func (c *Client) call(ctx context.Context, path string, body, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.API+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Agent-Key "+c.key())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "minecraft-server-manager")
	response, err := c.http.Do(request)
	if err != nil {
		return failed(err)
	}
	defer response.Body.Close()
	var answer struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	// los errores traen el mismo formato con otro estado: manda lo que diga adentro
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&answer); err != nil || answer.Status == "" {
		return failed(i18n.Errorf("la API respondió con estado %d", response.StatusCode))
	}
	switch answer.Status {
	case "success":
		if result == nil {
			return nil
		}
		if err := json.Unmarshal(answer.Data, result); err != nil {
			return failed(err)
		}
		return nil
	case "fail":
		return &refusal{reason: reasonOf(answer.Data)}
	}
	var problem struct {
		Type    string          `json:"type"`
		Message json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(answer.Data, &problem); err != nil {
		return failed(i18n.Errorf("la API respondió con estado %d", response.StatusCode))
	}
	return &refusal{kind: problem.Type, reason: reasonOf(problem.Message)}
}

const maxReason = 200

// casi siempre es una palabra, o un objeto con esa palabra en error
func reasonOf(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	var detailed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &detailed) == nil && detailed.Error != "" {
		return detailed.Error
	}
	return string(data[:min(len(data), maxReason)])
}
