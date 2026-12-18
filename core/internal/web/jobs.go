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
}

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
// en curso. language es el idioma en que queda el mensaje del error
func (j *jobs) start(instance, kind, language string, work func() error) (Job, error) {
	j.mu.Lock()
	if _, busy := j.running[instance]; busy {
		j.mu.Unlock()
		return Job{}, i18n.NewError(codeInstanceBusy, i18n.Params{"name": instance})
	}
	job := &Job{ID: randomToken(8), Instance: instance, Kind: kind, State: jobRunning, StartedAt: time.Now()}
	j.byID[job.ID] = job
	j.running[instance] = job.ID
	snapshot := *job
	j.mu.Unlock()

	j.notify(snapshot)

	go func() {
		err := work()

		j.mu.Lock()
		job.FinishedAt = time.Now()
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
