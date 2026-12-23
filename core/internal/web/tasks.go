package web

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/schedule"
	"minecraft-manager/internal/supervisor"
)

// taskNeeds es lo que hay que poder hacer a mano para programarlo
var taskNeeds = map[schedule.Action]permission{
	schedule.ActionBackup:  permBackups,
	schedule.ActionRestart: permRestart,
	schedule.ActionStart:   permStart,
	schedule.ActionStop:    permStop,
	schedule.ActionCommand: permConsoleSend,
}

const (
	taskTick = 2 * time.Second
	// si la maquina estuvo suspendida, una de las 4:00 no corre a las 9:00
	taskLateness = 10 * time.Minute
	// cuanto espera una tarea a que termine otra cosa, como una copia larga
	taskPatience = 30 * time.Minute
)

// taskRunner hace lo programado cuando llega la hora. las tareas se leen del
// disco en cada vuelta: solo se acuerda de cuando le toca a cada una
type taskRunner struct {
	s        *Server
	patience time.Duration

	mu      sync.Mutex
	pending map[taskKey]*pendingTask
	// las de una misma instancia van de a una
	turns map[string]*sync.Mutex
}

type taskKey struct{ instance, id string }

type pendingTask struct {
	task schedule.Task
	due  time.Time
	// el ultimo aviso que se dio en el chat, por cuanto faltaba
	warned  time.Duration
	running bool
}

func newTaskRunner(s *Server) *taskRunner {
	return &taskRunner{s: s, patience: taskPatience, pending: map[taskKey]*pendingTask{}, turns: map[string]*sync.Mutex{}}
}

