// se le mandan comandos por la consola y se lee lo que contesta ahi, en ingles
// salvo que le hayan cambiado el idioma
package plasmovoice

import (
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/integration/voice"
	"minecraft-manager/internal/supervisor"
)

const id = "plasmovoice"

//go:embed locales/*.json
var texts embed.FS

func init() { i18n.Register(id, texts) }

const (
	CodeInvalid      = "plasmovoice.invalid"
	CodeNeverStarted = "plasmovoice.never_started"
	CodeConfigFailed = "plasmovoice.config_failed"
	CodeNoAnswer     = "plasmovoice.no_answer"
	CodeNoPlayer     = "plasmovoice.no_player"
)

type PlasmoVoice struct {
	answerTimeout time.Duration
	// la lista no dice cuando termina: se espera a que deje de llegar
	quiet time.Duration
	// de a un comando por vez, para no confundir las respuestas
	mu sync.Mutex
}

func New() *PlasmoVoice {
	return &PlasmoVoice{answerTimeout: 5 * time.Second, quiet: 300 * time.Millisecond}
}

func (*PlasmoVoice) ID() string { return id }

func (*PlasmoVoice) Errors() map[string]int {
	return map[string]int{
		CodeInvalid:      http.StatusBadRequest,
		CodeNeverStarted: http.StatusConflict,
		CodeConfigFailed: http.StatusInternalServerError,
		CodeNoAnswer:     http.StatusBadGateway,
		CodeNoPlayer:     http.StatusNotFound,
	}
}

func (*PlasmoVoice) Jar(instanceDir string) string { return voice.Plasmo.Finder.Find(instanceDir).Jar }

func (*PlasmoVoice) Ports(instanceDir string) []supervisor.Port {
	return voice.Plasmo.Ports(instanceDir)
}

func (*PlasmoVoice) Watch(string, string) *integration.Alert { return nil }

type Settings struct {
	Distances []int `json:"distances"`
	Default   int   `json:"default"`
	Required  bool  `json:"required"`
}

type State struct {
	voice.State
	Settings Settings `json:"settings"`
}

func (*PlasmoVoice) State(target integration.Target) (any, error) {
	return read(target)
}

const anyAddress = "0.0.0.0"

func read(target integration.Target) (State, error) {
	common, content := voice.Plasmo.State(target)
	config, err := voice.ReadPlasmo(content)
	if err != nil {
		return State{}, i18n.Wrap(err, CodeConfigFailed, i18n.Params{"error": err})
	}
	if public := config.Host.Public; public.IP != "" && public.IP != anyAddress {
		common.Address = public.IP
		if public.Port != 0 {
			common.Address += ":" + strconv.Itoa(public.Port)
		}
	}
	proximity := config.Voice.Proximity
	if len(proximity.Distances) == 0 {
		proximity.Distances, proximity.Default = []int{8, 16, 32}, 16
	}
	return State{State: common, Settings: Settings{Distances: proximity.Distances, Default: proximity.Default, Required: config.Voice.Required}}, nil
}

// el nombre va adentro de un comando
var playerName = regexp.MustCompile(`^[.*]?[A-Za-z0-9_]{1,16}$`)

var durations = []string{"15m", "1h", "1d", "permanent"}

type input struct {
	Port     int      `json:"port"`
	SamePort bool     `json:"samePort"`
	Address  string   `json:"address"`
	Settings Settings `json:"settings"`
	Player   string   `json:"player"`
	Duration string   `json:"duration"`
}

