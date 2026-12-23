package schedule

import (
	"errors"
	"testing"
	"time"
)

func TestNextAtAnHour(t *testing.T) {
	// un miercoles
	now := time.Date(2026, 12, 23, 4, 0, 0, 0, time.Local)
	for name, test := range map[string]struct {
		task Task
		want time.Time
	}{
		"mas tarde hoy":          {Task{At: "04:30"}, time.Date(2026, 12, 23, 4, 30, 0, 0, time.Local)},
		"justo ahora ya corrio":  {Task{At: "04:00"}, time.Date(2026, 12, 24, 4, 0, 0, 0, time.Local)},
		"solo los lunes":         {Task{At: "05:00", Days: []time.Weekday{time.Monday}}, time.Date(2026, 12, 28, 5, 0, 0, 0, time.Local)},
		"el mismo dia, en siete": {Task{At: "03:00", Days: []time.Weekday{time.Wednesday}}, time.Date(2026, 12, 30, 3, 0, 0, 0, time.Local)},
	} {
		if got := test.task.Next(now); !got.Equal(test.want) {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}

func TestNextEvery(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
	task := Task{Every: 60, Since: now.Add(-30 * time.Minute)}
	if got := task.Next(now); !got.Equal(now.Add(30 * time.Minute)) {
		t.Errorf("got %v", got)
	}
	task.Last = &Result{Time: now.Add(-10 * time.Minute)}
	if got := task.Next(now); !got.Equal(now.Add(50 * time.Minute)) {
		t.Errorf("cuenta desde la ultima: %v", got)
	}
	task.Last.Time = now.Add(1000 * time.Hour)
	if got := task.Next(now); !got.Equal(now.Add(time.Hour)) {
		t.Errorf("con la hora de la maquina corregida: %v", got)
	}
}

func TestClean(t *testing.T) {
	for name, task := range map[string]Task{
		"sin cuando":                 {Action: ActionBackup},
		"las dos":                    {Action: ActionBackup, Every: 60, At: "04:00"},
		"muy seguido":                {Action: ActionBackup, Every: 1},
		"hora mala":                  {Action: ActionBackup, At: "24:00"},
		"dia malo":                   {Action: ActionBackup, At: "04:00", Days: []time.Weekday{7}},
		"accion desconocida":         {Action: "borrar", Every: 60},
		"comando vacio":              {Action: ActionCommand, Every: 60, Command: " "},
		"mensaje en dos lineas":      {Action: ActionRestart, Every: 60, Warn: 5, Message: "hola\nstop"},
		"dos comandos":               {Action: ActionCommand, Every: 60, Command: "say a\nstop"},
		"avisa antes de la anterior": {Action: ActionRestart, Every: 10, Warn: 10},
	} {
		if task.Clean() == nil {
			t.Errorf("%s: deberia rechazarla", name)
		}
	}
	task := Task{Action: ActionBackup, Command: "op alguien", Warn: 5, At: "04:00", Days: []time.Weekday{6, 0, 6, 1, 2, 3, 4, 5}}
	if err := task.Clean(); err != nil || task.Command != "" || task.Warn != 0 || task.Days != nil {
		t.Errorf("got %+v, %v", task, err)
	}
}

func TestUpdateKeepsWhatWasThereOnError(t *testing.T) {
	dir := t.TempDir()
	if plan, err := Load(dir); err != nil || len(plan.Tasks) != 0 || plan.Keep() != DefaultKeepBackups {
		t.Fatalf("got %+v, %v", plan, err)
	}
	if _, err := Update(dir, func(p *Plan) error {
		p.Tasks = append(p.Tasks, Task{ID: "a", Action: ActionBackup, Every: 60})
		return p.SetKeep(0)
	}); err != nil {
		t.Fatal(err)
	}
	_, _ = Update(dir, func(p *Plan) error { p.Tasks = nil; return errors.New("no") })
	plan, err := Load(dir)
	if err != nil || plan.Find("a") == nil || plan.Keep() != 0 || plan.Find("b") != nil {
		t.Errorf("got %+v, %v", plan, err)
	}
}
