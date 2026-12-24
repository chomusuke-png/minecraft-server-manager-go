// el paquete supervisor mantiene vivos varios servidores a la vez dentro del
// mismo proceso: los arranca, les manda comandos, guarda su consola, los
// reinicia si se caen y avisa de todo con eventos. no pregunta nada: lo que
// necesita decidir una persona vuelve como error con codigo
package supervisor

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/eula"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/launch"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/procstats"
	"minecraft-manager/internal/properties"
)

type State string

const (
	StateStopped    State = "stopped"
	StateStarting   State = "starting"
	StateRunning    State = "running"
	StateStopping   State = "stopping"
	StateRestarting State = "restarting"
	// se cayo y no se va a reiniciar solo
	StateCrashed State = "crashed"
)

// Event es algo que paso en un servidor, con codigo para traducirlo
type Event struct {
	Time     time.Time   `json:"time"`
	Instance string      `json:"instance"`
	Code     string      `json:"code"`
	Params   i18n.Params `json:"params,omitempty"`
}

// Message es el evento como texto, en un idioma
func (e Event) Message(language string) string {
	return i18n.T(language, e.Code, e.Params)
}

// Line es una linea de la consola del servidor. Seq crece de a uno por
// servidor, para pedir solo lo que falta despues de reconectar
type Line struct {
	Seq  uint64    `json:"seq"`
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

// Notice es lo que reciben los suscriptores: un evento o una linea de consola
type Notice struct {
	Instance string
	Event    *Event
	Line     *Line
}

type TunnelStatus struct {
	Provider string `json:"provider"`
	// vacio si el tunel no esta activo o si la direccion la maneja el
	// proveedor, como en Playit
	Address string `json:"address,omitempty"`
}

// Status es la foto de un servidor en un momento
type Status struct {
	Name      string       `json:"name"`
	State     State        `json:"state"`
	PID       int          `json:"pid,omitempty"`
	StartedAt time.Time    `json:"started_at,omitzero"`
	Restarts  int          `json:"restarts"`
	Port      int          `json:"port,omitempty"`
	Tunnel    TunnelStatus `json:"tunnel"`
	// los conectados, en el orden en que entraron
	Players    []string `json:"players"`
	MaxPlayers int      `json:"max_players,omitempty"`
	// lo que usa el proceso de Java, medido cada statsEvery. 0 si no corre o
	// el sistema no deja medirlo
	MemoryBytes uint64  `json:"memory_bytes,omitempty"`
	CPUPercent  float64 `json:"cpu_percent"`
	// la ultima caida, hasta que alguien lo vuelva a iniciar a mano
	Crash *Crash `json:"crash,omitempty"`
}

// StartOptions cambia las comprobaciones antes de arrancar
type StartOptions struct {
	// arrancar aunque el java no cumpla lo que pide la version, como deja hacer
	// el CLI para quien sabe que igual le sirve
	IgnoreJavaMismatch bool
}

const (
	logCapacity    = 2000
	eventCapacity  = 200
	maxLineBytes   = 1 << 20
	subscriberSize = 256
)

type Supervisor struct {
	// se lee en cada arranque, asi los cambios del panel aplican sin reiniciarlo
	store *config.Store

	mu      sync.Mutex
	servers map[string]*server

	subMu   sync.Mutex
	subs    map[int]chan Notice
	nextSub int

	playitMu    sync.Mutex
	playitUsers int

	// todo lo que sigue se reemplaza en los tests
	command      func(dir, javaPath string, args []string) *exec.Cmd
	readStats    func(pid int) (procstats.Sample, error)
	statsEvery   time.Duration
	prepare      func(s *Supervisor, name, dir string, meta *instance.InstanceMeta)
	detectMajor  func(javaPath string) (int, error)
	tunnels      tunnelOps
	restartDelay time.Duration
	stopTimeout  time.Duration
	// si se cae maxCrashes veces dentro de crashWindow se deja de reiniciar,
	// para no quedar en un bucle con un servidor que nunca va a arrancar
	maxCrashes  int
	crashWindow time.Duration
}

type server struct {
	name string
	dir  string

	state         State
	stdin         io.WriteCloser
	process       *os.Process
	startedAt     time.Time
	restarts      int
	port          int
	tunnel        TunnelStatus
	players       []string
	maxPlayers    int
	memory        uint64
	cpu           float64
	stopRequested bool
	crashes       []time.Time
	crash         *Crash
	// si el aviso tambien quedo en el disco
	crashSaved bool
	// se cierra al pedir detenerlo, para cortar la espera antes de reiniciar
	wake chan struct{}
	// se cierra cuando termina todo, tunel incluido
	done chan struct{}

	logs   []Line
	seq    uint64
	events []Event
}

func (srv *server) active() bool {
	switch srv.state {
	case StateStarting, StateRunning, StateStopping, StateRestarting:
		return true
	}
	return false
}

func New(store *config.Store) *Supervisor {
	s := &Supervisor{
		store:        store,
		servers:      map[string]*server{},
		subs:         map[int]chan Notice{},
		command:      javaCommand,
		readStats:    procstats.Read,
		statsEvery:   5 * time.Second,
		prepare:      defaultPrepare,
		detectMajor:  java.DetectMajor,
		restartDelay: 10 * time.Second,
		stopTimeout:  90 * time.Second,
		maxCrashes:   5,
		crashWindow:  10 * time.Minute,
	}
	s.tunnels = defaultTunnels(s)
	return s
}

func javaCommand(dir, javaPath string, args []string) *exec.Cmd {
	cmd := exec.Command(java.Absolute(javaPath), args...)
	cmd.Dir = dir
	return cmd
}

// consoleArgs hacen que la consola hable en UTF-8. sin ellos Java usa en Windows
// la codificacion del sistema, y las tildes llegan rotas. hasta Java 18 la
// propiedad de la salida empezaba con sun
var consoleArgs = []string{
	"-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Dstdin.encoding=UTF-8",
	"-Dsun.stdout.encoding=UTF-8", "-Dsun.stderr.encoding=UTF-8",
}

type plan struct {
	meta     *instance.InstanceMeta
	javaPath string
	args     []string
	ramGB    int
	tunnel   string
}

// Start revisa que la instancia se pueda arrancar y la arranca en segundo
// plano. lo que impide arrancar vuelve como *i18n.Error; lo que pase despues
// llega como evento
func (s *Supervisor) Start(name string, opts StartOptions) error {
	summary, err := instance.Get(name)
	if err != nil {
		if errors.Is(err, instance.ErrNotFound) {
			return i18n.Wrap(err, CodeInstanceNotFound, i18n.Params{"name": name})
		}
		return err
	}

	p, err := s.check(summary, opts)
	if err != nil {
		return err
	}

	s.mu.Lock()
	srv := s.servers[name]
	if srv != nil && srv.active() {
		s.mu.Unlock()
		return i18n.NewError(CodeAlreadyRunning, i18n.Params{"name": name})
	}
	// el menu de consola puede estar usandola: dos Java sobre el mismo mundo
	// lo pueden corromper
	instanceLock, err := lock.Acquire(summary.Dir, name, lock.OwnerPanel)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if summary.Port != 0 {
		for _, other := range s.servers {
			if other.name != name && other.active() && other.port == summary.Port {
				s.mu.Unlock()
				instanceLock.Release()
				return i18n.NewError(CodePortInUse, i18n.Params{"port": summary.Port, "other": other.name})
			}
		}
	}

	if srv == nil {
		srv = &server{name: name}
		s.servers[name] = srv
	}
	srv.dir = summary.Dir
	srv.state = StateStarting
	srv.stopRequested = false
	srv.restarts = 0
	srv.crashes = nil
	srv.crash = nil
	ForgetCrash(summary.Dir)
	srv.port = summary.Port
	srv.tunnel = TunnelStatus{}
	srv.maxPlayers = 0
	if value, ok := properties.Value(summary.Dir, "max-players"); ok {
		srv.maxPlayers, _ = strconv.Atoi(strings.TrimSpace(value))
	}
	srv.wake = make(chan struct{})
	srv.done = make(chan struct{})
	s.mu.Unlock()

	go s.run(srv, p, instanceLock)
	return nil
}

// check es lo que el CLI pregunta antes de arrancar, pero acá cada problema
// vuelve como error para que lo resuelva quien llamo
func (s *Supervisor) check(summary instance.Summary, opts StartOptions) (plan, error) {
	name := summary.Name
	cfg := s.store.Get()
	meta := summary.Meta
	if meta == nil {
		// las instancias viejas sin instance.json arrancan con -jar server.jar
		meta = &instance.InstanceMeta{}
	}

	if err := launch.VerifyTarget(summary.Dir, cfg.JarName, meta); err != nil {
		return plan{}, i18n.Wrap(err, CodeNotInstalled, i18n.Params{"name": name, "reason": err})
	}
	if !properties.Exists(summary.Dir) {
		return plan{}, i18n.NewError(CodePropertiesMissing, i18n.Params{"name": name})
	}
	if !eula.Accepted(summary.Dir) {
		return plan{}, i18n.NewError(CodeEULANotAccepted, i18n.Params{"name": name})
	}

	javaPath := launch.JavaPath(cfg, meta)
	if java.Missing(javaPath) {
		return plan{}, i18n.NewError(CodeJavaMissing, i18n.Params{"path": javaPath})
	}

	requirement := launch.Requirement(meta)
	if requirement.Min != 0 && !opts.IgnoreJavaMismatch {
		// si no se puede verificar se arranca igual, como en el CLI
		if major, err := s.detectMajor(javaPath); err == nil && !requirement.Satisfies(major) {
			return plan{}, i18n.NewError(CodeJavaIncompatible, i18n.Params{
				"path": javaPath, "major": major, "loader": meta.LoaderType,
				"version": meta.MCVersion, "required": requirement.String(),
			})
		}
	}

	ramGB := launch.RAM(cfg, meta)
	return plan{
		meta:     meta,
		javaPath: javaPath,
		args:     append(slices.Clone(consoleArgs), launch.JavaArgs(cfg.JarName, meta, ramGB)...),
		ramGB:    ramGB,
		tunnel:   summary.Tunnel(),
	}, nil
}

func (s *Supervisor) run(srv *server, p plan, instanceLock *lock.Lock) {
	s.mu.Lock()
	done, wake := srv.done, srv.wake
	s.mu.Unlock()
	defer close(done)
	// se suelta despues del tunel y antes de avisar que termino del todo
	defer instanceLock.Release()

	s.prepare(s, srv.name, srv.dir, p.meta)
	clientModRounds := 0
	stopTunnel := s.startTunnel(srv, p.tunnel, p.meta.Domain)
	defer stopTunnel()

	for {
		if s.stopWasRequested(srv) {
			s.finish(srv, StateStopped, CodeStopped, nil)
			return
		}

		s.emit(srv.name, CodeStarting, i18n.Params{"ram": p.ramGB, "java": p.javaPath})
		result := s.runOnce(srv, p)

		switch {
		case s.stopWasRequested(srv):
			s.finish(srv, StateStopped, CodeStopped, nil)
			return
		case result.startErr != nil:
			params := i18n.Params{"error": result.startErr.Error()}
			s.noteCrash(srv, result, CodeStartFailed, params, nil)
			s.giveUp(srv, CodeStartFailed, params)
			return
		case result.exitErr == nil && result.ready && result.report == "":
			// se detuvo por su cuenta, con un "/stop" escrito en el juego
			s.finish(srv, StateStopped, CodeStopped, nil)
			return
		}

		// tambien es una caida si salio sin error pero dejo un informe, o si se
		// cerro antes de terminar de cargar
		code := CodeCrashed
		if !result.ready && result.exitErr == nil {
			code = CodeClosedLoading
		}
		params := i18n.Params{"exitCode": result.exitCode}
		disabled, suspects := s.handleClientMods(srv, result, clientModRounds)
		s.emit(srv.name, code, params)
		if len(disabled) > 0 {
			clientModRounds++
			code, params = CodeClientModDisabled, i18n.Params{"mods": strings.Join(disabled, ", ")}
			s.emit(srv.name, code, params)
		}
		s.noteCrash(srv, result, code, params, suspects)

		if result.javaMismatch {
			s.giveUp(srv, CodeJavaMismatch, i18n.Params{
				"loader": p.meta.LoaderType, "version": p.meta.MCVersion,
				"required": launch.Requirement(p.meta).String(),
			})
			return
		}

		switch {
		case len(disabled) > 0:
			// ya no es el mismo arranque: no cuenta para rendirse
		case !result.ready && len(suspects) > 0:
			// sin tocar los mods volveria a caerse igual
			s.giveUp(srv, CodeClientModSuspect, nil)
			return
		default:
			if crashes := s.recordCrash(srv); crashes >= s.maxCrashes {
				s.giveUp(srv, CodeRestartGaveUp, i18n.Params{"crashes": crashes})
				return
			}
		}

		s.mu.Lock()
		srv.state = StateRestarting
		srv.restarts++
		s.mu.Unlock()
		s.emit(srv.name, CodeRestarting, i18n.Params{"seconds": int(s.restartDelay.Seconds())})

		select {
		case <-time.After(s.restartDelay):
		case <-wake:
			s.finish(srv, StateStopped, CodeStopped, nil)
			return
		}

		s.mu.Lock()
		srv.state = StateStarting
		s.mu.Unlock()
	}
}

type runResult struct {
	startErr     error
	exitErr      error
	exitCode     int
	javaMismatch bool
	// si llego a terminar de cargar
	ready bool
	// el informe de caida que dejo, si dejo uno
	report string
	// la ultima linea de consola de antes de este intento
	firstLine uint64
}

// la linea con que Minecraft avisa que termino de cargar, igual en vanilla,
// Paper, Fabric y Forge: Done (9.812s)! For help, type "help"
var doneLine = regexp.MustCompile(`Done \([0-9.,]+s\)!`)

func (s *Supervisor) runOnce(srv *server, p plan) runResult {
	cmd := s.command(srv.dir, p.javaPath, p.args)
	began := time.Now()
	s.mu.Lock()
	previousLine := srv.seq
	s.mu.Unlock()
	// se anotan antes de arrancar: con el servidor andando se pueden subir otros
	modKeys := mods.EnabledKeys(srv.dir)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return runResult{startErr: err, firstLine: previousLine}
	}

	reader, writer := io.Pipe()
	// las dos salidas van al mismo writer para que el sniffer vea todo: el
	// UnsupportedClassVersionError sale por stderr
	sniffer := &launch.MismatchSniffer{Out: writer}
	cmd.Stdout = sniffer
	cmd.Stderr = sniffer

	if err := cmd.Start(); err != nil {
		writer.Close()
		return runResult{startErr: err, firstLine: previousLine}
	}

	s.mu.Lock()
	srv.stdin = stdin
	srv.process = cmd.Process
	srv.startedAt = time.Now()
	srv.players = nil
	// si lo detuvieron justo mientras arrancaba, Stop no tenia a quien
	// mandarle el "stop"
	stopNow := srv.stopRequested
	s.mu.Unlock()
	if stopNow {
		sendStop(stdin)
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		s.readOutput(srv, reader, modKeys)
	}()

	exited := make(chan struct{})
	go s.watchStats(srv, cmd.Process.Pid, exited)

	exitErr := cmd.Wait()
	close(exited)
	writer.Close()
	<-readDone

	s.mu.Lock()
	ready := srv.state != StateStarting
	srv.stdin = nil
	srv.process = nil
	srv.players = nil
	srv.memory = 0
	srv.cpu = 0
	s.mu.Unlock()

	return runResult{
		exitErr:      exitErr,
		exitCode:     cmd.ProcessState.ExitCode(),
		javaMismatch: sniffer.Detected(),
		ready:        ready,
		report:       findReport(srv.dir, began),
		firstLine:    previousLine,
	}
}

