package voicechat

import (
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/integration/voice"
	"minecraft-manager/internal/supervisor"
)

const id = "voicechat"

//go:embed locales/*.json
var texts embed.FS

func init() { i18n.Register(id, texts) }

const (
	CodeInvalid      = "voicechat.invalid"
	CodeNeverStarted = "voicechat.never_started"
	CodeConfigFailed = "voicechat.config_failed"
)

type VoiceChat struct{}

func New() *VoiceChat { return &VoiceChat{} }

func (*VoiceChat) ID() string { return id }

func (*VoiceChat) Errors() map[string]int {
	return map[string]int{
		CodeInvalid:      http.StatusBadRequest,
		CodeNeverStarted: http.StatusConflict,
		CodeConfigFailed: http.StatusInternalServerError,
	}
}

func (*VoiceChat) Jar(instanceDir string) string { return voice.Simple.Finder.Find(instanceDir).Jar }

func (*VoiceChat) Ports(instanceDir string) []supervisor.Port {
	return voice.Simple.Ports(instanceDir)
}

func (*VoiceChat) Watch(string, string) *integration.Alert { return nil }

type Settings struct {
	Distance  int  `json:"distance"`
	Whisper   int  `json:"whisper"`
	Groups    bool `json:"groups"`
	Recording bool `json:"recording"`
	Required  bool `json:"required"`
}

type State struct {
	voice.State
	Settings Settings `json:"settings"`
}

func (*VoiceChat) State(target integration.Target) (any, error) {
	return read(target), nil
}

func read(target integration.Target) State {
	common, content := voice.Simple.State(target)
	common.Address = voice.Property(content, "voice_host")
	distance := func(key string, standard int) int {
		// las guarda con decimales
		value, err := strconv.ParseFloat(voice.Property(content, key), 64)
		if err != nil {
			return standard
		}
		return int(value)
	}
	flag := func(key string, standard bool) bool {
		value, err := strconv.ParseBool(voice.Property(content, key))
		return err != nil && standard || value
	}
	return State{State: common, Settings: Settings{
		Distance: distance("max_voice_distance", 48), Whisper: distance("whisper_distance", 24),
		Groups: flag("enable_groups", true), Recording: flag("allow_recording", true), Required: flag("force_voice_chat", false),
	}}
}

func (*VoiceChat) Run(target integration.Target, action string, input json.RawMessage) (any, error) {
	var body struct {
		Port     int      `json:"port"`
		Address  string   `json:"address"`
		Settings Settings `json:"settings"`
	}
	if action != "save" || json.Unmarshal(input, &body) != nil {
		return nil, i18n.NewError(CodeInvalid, nil)
	}
	wanted := body.Settings
	if !voice.ValidPort(body.Port) || !voice.ValidDistance(wanted.Distance) || !voice.ValidDistance(wanted.Whisper) || wanted.Whisper > wanted.Distance {
		return nil, i18n.NewError(CodeInvalid, nil)
	}
	address := ""
	if body.Address != "" {
		host, port, ok := voice.SplitAddress(body.Address)
		if !ok {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
		if address = host; port != 0 {
			address += ":" + strconv.Itoa(port)
		}
	}
	err := voice.Simple.Save(target.Dir, func(content string) (string, error) {
		for _, change := range [][2]string{
			{"port", strconv.Itoa(body.Port)}, {"voice_host", address},
			{"max_voice_distance", strconv.Itoa(wanted.Distance) + ".0"}, {"whisper_distance", strconv.Itoa(wanted.Whisper) + ".0"},
			{"enable_groups", strconv.FormatBool(wanted.Groups)}, {"allow_recording", strconv.FormatBool(wanted.Recording)},
			{"force_voice_chat", strconv.FormatBool(wanted.Required)},
		} {
			content = voice.SetProperty(content, change[0], change[1])
		}
		return content, nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, i18n.NewError(CodeNeverStarted, nil)
	}
	if err != nil {
		return nil, i18n.Wrap(err, CodeConfigFailed, i18n.Params{"error": err})
	}
	voice.Simple.MarkSaved(target.Dir)
	return read(target), nil
}