// RunTasks hace lo programado de todas las instancias hasta que se cancele
func (s *Server) RunTasks(ctx context.Context) {
	ticker := time.NewTicker(taskTick)
	defer ticker.Stop()
	for {
		s.tasks.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// firstDue es cuando corre. una atrasada va enseguida, pero antes avisa
func firstDue(task schedule.Task, now time.Time) time.Time {
	due := task.Next(now)
	if soonest := now.Add(time.Duration(task.Warn) * time.Minute); task.Every > 0 && due.Before(soonest) {
		return soonest
	}
	return due
}

func (t *taskRunner) tick(ctx context.Context, now time.Time) {
	names, err := instance.GetAvailableInstances()
	if err != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	seen := map[taskKey]bool{}
	for _, name := range names {
		plan, err := schedule.Load(instance.Dir(name))
		if err != nil {
			continue
		}
		for _, task := range plan.Tasks {
			// el archivo se puede haber editado a mano
			if !task.Enabled || task.Clean() != nil {
				continue
			}
			key := taskKey{name, task.ID}
			seen[key] = true
			next := t.pending[key]
			if next == nil || (!next.running && !next.task.SameTiming(task)) {
				next = &pendingTask{due: firstDue(task, now)}
				t.pending[key] = next
			}
			if next.running {
				continue
			}
			next.task = task
			if now.Sub(next.due) > taskLateness {
				next.due, next.warned = firstDue(task, now), 0
			}
			if now.Before(next.due) {
				t.warn(name, next, now)
				continue
			}
			next.running = true
			go t.run(ctx, key, task, next.due)
		}
	}
	for key, next := range t.pending {
		if !seen[key] && !next.running {
			delete(t.pending, key)
		}
	}
}

// warn avisa en el chat cuanto falta: con la anticipacion elegida, un minuto
// antes y diez segundos antes
func (t *taskRunner) warn(name string, next *pendingTask, now time.Time) {
	left := next.due.Sub(now)
	ahead := time.Duration(next.task.Warn) * time.Minute
	if left > ahead || t.s.servers.Status(name).State != supervisor.StateRunning {
		return
	}
	stage := ahead
	for _, each := range []time.Duration{time.Minute, 10 * time.Second} {
		if left <= each && each < stage {
			stage = each
		}
	}
	if next.warned != 0 && stage >= next.warned {
		return
	}
	next.warned = stage

	_ = t.s.servers.Send(name, "say "+warning(next.task, left))
}

// warning es el aviso para el chat. en uno propio, {tiempo} o {time} se cambia
// por lo que falta
func warning(task schedule.Task, left time.Duration) string {
	unit, count := "seconds", int(left.Round(time.Second)/time.Second)
	if left > 90*time.Second {
		unit, count = "minutes", int(left.Round(time.Minute)/time.Minute)
	} else if left > 30*time.Second {
		unit = "minute"
	}
	remaining := i18n.T(task.Language, "task.time_"+unit, i18n.Params{"count": count})
	if task.Message != "" {
		return strings.NewReplacer("{tiempo}", remaining, "{time}", remaining).Replace(task.Message)
	}
	return i18n.T(task.Language, "task."+string(task.Action)+"_in", i18n.Params{"time": remaining})
}

// run hace una tarea y anota como le fue
func (t *taskRunner) run(ctx context.Context, key taskKey, task schedule.Task, due time.Time) {
	t.mu.Lock()
	turn := t.turns[key.instance]
	if turn == nil {
		turn = &sync.Mutex{}
		t.turns[key.instance] = turn
	}
	t.mu.Unlock()

	turn.Lock()
	result := schedule.Result{Time: due}
	var err error
	result.State, err = t.perform(ctx, key.instance, task)
	turn.Unlock()

	if err != nil {
		_, body := toAPIError(err, task.Language)
		result.Error = body.Message
	}
	if result.State != "" {
		_, _ = schedule.Update(instance.Dir(key.instance), func(plan *schedule.Plan) error {
			current := plan.Find(key.id)
			if current == nil {
				// la borraron mientras corria
				return os.ErrNotExist
			}
			current.Last = &result
			return nil
		})
	}
	// una copia que falla ya avisa por su cuenta
	if result.State == schedule.StateFailed && task.Action != schedule.ActionBackup {
		t.s.hub.publishAlert(key.instance, integration.Alert{Code: "task.failed", Params: map[string]any{"action": task.Action, "error": result.Error}})
	}

	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	next := t.pending[key]
	next.running, next.warned = false, 0
	// no se lee del disco: si no se pudo anotar, correria en cada vuelta
	task.Last = &result
	next.due = firstDue(task, now)
}

// perform hace lo de la tarea. sin estado es que ya no habia que hacerla
func (t *taskRunner) perform(ctx context.Context, name string, task schedule.Task) (schedule.State, error) {
	s := t.s
	for deadline := time.Now().Add(t.patience); ; {
		// la pudieron quitar o cambiar mientras esperaba
		plan, err := schedule.Load(instance.Dir(name))
		if err != nil {
			return schedule.StateFailed, err
		}
		current := plan.Find(task.ID)
		if ctx.Err() != nil || current == nil || current.Clean() != nil || !current.Enabled || current.Action != task.Action || current.Command != task.Command || !current.SameTiming(task) {
			return "", nil
		}

		state := s.servers.Status(name).State
		switch {
		case task.Action == schedule.ActionCommand && state == supervisor.StateRunning:
			// no hace falta esperar a que termine una copia
			return outcome(s.servers.Send(name, task.Command))
		case s.jobs.busy(name) || (isActive(state) && state != supervisor.StateRunning):
			if time.Now().After(deadline) {
				return schedule.StateBusy, nil
			}
			select {
			case <-ctx.Done():
				return "", nil
			case <-time.After(time.Second):
			}
			continue
		case state != supervisor.StateRunning && task.Action != schedule.ActionStart && task.Action != schedule.ActionBackup:
			return schedule.StateNotRunning, nil
		case state == supervisor.StateRunning && task.Action == schedule.ActionStart:
			return schedule.StateAlreadyRunning, nil
		}
		if state != supervisor.StateRunning {
			if _, held := lock.HeldBy(instance.Dir(name)); held {
				// la esta usando el menu de consola
				return schedule.StateBusy, nil
			}
		}

		switch task.Action {
		case schedule.ActionStart:
			return outcome(s.servers.Start(name, supervisor.StartOptions{}))
		case schedule.ActionStop:
			return outcome(s.servers.Stop(name))
		case schedule.ActionRestart:
			return outcome(s.servers.Restart(name, supervisor.StartOptions{}))
		}
		return t.backup(name, task, state == supervisor.StateRunning)
	}
}

func outcome(err error) (schedule.State, error) {
	if err != nil {
		return schedule.StateFailed, err
	}
	return schedule.StateDone, nil
}

func (t *taskRunner) backup(name string, task schedule.Task, live bool) (schedule.State, error) {
	if store := t.s.backups(name); !live && store.Exists() {
		// con el servidor apagado serian todas iguales, y empujarian a las viejas
		if err := t.s.needBackupTool(nil); err != nil {
			return schedule.StateFailed, err
		}
		if changed, err := store.Changed(instance.Dir(name)); err == nil && !changed {
			return schedule.StateUnchanged, nil
		}
	}
	job, err := t.s.startBackup(name, "backup-auto", task.Language, backup.CreateOptions{Kind: backup.KindScheduled})
	if err != nil {
		return schedule.StateFailed, err
	}
	if finished := t.s.jobs.wait(job); finished.Error != nil {
		return schedule.StateFailed, i18n.NewError(finished.Error.Code, finished.Error.Params)
	}
	return schedule.StateDone, nil
}

// next es cuando corre una tarea, o la hora cero si esta apagada
func (t *taskRunner) next(name string, task schedule.Task) time.Time {
	if !task.Enabled {
		return time.Time{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if next := t.pending[taskKey{name, task.ID}]; next != nil && next.task.SameTiming(task) {
		return next.due
	}
	return firstDue(task, time.Now())
}

func (t *taskRunner) nextBackup(name string, plan schedule.Plan) time.Time {
	var soonest time.Time
	for _, task := range plan.Tasks {
		if next := t.next(name, task); task.Action == schedule.ActionBackup && !next.IsZero() && (soonest.IsZero() || next.Before(soonest)) {
			soonest = next
		}
	}
	return soonest
}

// taskView es una tarea como la ve el panel
type taskView struct {
	schedule.Task
	Next time.Time `json:"next,omitzero"`
}

func (s *Server) respondTasks(w http.ResponseWriter, name string, plan schedule.Plan) {
	views := make([]taskView, 0, len(plan.Tasks))
	for _, task := range plan.Tasks {
		views = append(views, taskView{task, s.tasks.next(name, task)})
	}
	// las horas son las de esta maquina, que puede estar en otro lado
	_, offset := time.Now().Zone()
	writeJSON(w, http.StatusOK, map[string]any{"tasks": views, "utcOffset": offset / 60})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	plan, err := schedule.Load(summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.respondTasks(w, summary.Name, plan)
}

// changeTasks cambia las tareas de la instancia de la request
func (s *Server) changeTasks(w http.ResponseWriter, r *http.Request, change func(*schedule.Plan) error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	plan, err := schedule.Update(summary.Dir, change)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.respondTasks(w, summary.Name, plan)
}

func canSchedule(r *http.Request, action schedule.Action) error {
	if needed, known := taskNeeds[action]; known && !who(r).can(r.PathValue("name"), needed) {
		return i18n.NewError(codeForbidden, nil)
	}
	return nil
}

// readTask lee la tarea que manda el panel. los datos que lleva el programa los
// pone quien la guarda
func readTask(w http.ResponseWriter, r *http.Request) (schedule.Task, error) {
	var body struct {
		Action  schedule.Action `json:"action"`
		Command string          `json:"command"`
		Enabled bool            `json:"enabled"`
		Every   int             `json:"every"`
		At      string          `json:"at"`
		Days    []time.Weekday  `json:"days"`
		Warn    int             `json:"warn"`
		Message string          `json:"message"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return schedule.Task{}, err
	}
	task := schedule.Task{
		Action: body.Action, Command: body.Command, Enabled: body.Enabled, Every: body.Every, At: body.At,
		Days: body.Days, Warn: body.Warn, Message: body.Message, Since: time.Now().Truncate(time.Second), Language: languageOf(r),
	}
	if err := task.Clean(); err != nil {
		return schedule.Task{}, err
	}
	return task, canSchedule(r, task.Action)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	task, err := readTask(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	task.ID = randomToken(8)
	s.changeTasks(w, r, func(plan *schedule.Plan) error {
		plan.Tasks = append(plan.Tasks, task)
		return nil
	})
}

func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	task, err := readTask(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.changeTasks(w, r, func(plan *schedule.Plan) error {
		before := plan.Find(r.PathValue("task"))
		if before == nil {
			return i18n.NewError(codeTaskNotFound, nil)
		}
		if err := canSchedule(r, before.Action); err != nil {
			return err
		}
		task.ID = before.ID
		if task.Action == before.Action {
			task.Last = before.Last
		}
		// si no cambio cuando corre, no se empieza a contar de nuevo
		since := task.Since
		task.Since = before.Since
		if !task.SameTiming(*before) || !before.Enabled {
			task.Since = since
		}
		*before = task
		return nil
	})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("task")
	s.changeTasks(w, r, func(plan *schedule.Plan) error {
		task := plan.Find(id)
		if task == nil {
			return i18n.NewError(codeTaskNotFound, nil)
		}
		if err := canSchedule(r, task.Action); err != nil {
			return err
		}
		plan.Tasks = slices.DeleteFunc(plan.Tasks, func(each schedule.Task) bool { return each.ID == id })
		return nil
	})
}
