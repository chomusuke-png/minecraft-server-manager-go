// Package chunky maneja Chunky, que genera el mundo por adelantado. no tiene
// una API para otros programas: se le mandan comandos por la consola, el avance
// se lee de lo que escribe ahi y lo pausado, de sus archivos
package chunky

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/supervisor"
	"minecraft-manager/internal/world"
)

const (
	CodeInvalid  = "chunky.invalid"
	CodeNoAnswer = "chunky.no_answer"
)

const (
	defaultAnswerTimeout = 5 * time.Second
	// en bloques, los mismos topes que tiene el formulario del panel
	minRadius = 16
	maxRadius = 100000
	maxCenter = 30000000
)

// shapes son las formas que ofrece el panel, de las que sabe hacer Chunky
var shapes = []string{"circle", "square"}

// Chunky implementa integration.Integration
type Chunky struct {
	// confirmar vale para lo ultimo que se pidio: de a una accion por vez
	mu            sync.Mutex
	answerTimeout time.Duration

	foundMu sync.Mutex
	found   map[string]installed
}

func New() *Chunky {
	return &Chunky{answerTimeout: defaultAnswerTimeout, found: map[string]installed{}}
}

func (*Chunky) ID() string { return "chunky" }

// installed es el .jar que hay en una instancia, vacio si no hay ninguno
type installed struct {
	jar    string
	plugin bool
	// de cuando eran las carpetas al buscarlo
	seen [2]time.Time
}

// find lo busca abriendo los .jar. la ventana pregunta cada pocos segundos, asi
// que solo se vuelve a buscar si cambiaron las carpetas
func (c *Chunky) find(instanceDir string) installed {
	var seen [2]time.Time
	for i, folder := range []mods.Kind{mods.KindPlugins, mods.KindMods} {
		if info, err := os.Stat(filepath.Join(instanceDir, string(folder))); err == nil {
			seen[i] = info.ModTime()
		}
	}
	c.foundMu.Lock()
	defer c.foundMu.Unlock()
	if found, ok := c.found[instanceDir]; ok && found.seen == seen {
		return found
	}
	found := installed{seen: seen}
	if plugin := mods.InstalledPlugins(instanceDir)["chunky"]; plugin.Enabled {
		found.jar, found.plugin = plugin.Jar, true
	} else {
		found.jar = mods.EnabledMod(instanceDir, "chunky")
	}
	c.found[instanceDir] = found
	return found
}

func (c *Chunky) Jar(instanceDir string) string { return c.find(instanceDir).jar }

// Estados de una tarea
const (
	Running = "running"
	Paused  = "paused"
	Done    = "done"
)

// Task es la generacion de un mundo. cada mundo tiene a lo sumo una
type Task struct {
	World string `json:"world"`
	State string `json:"state"`
	// Shape, Radius y Total faltan en una recien empezada, que todavia no tiene
	// archivo
	Shape   string  `json:"shape,omitempty"`
	Radius  int64   `json:"radius,omitempty"`
	Chunks  int64   `json:"chunks"`
	Total   int64   `json:"total,omitempty"`
	Percent float64 `json:"percent"`
	// solo mientras corre: segundos que faltan y chunks por segundo
	Left int64   `json:"left,omitempty"`
	Rate float64 `json:"rate,omitempty"`
}

type State struct {
	Running bool     `json:"running"`
	Worlds  []string `json:"worlds"`
	Tasks   []Task   `json:"tasks"`
	// Restart es que Chunky pidio reiniciar para que el servidor no se duerma
	Restart bool `json:"restart"`
	// Silent es que no avisa el avance, porque se lo configuro asi
	Silent bool `json:"silent"`
}

// Answer es lo que contesto Chunky, en el idioma que tenga puesto
type Answer struct {
	Message string `json:"message"`
	// Confirm es que espera la accion confirm para seguir
	Confirm bool `json:"confirm"`
}