func (s *Supervisor) readOutput(srv *server, reader io.Reader, modKeys []string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	for scanner.Scan() {
		text := strings.TrimRight(scanner.Text(), "\r")
		s.appendLine(srv, text)

		plain := stripANSI(text)
		s.trackPlayers(srv, plain)

		if doneLine.MatchString(plain) {
			s.mu.Lock()
			becameReady := srv.state == StateStarting
			if becameReady {
				srv.state = StateRunning
			}
			s.mu.Unlock()
			if becameReady {
				mods.RememberWorking(srv.dir, modKeys)
				s.emit(srv.name, CodeRunning, nil)
			}
		}
	}
	// una linea mas larga que maxLineBytes corta el scanner: hay que seguir
	// vaciando la salida, si no el servidor se queda trabado escribiendo
	_, _ = io.Copy(io.Discard, reader)
}

// las lineas con que Minecraft avisa que alguien entro o salio, en vanilla,
// Paper, Fabric y Forge: "[12:00:00 INFO]: Steve joined the game". los nombres
// con punto son los de Bedrock que entran por Geyser
var playerLine = regexp.MustCompile(`\]: \.?([A-Za-z0-9_.]{1,20}) (joined|left) the game$`)

func (s *Supervisor) trackPlayers(srv *server, text string) {
	match := playerLine.FindStringSubmatch(text)
	if match == nil {
		return
	}
	name, joined := match[1], match[2] == "joined"

	s.mu.Lock()
	index := slices.Index(srv.players, name)
	switch {
	case joined && index < 0:
		srv.players = append(srv.players, name)
	case !joined && index >= 0:
		srv.players = slices.Delete(srv.players, index, index+1)
	}
	s.mu.Unlock()

	code := CodePlayerLeft
	if joined {
		code = CodePlayerJoined
	}
	s.emit(srv.name, code, i18n.Params{"player": name})
}

