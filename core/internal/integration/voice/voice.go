// Package voice es lo que tienen en comun los plugins de chat de voz: todos
// escuchan en un puerto UDP aparte del de Minecraft
package voice

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/supervisor"
)

type Plugin struct {
	ID     string
	Finder integration.Finder
	// donde la deja como plugin y como mod
	Files []string
	// el puerto que dice su configuracion, o 0 si usa el de Minecraft. vacia
	// todavia no la creo
	Port func(config string) int
	// como empieza lo que dice al arrancar
	Started, Failed string

	mu    sync.Mutex
	saved map[string]time.Time
}

var (
	Simple = &Plugin{
		ID:      "voicechat",
		Finder:  integration.Finder{Plugin: "voicechat", Mod: "voicechat"},
		Files:   []string{"plugins/voicechat/voicechat-server.properties", "config/voicechat/voicechat-server.properties"},
		Port:    simplePort,
		Started: "Voice chat server started at port",
		Failed:  "Failed to run voice chat at UDP port",
	}
	Plasmo = &Plugin{
		ID:      "plasmovoice",
		Finder:  integration.Finder{Plugin: "plasmovoice", Mod: "plasmovoice"},
		Files:   []string{"plugins/PlasmoVoice/config.toml", "config/plasmovoice/config.toml"},
		Port:    plasmoPort,
		Started: "NioDatagramChannel UDP server is started on",
		Failed:  "Failed to start the udp server",
	}
	all = []*Plugin{Simple, Plasmo}
)

const firstPort = 24454

func (p *Plugin) config(instanceDir string) (path, content string) {
	for _, file := range p.Files {
		path := filepath.Join(instanceDir, filepath.FromSlash(file))
		if data, err := os.ReadFile(path); err == nil {
			return path, string(data)
		}
	}
	return "", ""
}

func gamePort(instanceDir string) int {
	if port, ok := properties.ReadPort(instanceDir); ok {
		return port
	}
	return properties.DefaultPort
}

func (p *Plugin) UDPPort(instanceDir string) (port int, own bool) {
	_, content := p.config(instanceDir)
	if port = p.Port(content); port > 0 {
		return port, true
	}
	return gamePort(instanceDir), false
}

// Ports es el de la voz, que hay que abrir ademas del de Minecraft
func (p *Plugin) Ports(instanceDir string) []supervisor.Port {
	port, _ := p.UDPPort(instanceDir)
	return []supervisor.Port{{Number: port, Protocol: supervisor.UDP}}
}

type State struct {
	Running bool `json:"running"`
	// la crea al iniciar el servidor por primera vez con el plugin
	Configured bool `json:"configured"`
	// "ok" o "failed". vacio si no se sabe, porque la consola guarda solo lo
	// ultimo
	Voice string `json:"voice,omitempty"`
	Port  int    `json:"port"`
	// si es uno distinto al de Minecraft
	OwnPort bool   `json:"ownPort"`
	Address string `json:"address"`
	// otro servidor con el mismo puerto, y uno que no usa ninguno
	Clash    string `json:"clash,omitempty"`
	FreePort int    `json:"freePort,omitempty"`
	// se guardo algo que el servidor encendido todavia no usa
	Pending bool `json:"pending"`
}

func (p *Plugin) State(target integration.Target) (state State, content string) {
	path, content := p.config(target.Dir)
	status := target.Servers.Status(target.Name)
	state = State{Running: status.State == supervisor.StateRunning, Configured: path != ""}
	state.Port, state.OwnPort = p.UDPPort(target.Dir)
	state.Clash, state.FreePort = p.clash(target, state.Port)
	if state.Running {
		state.Voice = p.voice(target.Servers.Logs(target.Name, 0), status.StartedAt)
		p.mu.Lock()
		state.Pending = p.saved[target.Dir].After(status.StartedAt)
		p.mu.Unlock()
	}
	return state, content
}

func (p *Plugin) voice(lines []supervisor.Line, since time.Time) string {
	said := ""
	for _, line := range lines {
		if line.Time.Before(since) {
			continue
		}
		switch text := integration.Message(line.Text); {
		case strings.HasPrefix(text, p.Started):
			said = "ok"
		case strings.HasPrefix(text, p.Failed):
			said = "failed"
		}
	}
	return said
}

func (p *Plugin) clash(target integration.Target, port int) (name string, free int) {
	used := map[int]string{}
	summaries, _ := instance.List()
	for _, summary := range summaries {
		for _, plugin := range all {
			if summary.Name == target.Name && plugin == p || plugin.Finder.Find(summary.Dir).Jar == "" {
				continue
			}
			taken, _ := plugin.UDPPort(summary.Dir)
			used[taken] = summary.Name
		}
	}
	if used[port] == "" {
		return "", 0
	}
	for free = firstPort; used[free] != "" || free == port; free++ {
	}
	return used[port], free
}

// Save cambia solo lo que hace falta, para no perder los comentarios que
// explican cada opcion
func (p *Plugin) Save(instanceDir string, change func(content string) (string, error)) error {
	path, content := p.config(instanceDir)
	if path == "" {
		return os.ErrNotExist
	}
	changed, err := change(content)
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, []byte(changed), 0644); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func (p *Plugin) MarkSaved(instanceDir string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.saved == nil {
		p.saved = map[string]time.Time{}
	}
	p.saved[instanceDir] = time.Now()
}

var hostName = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// SplitAddress acepta un nombre o una IPv4, con puerto o sin el
func SplitAddress(address string) (host string, port int, ok bool) {
	host = strings.ToLower(strings.TrimSpace(address))
	if name, text, err := net.SplitHostPort(host); err == nil {
		number, err := strconv.Atoi(text)
		if err != nil || !ValidPort(number) {
			return "", 0, false
		}
		host, port = name, number
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return host, port, ip.Is4()
	}
	return host, port, len(host) <= 253 && hostName.MatchString(host)
}

func ValidPort(port int) bool { return port > 0 && port <= 65535 }

const maxDistance = 1000

func ValidDistance(blocks int) bool { return blocks > 0 && blocks <= maxDistance }