func (c *Chunky) State(target integration.Target) (any, error) {
	status := target.Servers.Status(target.Name)
	settings := readSettings(target.Dir)
	saved := savedTasks(target.Dir)
	state := State{Running: status.State == supervisor.StateRunning, Worlds: worlds(target.Dir, c.find(target.Dir).plugin), Tasks: []Task{}, Silent: settings.silent}

	names := slices.Clone(state.Worlds)
	for name := range saved {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	live := map[string]progress{}
	if state.Running {
		live, state.Restart = readConsole(target.Servers.Logs(target.Name, 0), names, status.StartedAt)
	}
	for _, name := range names {
		if task, ok := merge(name, saved, live, settings.staleAfter()); ok {
			state.Tasks = append(state.Tasks, task)
		}
	}
	return state, nil
}

// merge junta lo que dice la consola con el archivo de la tarea. el archivo se
// escribe al pausar y cada tanto, asi que mientras corre manda la consola
func merge(name string, saved map[string]savedTask, live map[string]progress, stale time.Duration) (Task, bool) {
	file, hasFile := saved[name]
	now, isLive := live[name]
	task := Task{World: name, Shape: file.shape, Radius: file.radius, Chunks: file.chunks}
	if hasFile {
		task.Total = file.total()
	}
	switch {
	case isLive && now.finished:
		task.State, task.Chunks = Done, now.chunks
	case isLive && !now.stopped && time.Since(now.at) < stale:
		task.State, task.Chunks, task.Left, task.Rate, task.Percent = Running, now.chunks, now.left, now.rate, now.percent
		// recien empezada, el archivo todavia es el de la anterior
		if file.cancelled || file.chunks > now.chunks {
			task.Shape, task.Radius, task.Total = "", 0, 0
		}
		return task, true
	case hasFile && !file.cancelled:
		task.State = Paused
	case hasFile && file.done():
		task.State = Done
	default:
		return Task{}, false
	}
	if task.State == Done {
		task.Percent = 100
	} else if task.Total > 0 {
		task.Percent = min(100, float64(task.Chunks)*100/float64(task.Total))
	}
	return task, true
}

// Watch avisa cuando termina de generar un mundo
func (c *Chunky) Watch(instanceDir, line string) *integration.Alert {
	text, ok := message(line)
	if !ok || !progressLine.MatchString(text) {
		return nil
	}
	names := worlds(instanceDir, c.find(instanceDir).plugin)
	main := names[0]
	for name := range savedTasks(instanceDir) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	found, _ := readConsole([]supervisor.Line{{Text: line}}, names, time.Time{})
	for name, last := range found {
		if last.finished {
			return &integration.Alert{Code: "chunky.done", Params: map[string]any{"world": name, "main": name == main}}
		}
	}
	return nil
}

func (c *Chunky) Run(target integration.Target, action string, input json.RawMessage) (any, error) {
	var body struct {
		World  string `json:"world"`
		Shape  string `json:"shape"`
		Radius int64  `json:"radius"`
		X      int64  `json:"x"`
		Z      int64  `json:"z"`
	}
	if input != nil {
		if err := json.Unmarshal(input, &body); err != nil {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
	}
	known := worlds(target.Dir, c.find(target.Dir).plugin)
	for name := range savedTasks(target.Dir) {
		known = append(known, name)
	}
	if action != "confirm" && !slices.Contains(known, body.World) {
		return nil, i18n.NewError(CodeInvalid, nil)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	switch action {
	case "start":
		if !slices.Contains(shapes, body.Shape) || body.Radius < minRadius || body.Radius > maxRadius || max(body.X, -body.X, body.Z, -body.Z) > maxCenter {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
		radius := strconv.FormatInt(body.Radius, 10)
		return c.ask(target, strings.Join([]string{"chunky start", body.World, body.Shape, strconv.FormatInt(body.X, 10), strconv.FormatInt(body.Z, 10), radius, radius}, " "))
	case "pause", "continue":
		return c.ask(target, "chunky "+action+" "+body.World)
	case "cancel":
		// el panel ya pregunto si estaba seguro
		answer, err := c.ask(target, "chunky cancel "+body.World)
		if err != nil || !answer.Confirm {
			return answer, err
		}
		return c.ask(target, "chunky confirm")
	case "confirm":
		return c.ask(target, "chunky confirm")
	}
	return nil, i18n.NewError(CodeInvalid, nil)
}

// ask manda un comando y espera lo que conteste
func (c *Chunky) ask(target integration.Target, command string) (Answer, error) {
	var last uint64
	if lines := target.Servers.Logs(target.Name, 0); len(lines) > 0 {
		last = lines[len(lines)-1].Seq
	}
	if err := target.Servers.Send(target.Name, command); err != nil {
		return Answer{}, err
	}
	for deadline := time.Now().Add(c.answerTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		for _, line := range target.Servers.Logs(target.Name, last) {
			last = line.Seq
			// los avances de las tareas que siguen corriendo no son la respuesta
			if text, ok := message(line.Text); ok && !progressLine.MatchString(text) {
				return Answer{Message: text, Confirm: strings.Contains(text, "chunky confirm")}, nil
			}
		}
	}
	return Answer{}, i18n.NewError(CodeNoAnswer, nil)
}

// un jugador podria escribir lo mismo en el chat, pero su nombre va antes
var prefix = regexp.MustCompile(`^[^<]*?\[Chunky\] (.*)$`)

func message(line string) (string, bool) {
	if !strings.Contains(line, "[Chunky]") {
		return "", false
	}
	match := prefix.FindStringSubmatch(supervisor.PlainText(line))
	if match == nil {
		return "", false
	}
	return match[1], true
}

// progressLine lee "Processed: 378 chunks (1.06%), ETA: 0:40:20, Rate: 14.6
// cps" sin mirar las palabras, porque Chunky habla varios idiomas. la que avisa
// que termino es igual, pero sin nada despues del tiempo
var progressLine = regexp.MustCompile(`(\d+)\D+?\(\s*(\d+(?:[.,]\d+)?)\s*[%٪]\s*\).*?(\d+):(\d+):(\d+)(?:\D+(\d+(?:[.,]\d+)?))?`)

type progress struct {
	at       time.Time
	chunks   int64
	percent  float64
	left     int64
	rate     float64
	finished bool
	// si despues dijo otra cosa de ese mundo, como que lo pauso
	stopped bool
}

// readConsole es lo ultimo que dijo de cada mundo desde que arranco el servidor
func readConsole(lines []supervisor.Line, names []string, since time.Time) (found map[string]progress, restart bool) {
	// primero los largos: "world" tambien esta en "world_nether"
	names = slices.Clone(names)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })

	found = map[string]progress{}
	for _, line := range lines {
		if line.Time.Before(since) {
			continue
		}
		text, ok := message(line.Text)
		if !ok {
			continue
		}
		if strings.Contains(text, "pause-when-empty-seconds") {
			restart = true
			continue
		}
		index := slices.IndexFunc(names, func(name string) bool { return strings.Contains(text, name) })
		if index < 0 {
			continue
		}
		name := names[index]
		// el nombre puede tener numeros
		match := progressLine.FindStringSubmatch(strings.Replace(text, name, "", 1))
		if match == nil {
			if last, ok := found[name]; ok && !last.finished {
				last.stopped = true
				found[name] = last
			} else {
				// empezo otra despues de terminar
				delete(found, name)
			}
			continue
		}
		found[name] = progress{
			at: line.Time, chunks: integer(match[1]), percent: decimal(match[2]),
			left: integer(match[3])*3600 + integer(match[4])*60 + integer(match[5]), rate: decimal(match[6]), finished: match[6] == "",
		}
	}
	return found, restart
}

func integer(text string) int64 {
	value, _ := strconv.ParseInt(text, 10, 64)
	return value
}

func decimal(text string) float64 {
	value, _ := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	return value
}

// dataDirs son las carpetas de Chunky como plugin y como mod
var dataDirs = []string{filepath.Join("plugins", "Chunky"), filepath.Join("config", "chunky")}

type savedTask struct {
	shape           string
	radius, radiusZ int64
	chunks          int64
	cancelled       bool
}

// total son los chunks del cuadrado que recorre. en un circulo tambien cuenta
// las esquinas, aunque se las salta
func (t savedTask) total() int64 { return side(t.radius) * side(t.radiusZ) }

func side(radius int64) int64 { return (radius+15)/16*2 + 1 }

// done es que termino. Chunky la guarda como cancelada en los dos casos
func (t savedTask) done() bool { return t.cancelled && t.chunks > 0 && t.chunks >= t.total() }

func savedTasks(instanceDir string) map[string]savedTask {
	tasks := map[string]savedTask{}
	for _, dir := range dataDirs {
		root := filepath.Join(instanceDir, dir, "tasks")
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".properties" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			values := map[string]string{}
			for line := range strings.Lines(string(data)) {
				if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
					values[key] = value
				}
			}
			if name := values["world"]; name != "" {
				task := savedTask{shape: values["shape"], radius: int64(decimal(values["radius"])), chunks: integer(values["chunks"]), cancelled: values["cancelled"] == "true"}
				task.radiusZ = task.radius
				if z := values["radius-z"]; z != "" {
					task.radiusZ = int64(decimal(z))
				}
				tasks[name] = task
			}
			return nil
		})
	}
	return tasks
}