// watchStats mide la CPU y la memoria del proceso hasta que termina
func (s *Supervisor) watchStats(srv *server, pid int, exited <-chan struct{}) {
	previous, err := s.readStats(pid)
	if err != nil {
		return
	}
	lastAt := time.Now()
	ticker := time.NewTicker(s.statsEvery)
	defer ticker.Stop()

	for {
		select {
		case <-exited:
			return
		case now := <-ticker.C:
			sample, err := s.readStats(pid)
			if err != nil {
				return
			}
			cpu := procstats.CPUPercent(previous, sample, now.Sub(lastAt), runtime.NumCPU())
			previous, lastAt = sample, now

			s.mu.Lock()
			srv.memory = sample.Memory
			srv.cpu = cpu
			s.mu.Unlock()
		}
	}
}

func (s *Supervisor) appendLine(srv *server, text string) {
	s.mu.Lock()
	srv.seq++
	line := Line{Seq: srv.seq, Time: time.Now(), Text: text}
	srv.logs = append(srv.logs, line)
	if len(srv.logs) > logCapacity {
		srv.logs = append(srv.logs[:0:0], srv.logs[len(srv.logs)-logCapacity:]...)
	}
	s.mu.Unlock()

	s.publish(Notice{Instance: srv.name, Line: &line})
}

