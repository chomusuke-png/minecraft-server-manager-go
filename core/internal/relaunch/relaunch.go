package relaunch

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/selfupdate"
)

// Err es que el panel cerro para abrir otra version
var Err = errors.New("reiniciar para actualizar")

// restartCode lo devuelve un panel vigilado para que lo vuelvan a abrir. es
// EX_TEMPFAIL, que ni Go ni el sistema usan por su cuenta
const restartCode = 75

const readyEnv = "MSM_READY_FILE"

// un antivirus puede tardar en dejar abrir un programa recien bajado
const readyTimeout = time.Minute

type State struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Old     string   `json:"old"`
	Servers []string `json:"servers"`
	Failed  bool     `json:"failed"`
}

func statePath() string { return approot.Path("panel_update.json") }

func Save(state State) error {
	data, err := json.MarshalIndent(state, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(), data, 0600)
}

func load() (State, bool) {
	var state State
	data, err := os.ReadFile(statePath())
	return state, err == nil && json.Unmarshal(data, &state) == nil
}

func supervised() bool { return os.Getenv(readyEnv) != "" }

// Opened avisa que el panel ya atiende: desde ahi no se vuelve a la version
// anterior. ok es falso si no se abrio por una actualizacion
func Opened() (state State, ok bool) {
	state, ok = load()
	_ = os.Remove(statePath())
	if !supervised() {
		return State{}, false
	}
	_ = os.WriteFile(os.Getenv(readyEnv), nil, 0600)
	return state, ok
}

// ParentGone se cierra cuando muere o termina quien abrio este panel. sin eso, al
// matar al primero este quedaria corriendo sin que nadie lo vea
func ParentGone() <-chan struct{} {
	gone := make(chan struct{})
	if supervised() {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(gone)
		}()
	}
	return gone
}

// Again abre la version nueva y devuelve con que codigo salir. el proceso viejo se
// queda esperando: si terminara, la consola y systemd darian el panel por cerrado
func Again() int {
	if supervised() {
		return restartCode
	}
	self, err := selfupdate.Executable()
	if err != nil {
		logx.Error("No se pudo volver a abrir el panel: %v", err)
		return 1
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	return keepOpen(self, os.Args[1:], signals, readyTimeout)
}

func keepOpen(self string, args []string, signals <-chan os.Signal, timeout time.Duration) int {
	for {
		state, updating := load()
		code, opened := open(self, args, signals, timeout)
		if !opened && updating && !state.Failed && state.Old != "" {
			logx.Error("La versión %s no pudo abrir: se vuelve a la %s.", state.To, state.From)
			if err := selfupdate.Restore(self, state.Old); err != nil {
				logx.Error("No se pudo volver a la versión anterior: %v", err)
				return 1
			}
			state.Failed = true
			if err := Save(state); err != nil {
				logx.Warn("No se pudo anotar el fallo: %v", err)
			}
			continue
		}
		if !opened || code != restartCode {
			return code
		}
	}
}

func open(self string, args []string, signals <-chan os.Signal, timeout time.Duration) (code int, opened bool) {
	folder, err := os.MkdirTemp("", "msm-ready-*")
	if err != nil {
		logx.Error("%v", err)
		return 1, false
	}
	defer os.RemoveAll(folder)
	ready := filepath.Join(folder, "ready")

	command := exec.Command(self, args...)
	command.Env = append(without(os.Environ(), readyEnv), readyEnv+"="+ready)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		logx.Error("%v", err)
		return 1, false
	}
	if err := command.Start(); err != nil {
		logx.Error("%v", err)
		return 1, false
	}
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(exited)
	}()

	deadline := time.After(timeout)
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-exited:
			_, err := os.Stat(ready)
			return command.ProcessState.ExitCode(), err == nil
		case <-signals:
			// el Ctrl+C de la consola les llega a los dos, pero un SIGTERM solo a este
			_ = input.Close()
			<-exited
			return command.ProcessState.ExitCode(), true
		case <-deadline:
			_ = command.Process.Kill()
			<-exited
			return 1, false
		case <-poll.C:
			if _, err := os.Stat(ready); err == nil {
				opened, deadline = true, nil
				poll.Stop()
			}
		}
	}
}

func without(environment []string, name string) []string {
	var kept []string
	for _, entry := range environment {
		if !strings.HasPrefix(entry, name+"=") {
			kept = append(kept, entry)
		}
	}
	return kept
}
