package web

import (
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
)

type jobState string

const (
	jobRunning   jobState = "running"
	jobSucceeded jobState = "succeeded"
	jobFailed    jobState = "failed"
)

// Job es una tarea larga sobre una instancia, como instalar un loader o
// descargar Java: la request responde al toque y el resultado llega despues
type Job struct {
	ID         string    `json:"id"`
	Instance   string    `json:"instance"`
	Kind       string    `json:"kind"`
	State      jobState  `json:"state"`
	Error      *apiError `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
	// lo que se esta descargando, mientras haya una descarga en curso
	Progress *JobProgress `json:"progress,omitempty"`
	// se cierra al terminar
	done chan struct{}
}

// JobProgress es el avance de la descarga en curso de una tarea
type JobProgress struct {
	File  string `json:"file"`
	Read  int64  `json:"read"`
	Total int64  `json:"total"`
}

// reportEvery limita cuantos avisos de progreso salen por segundo hacia el
// navegador: las descargas avisan cada decima de segundo
const reportEvery = 400 * time.Millisecond

type jobs struct {
	mu   sync.Mutex
	byID map[string]*Job
	// la tarea en curso de cada instancia: una a la vez
	running map[string]string
	notify  func(Job)
}

func newJobs(notify func(Job)) *jobs {
	return &jobs{byID: map[string]*Job{}, running: map[string]string{}, notify: notify}
}

// start lanza work en segundo plano, salvo que la instancia ya tenga una tarea
// en curso. work recibe report, para contar el avance de lo que descarga.
// language es el idioma en que queda el mensaje del error
func (j *jobs) start(instance, kind, language string, work func(report func(JobProgress)) error) (Job, error) {
	j.mu.Lock()
	if _, busy := j.running[instance]; busy {
		j.mu.Unlock()
		return Job{}, i18n.NewError(codeInstanceBusy, i18n.Params{"name": instance})
	}
	job := &Job{ID: randomToken(8), Instance: instance, Kind: kind, State: jobRunning, StartedAt: time.Now(), done: make(chan struct{})}
	j.byID[job.ID] = job
	j.running[instance] = job.ID
	snapshot := *job
	j.mu.Unlock()

	j.notify(snapshot)

	var lastReport time.Time
	report := func(progress JobProgress) {
		j.mu.Lock()
		complete := progress.Total > 0 && progress.Read >= progress.Total
		if !complete && time.Since(lastReport) < reportEvery {
			j.mu.Unlock()
			return
		}
		lastReport = time.Now()
		job.Progress = &progress
		snapshot := *job
		j.mu.Unlock()
		j.notify(snapshot)
	}

	go func() {
		err := work(report)

		j.mu.Lock()
		job.FinishedAt = time.Now()
		job.Progress = nil
		if err != nil {
			_, body := toAPIError(err, language)
			job.State = jobFailed
			job.Error = &body
		} else {
			job.State = jobSucceeded
		}
		delete(j.running, instance)
		snapshot := *job
		j.mu.Unlock()

		close(job.done)
		j.notify(snapshot)
	}()
	return snapshot, nil
}

func (j *jobs) get(id string) (Job, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.byID[id]
	if !ok {
		return Job{}, false
	}
	return *job, true
}

// wait espera a que termine una tarea y devuelve como quedo
func (j *jobs) wait(job Job) Job {
	<-job.done
	finished, _ := j.get(job.ID)
	return finished
}

// current es la tarea en curso de la instancia, si tiene
func (j *jobs) current(instance string) (Job, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	id, ok := j.running[instance]
	if !ok {
		return Job{}, false
	}
	return *j.byID[id], true
}

func (j *jobs) busy(instance string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	_, ok := j.running[instance]
	return ok
}