func (s *Supervisor) stopWasRequested(srv *server) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return srv.stopRequested
}

func (s *Supervisor) recordCrash(srv *server) int {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	recent := srv.crashes[:0]
	for _, at := range srv.crashes {
		if now.Sub(at) < s.crashWindow {
			recent = append(recent, at)
		}
	}
	srv.crashes = append(recent, now)
	return len(srv.crashes)
}

func (s *Supervisor) finish(srv *server, state State, code string, params i18n.Params) {
	s.mu.Lock()
	srv.state = state
	srv.startedAt = time.Time{}
	s.mu.Unlock()
	s.emit(srv.name, code, params)
}

// Stop pide un apagado prolijo: manda "stop" para que guarde el mundo, y si no
// termina a tiempo lo cierra a la fuerza. no espera, para eso esta Wait
func (s *Supervisor) Stop(name string) error {
	s.mu.Lock()
	srv := s.servers[name]
	if srv == nil || !srv.active() {
		s.mu.Unlock()
		return i18n.NewError(CodeNotRunning, i18n.Params{"name": name})
	}
	if srv.stopRequested {
		s.mu.Unlock()
		return nil
	}

	srv.stopRequested = true
	close(srv.wake)
	stdin, done := srv.stdin, srv.done
	waitingRestart := srv.state == StateRestarting
	if !waitingRestart {
		srv.state = StateStopping
	}
	s.mu.Unlock()

	if waitingRestart || stdin == nil {
		// no hay proceso: el bucle de run lo ve y termina solo
		return nil
	}

	s.emit(name, CodeStopping, nil)
	sendStop(stdin)

	go func() {
		select {
		case <-done:
		case <-time.After(s.stopTimeout):
			s.mu.Lock()
			process := srv.process
			s.mu.Unlock()
			if process != nil {
				_ = process.Kill()
				s.emit(name, CodeKilled, nil)
			}
		}
	}()
	return nil
}

