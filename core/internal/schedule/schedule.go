// el paquete schedule guarda lo que una instancia hace sola, como reiniciarse o
// copiarse a una hora, y calcula cuando toca
package schedule

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"minecraft-manager/internal/i18n"
)

const CodeInvalid = "task.invalid"

// FileName es donde queda, en la carpeta de la instancia. no va en los backups:
// restaurar uno no tiene que cambiar lo que esta programado
const FileName = "msm_tasks.json"

// DefaultKeepBackups son las copias automaticas que se conservan de cada tipo
const DefaultKeepBackups = 10

// Action es lo que hace una tarea
type Action string

const (
	ActionBackup  Action = "backup"
	ActionRestart Action = "restart"
	ActionStart   Action = "start"
	ActionStop    Action = "stop"
	ActionCommand Action = "command"
)

var actions = []Action{ActionBackup, ActionRestart, ActionStart, ActionStop, ActionCommand}

// State es como termino una tarea la ultima vez
type State string

const (
	StateDone   State = "done"
	StateFailed State = "failed"
	// no hacia falta o no se podia, y no es un error
	StateNotRunning     State = "not-running"
	StateAlreadyRunning State = "already-running"
	StateUnchanged      State = "unchanged"
	StateBusy           State = "busy"
)

// Result es la ultima vez que toco una tarea
type Result struct {
	Time  time.Time `json:"time"`
	State State     `json:"state"`
	Error string    `json:"error,omitempty"`
}

// Task es algo que se hace cada tantos minutos (Every) o a una hora (At)
type Task struct {
	ID      string `json:"id"`
	Action  Action `json:"action"`
	Command string `json:"command,omitempty"`
	Enabled bool   `json:"enabled"`

	Every int `json:"every,omitempty"`
	// "04:30", en la hora de esta maquina
	At string `json:"at,omitempty"`
	// 0 es domingo. vacio es todos los dias
	Days []time.Weekday `json:"days,omitempty"`
	// con cuantos minutos de anticipacion se avisa en el chat
	Warn int `json:"warn,omitempty"`
	// lo que dice ese aviso. vacio es el del programa
	Message string `json:"message,omitempty"`

	// desde cuando se cuenta Every si todavia no corrio
	Since time.Time `json:"since"`
	// en que idioma se avisa a los jugadores: el de quien la guardo
	Language string  `json:"language,omitempty"`
	Last     *Result `json:"last,omitempty"`
}

const (
	minEvery   = 5
	maxEvery   = 30 * 24 * 60
	maxWarn    = 60
	maxCommand = 1000
	maxMessage = 200
	maxKeep    = 1000
)

var clock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// Clean revisa una tarea y le saca lo que no usa
func (t *Task) Clean() error {
	invalid := i18n.NewError(CodeInvalid, nil)
	t.Command = strings.TrimSpace(t.Command)
	if t.Action != ActionCommand {
		t.Command = ""
	} else if t.Command == "" || len(t.Command) > maxCommand || strings.ContainsAny(t.Command, "\r\n") {
		return invalid
	}
	if t.Action != ActionRestart && t.Action != ActionStop {
		t.Warn = 0
	}
	t.Message = strings.TrimSpace(t.Message)
	if t.Warn == 0 {
		t.Message = ""
	}
	if utf8.RuneCountInString(t.Message) > maxMessage || strings.ContainsFunc(t.Message, unicode.IsControl) {
		return invalid
	}
	if !slices.Contains(actions, t.Action) || t.Warn < 0 || t.Warn > maxWarn {
		return invalid
	}
	if t.At == "" {
		t.Days = nil
		if t.Every < minEvery || t.Every > maxEvery || t.Warn >= t.Every {
			return invalid
		}
		return nil
	}
	if t.Every != 0 || !clock.MatchString(t.At) {
		return invalid
	}
	t.Days = slices.Compact(slices.Sorted(slices.Values(t.Days)))
	if len(t.Days) > 0 && (t.Days[0] < time.Sunday || t.Days[len(t.Days)-1] > time.Saturday) {
		return invalid
	}
	if len(t.Days) == 7 {
		t.Days = nil
	}
	return nil
}

// SameTiming dice si las dos tocan en los mismos momentos
func (t Task) SameTiming(other Task) bool {
	return t.Every == other.Every && t.At == other.At && slices.Equal(t.Days, other.Days) && t.Since.Equal(other.Since)
}

// Next es cuando toca. una de Every puede dar un momento que ya paso, si el
// panel estuvo cerrado; una de At siempre da uno que todavia no llego
func (t Task) Next(now time.Time) time.Time {
	if t.At == "" {
		base := t.Since
		if t.Last != nil && t.Last.Time.After(base) {
			base = t.Last.Time
		}
		if base.After(now) {
			// cambiaron la hora de la maquina
			base = now
		}
		return base.Add(time.Duration(t.Every) * time.Minute)
	}
	at, err := time.Parse("15:04", t.At)
	if err != nil {
		return time.Time{}
	}
	year, month, day := now.Date()
	// el de hoy puede haber pasado: con 7 dias mas se llega al de la otra semana
	for offset := range 8 {
		next := time.Date(year, month, day+offset, at.Hour(), at.Minute(), 0, 0, now.Location())
		if next.After(now) && (len(t.Days) == 0 || slices.Contains(t.Days, next.Weekday())) {
			return next
		}
	}
	return time.Time{}
}

// Plan es todo lo programado de una instancia
type Plan struct {
	// cuantas copias automaticas de cada tipo se conservan. 0 es todas, y nil es
	// que nadie lo eligio
	KeepBackups *int   `json:"keep_backups,omitempty"`
	Tasks       []Task `json:"tasks"`
}

func (p Plan) Keep() int {
	if p.KeepBackups == nil {
		return DefaultKeepBackups
	}
	return *p.KeepBackups
}

// SetKeep elige cuantas copias automaticas se conservan
func (p *Plan) SetKeep(keep int) error {
	if keep < 0 || keep > maxKeep {
		return i18n.NewError(CodeInvalid, nil)
	}
	p.KeepBackups = &keep
	return nil
}

// Find busca una tarea por su ID, o da nil
func (p *Plan) Find(id string) *Task {
	index := slices.IndexFunc(p.Tasks, func(t Task) bool { return t.ID == id })
	if index < 0 {
		return nil
	}
	return &p.Tasks[index]
}

// el panel cambia las tareas mientras otras anotan como les fue
var mu sync.Mutex

// Load lee lo programado de una instancia. sin archivo no hay nada
func Load(dir string) (Plan, error) {
	mu.Lock()
	defer mu.Unlock()
	return load(dir)
}

func load(dir string) (Plan, error) {
	plan := Plan{Tasks: []Task{}}
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return plan, nil
	}
	if err != nil {
		return plan, err
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		return plan, err
	}
	if plan.Tasks == nil {
		plan.Tasks = []Task{}
	}
	return plan, nil
}

// Update cambia lo programado y lo guarda. si change da error no se cambia nada
func Update(dir string, change func(*Plan) error) (Plan, error) {
	mu.Lock()
	defer mu.Unlock()
	plan, err := load(dir)
	if err != nil {
		return plan, err
	}
	if err := change(&plan); err != nil {
		return plan, err
	}
	data, err := json.MarshalIndent(plan, "", "    ")
	if err != nil {
		return plan, err
	}
	// primero aparte: un corte a la mitad no tiene que perder las tareas
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path+".tmp", data, 0644); err != nil {
		return plan, err
	}
	return plan, os.Rename(path+".tmp", path)
}
