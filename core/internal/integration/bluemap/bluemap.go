// Package bluemap maneja BlueMap, que dibuja el mundo en 3D y lo muestra en una
// pagina. lo que esta pausado se lee de sus archivos, y el avance de lo que
// contesta en la consola
package bluemap

import (
	"embed"
	"encoding/json"
	"net"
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

const id = "bluemap"

//go:embed locales/*.json
var texts embed.FS

func init() { i18n.Register(id, texts) }

const (
	CodeInvalid      = "bluemap.invalid"
	CodeNoAnswer     = "bluemap.no_answer"
	CodeNeverStarted = "bluemap.never_started"
	CodeConfigFailed = "bluemap.config_failed"
)

const localAddress = "127.0.0.1"

// BlueMap implementa integration.Integration e integration.Page
type BlueMap struct {
	finder        integration.Finder
	answerTimeout time.Duration
	// cuanto puede tardar en cargar antes de darlo por fallado: la primera vez
	// descarga un archivo de Minecraft
	loadTimeout time.Duration

	mu sync.Mutex
	// cuando se recargo cada instancia
	reloaded map[string]time.Time
	// y cuando se le pregunto por ultima vez como va
	asked map[string]time.Time
}

func New() *BlueMap {
	return &BlueMap{
		finder:        integration.Finder{Plugin: "bluemap", Mod: "bluemap"},
		answerTimeout: 5 * time.Second, loadTimeout: 3 * time.Minute,
		reloaded: map[string]time.Time{}, asked: map[string]time.Time{},
	}
}

func (*BlueMap) ID() string { return id }

func (*BlueMap) Errors() map[string]int {
	return map[string]int{
		CodeInvalid:      http.StatusBadRequest,
		CodeNoAnswer:     http.StatusBadGateway,
		CodeNeverStarted: http.StatusConflict,
		CodeConfigFailed: http.StatusInternalServerError,
	}
}

func (b *BlueMap) Jar(instanceDir string) string { return b.finder.Find(instanceDir).Jar }

func (*BlueMap) Watch(string, string) *integration.Alert { return nil }

// en que esta BlueMap, en el orden en que pasa
const (
	// el servidor nunca se inicio con el puesto, asi que no hay que configurar
	PhaseNew = "new"
	// falta aceptar la descarga de Mojang
	PhaseSetup   = "setup"
	PhaseStopped = "stopped"
	PhaseLoading = "loading"
	PhaseReady   = "ready"
	PhaseFailed  = "failed"
)

func (b *BlueMap) phase(target integration.Target) string {
	dir := configDir(target.Dir)
	status := target.Servers.Status(target.Name)
	if dir == "" {
		// los archivos los crea un momento despues de iniciar
		if status.State == supervisor.StateRunning && time.Since(status.StartedAt) < b.loadTimeout {
			return PhaseLoading
		}
		return PhaseNew
	}
	if !accepted(dir) {
		return PhaseSetup
	}
	switch status.State {
	case supervisor.StateRunning:
	case supervisor.StateStarting:
		return PhaseLoading
	default:
		return PhaseStopped
	}
	if answers(readWebserver(dir).port) {
		return PhaseReady
	}
	b.mu.Lock()
	since := b.reloaded[target.Dir]
	b.mu.Unlock()
	if since.Before(status.StartedAt) {
		since = status.StartedAt
	}
	if time.Since(since) < b.loadTimeout {
		return PhaseLoading
	}
	return PhaseFailed
}

func answers(port int) bool {
	conn, err := net.DialTimeout("tcp", address(port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func address(port int) string { return net.JoinHostPort(localAddress, strconv.Itoa(port)) }

func (b *BlueMap) Page(target integration.Target) (any, error) {
	page := struct {
		Phase string `json:"phase"`
		// el mapa que se estaba dibujando la ultima vez que se pregunto
		Drawing *Map `json:"drawing"`
	}{Phase: b.phase(target)}
	if page.Phase == PhaseReady {
		state := b.readState(target, page.Phase)
		if b.shouldAsk(target, state) {
			// si no contesta, se muestra lo que ya se sabia
			if fresh, err := b.refresh(target); err == nil {
				state = fresh
			}
		}
		if index := slices.IndexFunc(state.Maps, func(item Map) bool { return item.State == Drawing }); index >= 0 {
			page.Drawing = &state.Maps[index]
		}
	}
	return page, nil
}

// askEvery es cada cuanto pregunta la pestaña. deja unas lineas en la consola, asi
// que solo lo hace mientras hay algo por dibujar
const askEvery = 15 * time.Second

func (b *BlueMap) shouldAsk(target integration.Target, state State) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	last := b.asked[target.Dir]
	if last.Before(target.Servers.Status(target.Name).StartedAt) {
		return true
	}
	working := slices.ContainsFunc(state.Maps, func(item Map) bool { return item.State == Drawing || item.State == Waiting })
	return working && !state.Paused && time.Since(last) > askEvery
}

func (b *BlueMap) Address(target integration.Target) string {
	dir := configDir(target.Dir)
	if dir == "" || !accepted(dir) || target.Servers.Status(target.Name).State != supervisor.StateRunning {
		return ""
	}
	return address(readWebserver(dir).port)
}

const (
	Drawing = "drawing"
	Waiting = "waiting"
	Frozen  = "frozen"
	Done    = "done"
)

type State struct {
	Phase string `json:"phase"`
	// si no esta dibujando nada hasta que se lo pidan
	Paused bool  `json:"paused"`
	Maps   []Map `json:"maps"`
	// lo que falta del que se esta dibujando, como "2 hours 5 minutes"
	Left string `json:"left,omitempty"`
	// si la pagina tambien se puede abrir desde otros equipos sin pasar por el
	// panel, y por que puerto
	OpenPort int `json:"openPort,omitempty"`
}

func (b *BlueMap) State(target integration.Target) (any, error) {
	return b.readState(target, b.phase(target)), nil
}

func (b *BlueMap) readState(target integration.Target, phase string) State {
	state := State{Phase: phase, Maps: []Map{}}
	dir := configDir(target.Dir)
	if dir == "" || phase == PhaseSetup {
		return state
	}
	if web := readWebserver(dir); !web.local {
		state.OpenPort = web.port
	}
	saved := readPluginState(target.Dir)
	state.Paused, state.Maps = saved.paused(), readMaps(dir)
	var said answer
	if phase == PhaseReady {
		said = readConsole(target.Servers.Logs(target.Name, 0), target.Servers.Status(target.Name).StartedAt)
	}
	for i := range state.Maps {
		item := &state.Maps[i]
		switch now, ok := said.maps[item.ID]; {
		case saved.frozen(item.ID):
			item.State = Frozen
		case ok:
			item.State, item.Percent = now.State, now.Percent
			if now.State == Drawing && !state.Paused {
				state.Left = said.left
			}
		}
	}
	return state
}

// pluginState es lo que BlueMap guarda en cuanto cambia
type pluginState struct {
	Enabled *bool `json:"render-threads-enabled"`
	Maps    map[string]struct {
		Enabled *bool `json:"update-enabled"`
	} `json:"maps"`
}

func (s pluginState) paused() bool { return s.Enabled != nil && !*s.Enabled }

func (s pluginState) frozen(id string) bool {
	found := s.Maps[id].Enabled
	return found != nil && !*found
}

func readPluginState(instanceDir string) pluginState {
	var state pluginState
	for _, folder := range []string{"bluemap", filepath.Join("config", "bluemap")} {
		if data, err := os.ReadFile(filepath.Join(instanceDir, folder, "pluginState.json")); err == nil && json.Unmarshal(data, &state) == nil {
			break
		}
	}
	return state
}

type answer struct {
	maps map[string]Map
	left string
	// si ya contesto las dos cosas que se le preguntan
	complete bool
}

var (
	// los simbolos de adelante pueden llegar como "?" segun la consola
	statusTitle = regexp.MustCompile(`^BlueMap Status >`)
	mapsTitle   = regexp.MustCompile(`^BlueMap Maps >`)
	mapLine     = regexp.MustCompile(`^\S+ ([A-Za-z0-9_.-]+)$`)
	drawingLine = regexp.MustCompile(`(\d+(?:[.,]\d+)?)%$`)
	pendingLine = regexp.MustCompile(`has \d+ pending tasks?`)
	leftLine    = regexp.MustCompile(`remaining time: (.+)$`)
	// una linea nueva del servidor, y no la continuacion de la anterior
	newEntry = regexp.MustCompile(`^\[`)
)

// readConsole es lo ultimo que contesto a "bluemap" y "bluemap maps". son varias
// lineas, y solo la primera lleva la hora
func readConsole(lines []supervisor.Line, since time.Time) answer {
	var last answer
	section, current := "", ""
	for _, line := range lines {
		if line.Time.Before(since) {
			continue
		}
		text := strings.TrimSpace(supervisor.PlainText(line.Text))
		message := integration.Message(line.Text)
		switch {
		case statusTitle.MatchString(message):
			section, last.left, last.complete = "status", "", false
			continue
		case mapsTitle.MatchString(message):
			section, current, last.maps, last.complete = "maps", "", map[string]Map{}, true
			continue
		case text == "" || newEntry.MatchString(text) || strings.HasPrefix(text, "> "):
			section = ""
		}
		switch section {
		case "status":
			if match := leftLine.FindStringSubmatch(text); match != nil {
				last.left = match[1]
			}
		case "maps":
			if match := mapLine.FindStringSubmatch(text); match != nil {
				current = match[1]
				last.maps[current] = Map{State: Done}
			} else if pendingLine.MatchString(text) && last.maps[current].State != Drawing {
				last.maps[current] = Map{State: Waiting}
			} else if match := drawingLine.FindStringSubmatch(text); match != nil && current != "" {
				percent, _ := strconv.ParseFloat(strings.Replace(match[1], ",", ".", 1), 64)
				last.maps[current] = Map{State: Drawing, Percent: percent}
			}
		}
	}
	return last
}

func (b *BlueMap) Run(target integration.Target, action string, input json.RawMessage) (any, error) {
	var body struct {
		// que acepta la descarga de Mojang
		Accept bool   `json:"accept"`
		Map    string `json:"map"`
	}
	invalid := i18n.NewError(CodeInvalid, nil)
	if input != nil {
		if err := json.Unmarshal(input, &body); err != nil {
			return nil, invalid
		}
	}
	dir := configDir(target.Dir)
	if dir == "" {
		return nil, i18n.NewError(CodeNeverStarted, nil)
	}
	switch action {
	case "activate", "close-port", "refresh":
	default:
		if b.phase(target) != PhaseReady {
			return nil, i18n.NewError(CodeNoAnswer, nil)
		}
	}
	switch action {
	case "activate":
		if !body.Accept {
			return nil, invalid
		}
		port := freePort(target.Dir, readWebserver(dir).port)
		if err := b.configure(target, dir, map[string][][2]string{
			"webserver.conf": closedTo(port),
			"core.conf":      {{"accept-download", "true"}},
		}); err != nil {
			return nil, err
		}
		return b.State(target)
	case "close-port":
		if err := b.configure(target, dir, map[string][][2]string{"webserver.conf": closedTo(readWebserver(dir).port)}); err != nil {
			return nil, err
		}
		return b.State(target)
	case "refresh":
		return b.refresh(target)
	case "pause", "resume":
		command, paused := "bluemap stop", true
		if action == "resume" {
			command, paused = "bluemap start", false
		}
		return b.change(target, command, func(state pluginState) bool { return state.paused() == paused })
	}

	if !slices.ContainsFunc(readMaps(dir), func(item Map) bool { return item.ID == body.Map }) {
		return nil, invalid
	}
	switch action {
	case "freeze", "unfreeze":
		return b.change(target, "bluemap "+action+" "+body.Map, func(state pluginState) bool { return state.frozen(body.Map) == (action == "freeze") })
	case "redraw":
		// congelado se borraria sin volver a dibujarse
		if readPluginState(target.Dir).frozen(body.Map) {
			return nil, invalid
		}
		last := integration.LastSeq(target)
		if err := target.Servers.Send(target.Name, "bluemap purge "+body.Map); err != nil {
			return nil, err
		}
		if !b.wait(func() bool {
			return slices.ContainsFunc(target.Servers.Logs(target.Name, last), func(line supervisor.Line) bool {
				return strings.HasPrefix(integration.Message(line.Text), "Scheduled a new task to purge")
			})
		}) {
			return nil, i18n.NewError(CodeNoAnswer, nil)
		}
		return b.refresh(target)
	}
	return nil, invalid
}

// closedTo deja la pagina solo para esta maquina
func closedTo(port int) [][2]string {
	return [][2]string{{"port", strconv.Itoa(port)}, {"ip", `"` + localAddress + `"`}}
}

// configure cambia los archivos y hace que los vuelva a leer
func (b *BlueMap) configure(target integration.Target, dir string, files map[string][][2]string) error {
	for file, changes := range files {
		if err := editConfig(dir, file, changes); err != nil {
			return i18n.Wrap(err, CodeConfigFailed, i18n.Params{"error": err})
		}
	}
	if target.Servers.Status(target.Name).State != supervisor.StateRunning {
		return nil
	}
	b.mu.Lock()
	b.reloaded[target.Dir] = time.Now()
	b.mu.Unlock()
	return target.Servers.Send(target.Name, "bluemap reload")
}

func (b *BlueMap) wait(done func() bool) bool {
	for deadline := time.Now().Add(b.answerTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if done() {
			return true
		}
	}
	return false
}

// change manda un comando y espera que quede guardado
func (b *BlueMap) change(target integration.Target, command string, done func(pluginState) bool) (any, error) {
	if err := target.Servers.Send(target.Name, command); err != nil {
		return nil, err
	}
	if !b.wait(func() bool { return done(readPluginState(target.Dir)) }) {
		return nil, i18n.NewError(CodeNoAnswer, nil)
	}
	return b.refresh(target)
}

// refresh le pregunta como va
func (b *BlueMap) refresh(target integration.Target) (State, error) {
	phase := b.phase(target)
	if phase != PhaseReady {
		return b.readState(target, phase), nil
	}
	b.mu.Lock()
	b.asked[target.Dir] = time.Now()
	b.mu.Unlock()
	last := integration.LastSeq(target)
	for _, command := range []string{"bluemap", "bluemap maps"} {
		if err := target.Servers.Send(target.Name, command); err != nil {
			return State{}, err
		}
	}
	if !b.wait(func() bool { return readConsole(target.Servers.Logs(target.Name, last), time.Time{}).complete }) {
		return State{}, i18n.NewError(CodeNoAnswer, nil)
	}
	// las demas lineas de la respuesta llegan un instante despues
	time.Sleep(100 * time.Millisecond)
	return b.readState(target, phase), nil
}

// freePort es el puerto que ya tenia, o el siguiente que no use otra instancia ni
// otro programa: todas vienen con el mismo
func freePort(instanceDir string, port int) int {
	taken := map[int]bool{}
	summaries, _ := instance.List()
	for _, summary := range summaries {
		if dir := configDir(summary.Dir); dir != "" && filepath.Clean(summary.Dir) != filepath.Clean(instanceDir) {
			taken[readWebserver(dir).port] = true
		}
		taken[summary.Port] = true
	}
	for candidate := port; candidate < min(port+100, 65536); candidate++ {
		if taken[candidate] {
			continue
		}
		listener, err := net.Listen("tcp", address(candidate))
		if err == nil {
			listener.Close()
			if !answers(candidate) {
				return candidate
			}
		}
	}
	return port
}