// sendStop manda "stop" y cierra la entrada. Paper guarda el mundo pero no
// termina mientras su consola siga esperando lineas: sin el EOF el proceso
// queda vivo hasta que lo mata el timeout
func sendStop(stdin io.WriteCloser) {
	_, _ = io.WriteString(stdin, "stop\n")
	_ = stdin.Close()
}

// Wait devuelve un canal que se cierra cuando el servidor termino del todo.
// si no esta corriendo ya viene cerrado
func (s *Supervisor) Wait(name string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if srv := s.servers[name]; srv != nil && srv.done != nil {
		return srv.done
	}
	closed := make(chan struct{})
	close(closed)
	return closed
}

// Restart detiene el servidor si esta corriendo, espera a que termine y lo
// vuelve a arrancar
func (s *Supervisor) Restart(name string, opts StartOptions) error {
	if err := s.Stop(name); err != nil {
		var translatable *i18n.Error
		if !errors.As(err, &translatable) || translatable.Code != CodeNotRunning {
			return err
		}
	}
	<-s.Wait(name)
	return s.Start(name, opts)
}

// StopAll detiene todos los servidores y espera a que terminen, hasta timeout
func (s *Supervisor) StopAll(timeout time.Duration) {
	s.mu.Lock()
	var names []string
	for name, srv := range s.servers {
		if srv.active() {
			names = append(names, name)
		}
	}
	s.mu.Unlock()

	deadline := time.After(timeout)
	for _, name := range names {
		_ = s.Stop(name)
	}
	for _, name := range names {
		select {
		case <-s.Wait(name):
		case <-deadline:
			return
		}
	}
}

