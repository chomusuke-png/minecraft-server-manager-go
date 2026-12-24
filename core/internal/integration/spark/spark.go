// Package spark maneja spark, que mide el rendimiento del servidor. se le mandan
// comandos por la consola y se lee lo que contesta ahi, que siempre es en ingles
package spark

import (
	"embed"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
)

const id = "spark"

//go:embed locales/*.json
var texts embed.FS

func init() { i18n.Register(id, texts) }

const (
	CodeInvalid  = "spark.invalid"
	CodeNoAnswer = "spark.no_answer"
	CodeBusy     = "spark.busy"
)

// durations son los segundos que se puede medir. con menos de 30 sale poco
// preciso, y con 10 spark no quiere
var durations = []int{30, 60, 300}

// lagTick es lo que tiene que durar un tick para contar como lag, en ms: con mas
// de eso no se llega a 20 por segundo
const lagTick = "50"

// Spark implementa integration.Integration
type Spark struct {
	finder        integration.Finder
	answerTimeout time.Duration
	// de a un comando por vez, para no confundir las respuestas
	mu sync.Mutex
}

func New() *Spark {
	return &Spark{finder: integration.Finder{Plugin: "spark", Mod: "spark"}, answerTimeout: 15 * time.Second}
}

func (*Spark) ID() string { return id }

func (*Spark) Errors() map[string]int {
	return map[string]int{
		CodeInvalid:  http.StatusBadRequest,
		CodeNoAnswer: http.StatusBadGateway,
		CodeBusy:     http.StatusConflict,
	}
}

func (s *Spark) Jar(instanceDir string) string { return s.finder.Find(instanceDir).Jar }

var disabledSetting = regexp.MustCompile(`(?m)^spark:\s*\n(?:[ \t]+.*\n)*?[ \t]+enabled:\s*false`)

// BuiltIn es que lo trae el servidor: Paper lo descarga con sus librerias desde
// la 1.21
func (*Spark) BuiltIn(instanceDir string) bool {
	if info, err := os.Stat(filepath.Join(instanceDir, "libraries", "me", "lucko", "spark-paper")); err != nil || !info.IsDir() {
		return false
	}
	// las librerias quedan aunque se haya cambiado de tipo de servidor
	if meta, err := instance.LoadMeta(instanceDir); err != nil || meta == nil || meta.LoaderType != "paper" {
		return false
	}
	config, _ := os.ReadFile(filepath.Join(instanceDir, "config", "paper-global.yml"))
	return !disabledSetting.MatchString(strings.ReplaceAll(string(config), "\r\n", "\n"))
}

type State struct {
	Running bool     `json:"running"`
	Profile *Profile `json:"profile"`
	// del mas nuevo al mas viejo
	Reports []Report `json:"reports"`
}

// Profile es la medicion en curso
type Profile struct {
	// segundos que faltan. no estan si se empezo a mano sin decir cuanto
	Left    int64 `json:"left"`
	Seconds int64 `json:"seconds"`
	// si ya termino y esta subiendo el informe
	Uploading bool `json:"uploading"`

	started time.Time
}

type Report struct {
	Time    time.Time `json:"time"`
	Seconds int64     `json:"seconds,omitempty"`
	URL     string    `json:"url,omitempty"`
	// donde quedo si no se pudo subir
	File string `json:"file,omitempty"`
}

func (s *Spark) State(target integration.Target) (any, error) {
	status := target.Servers.Status(target.Name)
	if status.State != supervisor.StateRunning {
		return State{Reports: []Report{}}, nil
	}
	return readState(target.Servers.Logs(target.Name, 0), status.StartedAt, time.Now()), nil
}

// lo que escribe en la consola
const (
	sayRunning   = "Profiler is now running!"
	sayTimed     = "The results will be automatically returned after the profiler has been running for "
	sayCompleted = "The active profiler has completed!"
	sayStopping  = "Stopping the profiler &"
	sayUploaded  = "Profiler stopped & upload complete!"
	saySaved     = "Data has been written to: "
	sayCancelled = "Profiler has been cancelled."
	sayFailed    = "Profiler operation failed unexpectedly."
	sayNotSaved  = "An error occurred whilst saving the data."
	sayAlready   = "Profiler is already running!"
	sayNone      = "There isn't an active profiler running."
)

var reportURL = regexp.MustCompile(`^https?://\S+$`)

