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

type Job struct {
	ID         string       `json:"id"`
	Instance   string       `json:"instance"`
	Kind       string       `json:"kind"`
	State      jobState     `json:"state"`
	Error      *apiError    `json:"error,omitempty"`
	Warning    *apiError    `json:"warning,omitempty"`
	StartedAt  time.Time    `json:"started_at"`
	FinishedAt time.Time    `json:"finished_at,omitzero"`
	Progress   *JobProgress `json:"progress,omitempty"`
	done       chan struct{}
}

type JobProgress struct {
	// en que va una actualizacion, que no es solo una descarga
	Step  string `json:"step,omitempty"`
	File  string `json:"file"`
	Read  int64  `json:"read"`
	Total int64  `json:"total"`
}

// reportEvery limita cuantos avisos de progreso salen por segundo hacia el
// navegador: las descargas avisan cada decima de segundo
const reportEvery = 400 * time.Millisecond

type jobs struct {
	mu      sync.Mutex
	byID    map[string]*Job
	running map[string]string
	notify  func(Job)
	frozen  bool
}

func newJobs(notify func(Job)) *jobs {
	return &jobs{byID: map[string]*Job{}, running: map[string]string{}, notify: notify}
}

// warned es lo que devuelve una tarea que termino, pero dejo algo para avisar
type warned struct{ error }

func (w warned) Unwrap() error { return w.error }

func (j *jobs) start(instance, kind, language string, work func(report func(JobProgress)) error) (Job, error) {
	j.mu.Lock()
	if j.frozen {
		j.mu.Unlock()
		return Job{}, i18n.NewError(codeUpdateRunning, nil)
	}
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
		sameStep := job.Progress != nil && job.Progress.Step == progress.Step
		if !complete && sameStep && time.Since(lastReport) < reportEvery {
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
		job.State = jobSucceeded
		if warning, ok := err.(warned); ok {
			_, body := toAPIError(warning.error, language)
			job.Warning = &body
		} else if err != nil {
			_, body := toAPIError(err, language)
			job.State = jobFailed
			job.Error = &body
		}
		delete(j.running, instance)
		snapshot := *job
		j.mu.Unlock()

		close(job.done)
		j.notify(snapshot)
	}()
	return snapshot, nil
}

// freeze no deja empezar otra tarea. da falso si hay alguna en curso ademas de la
// de own
func (j *jobs) freeze(own string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	for instance := range j.running {
		if instance != own {
			return false
		}
	}
	j.frozen = true
	return true
}

func (j *jobs) thaw() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.frozen = false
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

func (j *jobs) wait(job Job) Job {
	<-job.done
	finished, _ := j.get(job.ID)
	return finished
}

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