type settings struct {
	silent bool
	// cada cuantos segundos avisa el avance
	interval int64
}

// staleAfter es cuanto puede pasar sin avisos antes de darla por parada
func (s settings) staleAfter() time.Duration {
	return time.Duration(max(s.interval, 1)*2+10) * time.Second
}

var (
	silentSetting   = regexp.MustCompile(`(?m)^\s*"?silent"?\s*:\s*true`)
	intervalSetting = regexp.MustCompile(`(?m)^\s*"?update-?[iI]nterval"?\s*:\s*(\d+)`)
)

func readSettings(instanceDir string) settings {
	found := settings{interval: 1}
	for _, path := range []string{filepath.Join(dataDirs[0], "config.yml"), filepath.Join(dataDirs[1], "config.json")} {
		data, err := os.ReadFile(filepath.Join(instanceDir, path))
		if err != nil {
			continue
		}
		found.silent = found.silent || silentSetting.Match(data)
		if match := intervalSetting.FindSubmatch(data); match != nil {
			found.interval = max(found.interval, integer(string(match[1])))
		}
	}
	return found
}

// un nombre que va dentro de un comando no puede llevar espacios
var worldName = regexp.MustCompile(`^[A-Za-z0-9_.:/-]+$`)

// worlds son los mundos que se pueden generar, con el nombre que les da Chunky:
// el de su carpeta si es un plugin, y el de la dimension si es un mod
func worlds(instanceDir string, plugin bool) []string {
	main := world.Dir(instanceDir)
	var found []string
	if plugin {
		base := filepath.Base(main)
		found = []string{base, base + "_nether", base + "_the_end"}
		// los que crean otros plugins, como Multiverse
		levels, _ := filepath.Glob(filepath.Join(instanceDir, "*", "level.dat"))
		for _, level := range levels {
			found = append(found, filepath.Base(filepath.Dir(level)))
		}
	} else {
		found = []string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"}
		// las dimensiones que suman los mods
		dimensions, _ := filepath.Glob(filepath.Join(main, "dimensions", "*", "*"))
		for _, dir := range dimensions {
			found = append(found, filepath.Base(filepath.Dir(dir))+":"+filepath.Base(dir))
		}
	}
	unique := []string{}
	for _, name := range found {
		if worldName.MatchString(name) && !slices.Contains(unique, name) {
			unique = append(unique, name)
		}
	}
	return unique
}