// readState arma la medicion y los informes con lo que dijo desde que arranco
func readState(lines []supervisor.Line, since, now time.Time) State {
	state := State{Running: true, Reports: []Report{}}
	// despues de decir que se subio, la linea siguiente es la direccion
	expectURL := false
	finish := func(line supervisor.Line, report Report) {
		report.Time = line.Time
		if state.Profile != nil {
			report.Seconds = state.Profile.Seconds
		}
		state.Reports = append(state.Reports, report)
		state.Profile, expectURL = nil, false
	}
	for _, line := range lines {
		if line.Time.Before(since) {
			continue
		}
		text := integration.Message(line.Text)
		switch {
		case strings.HasPrefix(text, sayRunning):
			state.Profile, expectURL = &Profile{started: line.Time}, false
		case strings.HasPrefix(text, sayTimed):
			if state.Profile != nil {
				state.Profile.Seconds = seconds(strings.TrimPrefix(text, sayTimed))
			}
		case strings.HasPrefix(text, sayCompleted), strings.HasPrefix(text, sayStopping):
			if state.Profile == nil {
				// la que spark tiene siempre de fondo, terminada a mano
				state.Profile = &Profile{started: line.Time}
			}
			state.Profile.Uploading = true
		case strings.HasPrefix(text, sayUploaded):
			expectURL = true
		case expectURL && reportURL.MatchString(text):
			finish(line, Report{URL: text})
		case strings.HasPrefix(text, saySaved):
			finish(line, Report{File: filepath.Base(strings.ReplaceAll(strings.TrimPrefix(text, saySaved), `\`, "/"))})
		case strings.HasPrefix(text, sayCancelled), strings.HasPrefix(text, sayFailed), strings.HasPrefix(text, sayNotSaved):
			state.Profile, expectURL = nil, false
		}
	}
	if profile := state.Profile; profile != nil && profile.Seconds > 0 {
		profile.Left = max(0, profile.Seconds-int64(now.Sub(profile.started).Seconds()))
	}
	slices.Reverse(state.Reports)
	return state
}

var minutesSeconds = regexp.MustCompile(`^(?:(\d+)m)? ?(?:(\d+)s)?`)

// seconds lee "5m 30s"
func seconds(text string) int64 {
	match := minutesSeconds.FindStringSubmatch(text)
	minutes, _ := strconv.ParseInt(match[1], 10, 64)
	rest, _ := strconv.ParseInt(match[2], 10, 64)
	return minutes*60 + rest
}

// Watch avisa cuando hay un informe nuevo
func (*Spark) Watch(_, line string) *integration.Alert {
	if !strings.Contains(line, sayUploaded) || !strings.HasPrefix(integration.Message(line), sayUploaded) {
		return nil
	}
	return &integration.Alert{Code: "spark.done", Params: map[string]any{}}
}

func (s *Spark) Run(target integration.Target, action string, input json.RawMessage) (any, error) {
	var body struct {
		Seconds int  `json:"seconds"`
		OnlyLag bool `json:"onlyLag"`
	}
	if input != nil {
		if err := json.Unmarshal(input, &body); err != nil {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch action {
	case "measure":
		reading := &Reading{}
		return reading, s.ask(target, "spark tps", reading.read)
	case "start":
		if !slices.Contains(durations, body.Seconds) {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
		command := "spark profiler start --timeout " + strconv.Itoa(body.Seconds)
		if body.OnlyLag {
			command += " --only-ticks-over " + lagTick
		}
		busy := false
		err := s.ask(target, command, func(text string) bool {
			busy = strings.HasPrefix(text, sayAlready)
			return busy || strings.HasPrefix(text, sayTimed)
		})
		if busy {
			err = i18n.NewError(CodeBusy, nil)
		}
		return struct{}{}, err
	case "stop":
		return struct{}{}, s.ask(target, "spark profiler stop", func(text string) bool {
			return strings.HasPrefix(text, sayStopping) || strings.HasPrefix(text, sayNone)
		})
	case "cancel":
		return struct{}{}, s.ask(target, "spark profiler cancel", func(text string) bool {
			return strings.HasPrefix(text, sayCancelled) || strings.HasPrefix(text, sayNone)
		})
	}
	return nil, i18n.NewError(CodeInvalid, nil)
}

// ask manda un comando y le pasa a done cada linea nueva, hasta que diga que ya
// esta
func (s *Spark) ask(target integration.Target, command string, done func(text string) bool) error {
	last := integration.LastSeq(target)
	if err := target.Servers.Send(target.Name, command); err != nil {
		return err
	}
	for deadline := time.Now().Add(s.answerTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		for _, line := range target.Servers.Logs(target.Name, last) {
			last = line.Seq
			if done(integration.Message(line.Text)) {
				return nil
			}
		}
	}
	return i18n.NewError(CodeNoAnswer, nil)
}

// Reading es como anda el servidor en un momento
type Reading struct {
	TPS TPS `json:"tps"`
	// lo que tarda cada tick en el ultimo minuto. falta donde spark no lo puede
	// medir
	Tick *Tick `json:"tick"`
	// en porcentaje, los ultimos 10 segundos: todo el equipo y solo este servidor
	SystemCPU  float64 `json:"systemCpu"`
	ProcessCPU float64 `json:"processCpu"`

	after string
}

// TPS son los ticks por segundo de los ultimos 10 segundos, 5 minutos y 15
type TPS struct {
	Now       float64 `json:"now"`
	Minutes5  float64 `json:"minutes5"`
	Minutes15 float64 `json:"minutes15"`
}

// Tick son milisegundos
type Tick struct {
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

var numberPattern = regexp.MustCompile(`\d+(?:\.\d+)?`)

// read junta los datos de spark tps, que vienen cada uno en la linea que sigue a
// su titulo. el ultimo es el CPU de este servidor
func (r *Reading) read(text string) bool {
	for _, title := range []string{"TPS from last", "Tick durations", "CPU usage from last"} {
		if strings.HasPrefix(text, title) {
			r.after = title
			return false
		}
	}
	// los valores no llevan letras, salvo de quien es el CPU
	values := []float64{}
	for _, match := range numberPattern.FindAllString(text, -1) {
		value, _ := strconv.ParseFloat(match, 64)
		values = append(values, value)
	}
	switch {
	case r.after == "TPS from last" && len(values) == 5 && !hasLetters(text):
		r.TPS = TPS{Now: values[1], Minutes5: values[3], Minutes15: values[4]}
	case r.after == "Tick durations" && len(values) == 8 && !hasLetters(text):
		r.Tick = &Tick{Median: values[5], Max: values[7]}
	case r.after == "CPU usage from last" && len(values) == 3 && strings.HasSuffix(text, "(system)"):
		r.SystemCPU = values[0]
	case r.after == "CPU usage from last" && len(values) == 3 && strings.HasSuffix(text, "(process)"):
		r.ProcessCPU = values[0]
		return true
	}
	return false
}

func hasLetters(text string) bool {
	return strings.ContainsFunc(text, func(letter rune) bool { return letter >= 'A' && letter <= 'z' })
}