func (p *PlasmoVoice) Run(target integration.Target, action string, raw json.RawMessage) (any, error) {
	var body input
	if raw != nil && json.Unmarshal(raw, &body) != nil {
		return nil, i18n.NewError(CodeInvalid, nil)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch action {
	case "save":
		return p.save(target, body)
	case "players":
		return p.players(target)
	case "mute", "unmute":
		if !playerName.MatchString(body.Player) || action == "mute" && !slices.Contains(durations, body.Duration) {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
		if err := p.setMuted(target, action, body); err != nil {
			return nil, err
		}
		return p.players(target)
	}
	return nil, i18n.NewError(CodeInvalid, nil)
}

func (p *PlasmoVoice) save(target integration.Target, body input) (any, error) {
	wanted := body.Settings
	port := body.Port
	if body.SamePort {
		port = 0
	} else if !voice.ValidPort(port) {
		return nil, i18n.NewError(CodeInvalid, nil)
	}
	if len(wanted.Distances) == 0 || len(wanted.Distances) > 10 || !slices.Contains(wanted.Distances, wanted.Default) ||
		slices.ContainsFunc(wanted.Distances, func(blocks int) bool { return !voice.ValidDistance(blocks) }) {
		return nil, i18n.NewError(CodeInvalid, nil)
	}
	distances := slices.Clone(wanted.Distances)
	slices.Sort(distances)
	list := make([]string, 0, len(distances))
	for _, blocks := range slices.Compact(distances) {
		list = append(list, strconv.Itoa(blocks))
	}
	// asi usa la misma a la que entran los jugadores
	host, publicPort := anyAddress, 0
	if body.Address != "" {
		var ok bool
		if host, publicPort, ok = voice.SplitAddress(body.Address); !ok {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
	}

	err := voice.Plasmo.Save(target.Dir, func(content string) (string, error) {
		before, err := voice.ReadPlasmo(content)
		if err != nil {
			return "", err
		}
		content = voice.SetTOML(content, "host", "port", strconv.Itoa(port))
		if body.Address != "" || before.Host.Public.IP != "" {
			content = voice.SetTOML(content, "host.public", "ip", strconv.Quote(host))
			content = voice.SetTOML(content, "host.public", "port", strconv.Itoa(publicPort))
		}
		content = voice.SetTOML(content, "voice", "client_mod_required", strconv.FormatBool(wanted.Required))
		content = voice.SetTOML(content, "voice.proximity", "distances", "["+strings.Join(list, ", ")+"]")
		content = voice.SetTOML(content, "voice.proximity", "default_distance", strconv.Itoa(wanted.Default))
		_, err = voice.ReadPlasmo(content)
		return content, err
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, i18n.NewError(CodeNeverStarted, nil)
	}
	if err != nil {
		return nil, i18n.Wrap(err, CodeConfigFailed, i18n.Params{"error": err})
	}
	if target.Servers.Status(target.Name).State == supervisor.StateRunning {
		if err := p.ask(target, "vreload", func(text string) bool { return strings.HasPrefix(text, "Config reloaded") }); err != nil {
			voice.Plasmo.MarkSaved(target.Dir)
			return nil, err
		}
	}
	return read(target)
}

type Mute struct {
	Player string `json:"player"`
	// vacio si no vence
	Until string `json:"until,omitempty"`
}

type Players struct {
	// los conectados que tienen el mod
	Voice []string `json:"voice"`
	Muted []Mute   `json:"muted"`
}

var (
	listLine = regexp.MustCompile(`^Clients \(\d+/\d+\): (.*)$`)
	muteLine = regexp.MustCompile(`^([.*]?[A-Za-z0-9_]{1,16})(?: muted by .+?)?, expires: (.+?)\. Reason: `)
)

func (p *PlasmoVoice) players(target integration.Target) (any, error) {
	found := Players{Voice: []string{}, Muted: []Mute{}}
	err := p.ask(target, "vlist", func(text string) bool {
		match := listLine.FindStringSubmatch(text)
		if match == nil {
			return false
		}
		for _, name := range strings.Split(match[1], ", ") {
			if playerName.MatchString(name) {
				found.Voice = append(found.Voice, name)
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	last := integration.LastSeq(target)
	if err := target.Servers.Send(target.Name, "vmutelist"); err != nil {
		return nil, err
	}
	listed := false
	deadline := time.Now().Add(p.answerTimeout)
	for time.Now().Before(deadline) {
		for _, line := range target.Servers.Logs(target.Name, last) {
			last = line.Seq
			text := integration.Message(line.Text)
			if strings.HasPrefix(text, "No players are muted") {
				return found, nil
			}
			if strings.HasPrefix(text, "Muted players:") {
				listed, deadline = true, time.Now().Add(p.quiet)
			} else if match := muteLine.FindStringSubmatch(text); listed && match != nil {
				until := match[2]
				if until == "never" {
					until = ""
				}
				found.Muted = append(found.Muted, Mute{Player: match[1], Until: until})
				deadline = time.Now().Add(p.quiet)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !listed {
		return nil, i18n.NewError(CodeNoAnswer, nil)
	}
	return found, nil
}

func (p *PlasmoVoice) setMuted(target integration.Target, action string, body input) error {
	command := "vunmute " + body.Player
	if action == "mute" {
		command = "vmute " + body.Player + " " + body.Duration
	}
	unknown := false
	err := p.ask(target, command, func(text string) bool {
		unknown = strings.HasPrefix(text, "Player not found")
		return unknown || strings.HasPrefix(text, "Muted "+body.Player) || strings.HasPrefix(text, "Unmuted "+body.Player) ||
			strings.HasPrefix(text, body.Player+" is permanently muted") || strings.HasPrefix(text, body.Player+" already muted") || strings.HasPrefix(text, body.Player+" not muted")
	})
	if unknown {
		return i18n.NewError(CodeNoPlayer, i18n.Params{"player": body.Player})
	}
	return err
}

func (p *PlasmoVoice) ask(target integration.Target, command string, done func(text string) bool) error {
	last := integration.LastSeq(target)
	if err := target.Servers.Send(target.Name, command); err != nil {
		return err
	}
	for deadline := time.Now().Add(p.answerTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, line := range target.Servers.Logs(target.Name, last) {
			last = line.Seq
			if done(integration.Message(line.Text)) {
				return nil
			}
		}
	}
	return i18n.NewError(CodeNoAnswer, nil)
}