// Send escribe un comando en la consola del servidor, como si se tipeara ahi
func (s *Supervisor) Send(name, command string) error {
	command = strings.TrimSpace(command)
	if command == "" || strings.ContainsAny(command, "\r\n") {
		return i18n.NewError(CodeCommandInvalid, nil)
	}
	// un "stop" escrito en la consola va por Stop, que ademas cierra la entrada
	// y vigila que termine
	if strings.EqualFold(strings.TrimPrefix(command, "/"), "stop") {
		return s.Stop(name)
	}

	s.mu.Lock()
	srv := s.servers[name]
	var stdin io.WriteCloser
	if srv != nil && srv.active() && !srv.stopRequested {
		stdin = srv.stdin
	}
	s.mu.Unlock()
	if stdin == nil {
		return i18n.NewError(CodeNotRunning, i18n.Params{"name": name})
	}

	// el comando queda en la consola para que se vea quien escribio que
	s.appendLine(srv, "> "+command)
	_, err := io.WriteString(stdin, command+"\n")
	return err
}

// Status es el estado de un servidor. uno que nunca se arranco esta detenido
func (s *Supervisor) Status(name string) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	srv := s.servers[name]
	if srv == nil {
		status := Status{Name: name, State: StateStopped, Players: []string{}}
		// pudo caerse antes de reiniciar el panel
		if stored, ok := readCrash(instance.Dir(name)); ok {
			status.Crash = &stored.Crash
			if stored.Final {
				status.State = StateCrashed
			}
		}
		return status
	}
	status := srv.status()
	if status.State == StateCrashed && srv.crashSaved && !hasCrash(srv.dir) {
		// lo iniciaron desde el menu de consola, que da por visto el aviso
		status.State, status.Crash = StateStopped, nil
	}
	return status
}

