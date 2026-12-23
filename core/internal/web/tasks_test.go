package web

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/schedule"
	"minecraft-manager/internal/supervisor"
)

const tasksPath = "/api/instances/mia/tasks"

// saveTask deja una tarea en el disco, como si se hubiera creado hace un rato
func saveTask(t *testing.T, task schedule.Task) {
	t.Helper()
	task.Enabled, task.Language = true, "es"
	if _, err := schedule.Update(instance.Dir("mia"), func(plan *schedule.Plan) error {
		plan.Tasks = []schedule.Task{task}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func lastResult(t *testing.T) *schedule.Result {
	t.Helper()
	plan, err := schedule.Load(instance.Dir("mia"))
	if err != nil {
		t.Fatal(err)
	}
	return plan.Tasks[0].Last
}

// settle espera a que termine lo que lanzo una vuelta
func settle(t *testing.T, panel *Server) {
	t.Helper()
	for range 200 {
		panel.tasks.mu.Lock()
		running := false
		for _, each := range panel.tasks.pending {
			running = running || each.running
		}
		panel.tasks.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la tarea no termino")
}

func TestARestartWarnsAndThenRuns(t *testing.T) {
	panel, servers, _, _ := withBackups(t)
	servers.states["mia"] = supervisor.StateRunning
	now := time.Now()
	saveTask(t, schedule.Task{ID: "r", Action: schedule.ActionRestart, Every: 60, Warn: 5, Since: now})

	ctx := context.Background()
	due := now.Add(time.Hour)
	for _, left := range []time.Duration{time.Hour, 5 * time.Minute, 4 * time.Minute, time.Minute, 50 * time.Second, 10 * time.Second, 5 * time.Second} {
		panel.tasks.tick(ctx, due.Add(-left))
	}
	want := []string{
		"mia: say El servidor se reinicia en 5 minutos.",
		"mia: say El servidor se reinicia en 1 minuto.",
		"mia: say El servidor se reinicia en 10 segundos.",
	}
	if !slices.Equal(servers.commands, want) {
		t.Errorf("got %q", servers.commands)
	}
	if lastResult(t) != nil {
		t.Error("todavia no tocaba")
	}
	panel.tasks.tick(ctx, due)
	settle(t, panel)
	if last := lastResult(t); last == nil || last.State != schedule.StateDone || !last.Time.Equal(due) {
		t.Errorf("got %+v", last)
	}
}

func TestAWarningCanHaveItsOwnMessage(t *testing.T) {
	task := schedule.Task{Action: schedule.ActionStop, Language: "es", Message: "¡Nos vamos en {tiempo}!"}
	if got := warning(task, 5*time.Minute); got != "¡Nos vamos en 5 minutos!" {
		t.Errorf("got %q", got)
	}
	task.Message, task.Language = "Bye in {time}", "en"
	if got := warning(task, time.Minute); got != "Bye in 1 minute" {
		t.Errorf("got %q", got)
	}
	task.Message = ""
	if got := warning(task, 10*time.Second); got != "The server shuts down in 10 seconds." {
		t.Errorf("got %q", got)
	}
}

func TestTasksSkipWhatDoesNotApply(t *testing.T) {
	panel, servers, _, fake := withBackups(t)
	long := time.Now().Add(-time.Hour)
	run := func(task schedule.Task) schedule.State {
		t.Helper()
		task.ID, task.Every, task.Since = randomToken(4), 30, long
		saveTask(t, task)
		panel.tasks.tick(context.Background(), time.Now())
		settle(t, panel)
		if last := lastResult(t); last != nil {
			return last.State
		}
		return ""
	}
	for _, task := range []schedule.Task{
		{Action: schedule.ActionRestart}, {Action: schedule.ActionStop}, {Action: schedule.ActionCommand, Command: "say hola"},
	} {
		if got := run(task); got != schedule.StateNotRunning {
			t.Errorf("%s: got %q", task.Action, got)
		}
	}
	if len(servers.commands) != 0 || servers.states["mia"] != "" {
		t.Errorf("no deberia tocar nada: %v %v", servers.commands, servers.states)
	}

	if got := run(schedule.Task{Action: schedule.ActionBackup}); got != schedule.StateDone || fake.options[0].Kind != backup.KindScheduled {
		t.Errorf("got %q %+v", got, fake.options)
	}
	fake.unchanged = true
	if got := run(schedule.Task{Action: schedule.ActionBackup}); got != schedule.StateUnchanged || len(fake.options) != 1 {
		t.Errorf("got %q", got)
	}

	if got := run(schedule.Task{Action: schedule.ActionStart}); got != schedule.StateDone {
		t.Errorf("got %q", got)
	}
	if got := run(schedule.Task{Action: schedule.ActionStart}); got != schedule.StateAlreadyRunning {
		t.Errorf("got %q", got)
	}
	if got := run(schedule.Task{Action: schedule.ActionCommand, Command: "say hola"}); got != schedule.StateDone || !slices.Contains(servers.commands, "mia: say hola") {
		t.Errorf("got %q %v", got, servers.commands)
	}
	// el servidor no confirma que guardo
	if got := run(schedule.Task{Action: schedule.ActionBackup}); got != schedule.StateFailed || lastResult(t).Error == "" {
		t.Errorf("got %q", got)
	}
}

func TestALateHourIsNotRun(t *testing.T) {
	panel, servers, _, _ := withBackups(t)
	servers.states["mia"] = supervisor.StateRunning
	now := time.Date(2026, 12, 23, 3, 0, 0, 0, time.Local)
	saveTask(t, schedule.Task{ID: "c", Action: schedule.ActionCommand, Command: "say hola", At: "04:00"})
	panel.tasks.tick(context.Background(), now)
	// la maquina estuvo suspendida
	panel.tasks.tick(context.Background(), now.Add(6*time.Hour))
	settle(t, panel)
	if len(servers.commands) != 0 {
		t.Errorf("got %v", servers.commands)
	}
	panel.tasks.tick(context.Background(), now.Add(25*time.Hour))
	settle(t, panel)
	if len(servers.commands) != 1 {
		t.Errorf("al otro dia si: %v", servers.commands)
	}
}

func TestTasksAPI(t *testing.T) {
	_, _, c, _ := withBackups(t)
	task := map[string]any{"action": "backup", "enabled": true, "every": 60}
	status, body := c.do("POST", tasksPath, task)
	if status != http.StatusOK || len(body["tasks"].([]any)) != 1 {
		t.Fatalf("got %d %v", status, body)
	}
	created := body["tasks"].([]any)[0].(map[string]any)
	id := created["id"].(string)
	if created["next"] == nil {
		t.Error("falta cuando corre")
	}
	if _, body := c.do("GET", "/api/instances/mia/backups", nil); body["next"] != created["next"] {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("POST", tasksPath, map[string]any{"action": "backup", "every": 1}); status != http.StatusBadRequest || errorCode(body) != schedule.CodeInvalid {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("PUT", tasksPath+"/otra", task); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}

	// programar algo pide poder hacerlo a mano, y tambien cambiar lo de otro
	other := c.user("ana", map[string]any{"mia": c.role("Tareas", permTasks, permRestart)})
	command := map[string]any{"action": "command", "command": "op ana", "enabled": true, "every": 60}
	restart := map[string]any{"action": "restart", "enabled": true, "at": "04:00", "warn": 5}
	for _, each := range []struct {
		method, path string
		body         any
		want         int
	}{
		{"POST", tasksPath, command, http.StatusForbidden},
		{"POST", tasksPath, restart, http.StatusOK},
		{"PUT", tasksPath + "/" + id, restart, http.StatusForbidden},
		{"DELETE", tasksPath + "/" + id, nil, http.StatusForbidden},
	} {
		if status, body := other.do(each.method, each.path, each.body); status != each.want {
			t.Errorf("%s %s: got %d %v", each.method, each.path, status, body)
		}
	}

	task["enabled"] = false
	if _, body = c.do("PUT", tasksPath+"/"+id, task); body["tasks"].([]any)[0].(map[string]any)["next"] != nil {
		t.Errorf("apagada no tiene proxima: %v", body)
	}
	if _, body = c.do("DELETE", tasksPath+"/"+id, nil); len(body["tasks"].([]any)) != 1 {
		t.Errorf("got %v", body)
	}
}