// Statuses son los estados de todos los servidores que se arrancaron alguna vez
func (s *Supervisor) Statuses() []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	statuses := make([]Status, 0, len(s.servers))
	for _, srv := range s.servers {
		statuses = append(statuses, srv.status())
	}
	return statuses
}

func (srv *server) status() Status {
	status := Status{
		Name:        srv.name,
		State:       srv.state,
		StartedAt:   srv.startedAt,
		Restarts:    srv.restarts,
		Port:        srv.port,
		Tunnel:      srv.tunnel,
		Players:     append([]string{}, srv.players...),
		MaxPlayers:  srv.maxPlayers,
		MemoryBytes: srv.memory,
		CPUPercent:  srv.cpu,
		Crash:       srv.crash,
	}
	if srv.process != nil {
		status.PID = srv.process.Pid
	}
	return status
}

// Logs son las lineas de consola con Seq mayor a after, las mas viejas primero
func (s *Supervisor) Logs(name string, after uint64) []Line {
	s.mu.Lock()
	defer s.mu.Unlock()
	srv := s.servers[name]
	if srv == nil {
		return nil
	}
	var lines []Line
	for _, line := range srv.logs {
		if line.Seq > after {
			lines = append(lines, line)
		}
	}
	return lines
}

// Events son los ultimos eventos de un servidor, los mas viejos primero
func (s *Supervisor) Events(name string) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	srv := s.servers[name]
	if srv == nil {
		return nil
	}
	return append([]Event(nil), srv.events...)
}

// Subscribe recibe todos los eventos y lineas de consola de todos los
// servidores. si quien escucha no da abasto se le saltan avisos en vez de
// trabar a los servidores. cancel deja de escuchar y cierra el canal
func (s *Supervisor) Subscribe() (notices <-chan Notice, cancel func()) {
	ch := make(chan Notice, subscriberSize)

	s.subMu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = ch
	s.subMu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.subMu.Lock()
			delete(s.subs, id)
			s.subMu.Unlock()
			close(ch)
		})
	}
}

// emit no se puede llamar con s.mu tomado
func (s *Supervisor) emit(name, code string, params i18n.Params) {
	event := Event{Time: time.Now(), Instance: name, Code: code, Params: params}

	s.mu.Lock()
	if srv := s.servers[name]; srv != nil {
		srv.events = append(srv.events, event)
		if len(srv.events) > eventCapacity {
			srv.events = append(srv.events[:0:0], srv.events[len(srv.events)-eventCapacity:]...)
		}
	}
	s.mu.Unlock()

	s.publish(Notice{Instance: name, Event: &event})
}

func (s *Supervisor) publish(notice Notice) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for _, ch := range s.subs {
		select {
		case ch <- notice:
		default:
		}
	}
}
