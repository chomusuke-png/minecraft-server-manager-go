package supervisor

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/procstats"
)

// TestHelperProcess no es un test: es el servidor de Minecraft falso que
// lanzan los demas tests, corriendo este mismo binario
func TestHelperProcess(t *testing.T) {
	if os.Getenv("MSM_FAKE_SERVER") != "1" {
		return
	}

	fmt.Println("Starting minecraft server version test")
	switch os.Getenv("MSM_FAKE_MODE") {
	case "crash":
		fmt.Println("Exception in server tick loop")
		os.Exit(1)
	case "clientmod":
		if _, err := os.Stat("mods/shiny.jar"); err == nil {
			fmt.Println("[12:00:00] [main/ERROR] [minecraft/Main]: Failed to start the minecraft server")
			fmt.Println("java.lang.RuntimeException: Attempted to load class net/minecraft/client/gui/screens/Screen for invalid dist DEDICATED_SERVER")
			fmt.Println("\tat com.shiny.Shiny.<init>(Shiny.java:9) ~[shiny.jar%23200!/:1.0] {re:classloading}")
			os.Exit(1)
		}
	case "colors":
		fmt.Println("\x1b[32;1m[Server thread/INFO]: Done (1.000s)! For help, type \"help\"\x1b[0m")
		fmt.Println("[12:00:00 INFO]: \x1b[33;1mSteve joined the game\x1b[0;39m")
		time.Sleep(200 * time.Millisecond)
		fmt.Println("\x1b[38;5;14mse cayo\x1b[m")
		os.Exit(1)
	case "halfload":
		os.Exit(0)
	case "report":
		fmt.Println(`[Server thread/INFO]: Done (1.000s)! For help, type "help"`)
		os.MkdirAll("crash-reports", 0755)
		report := "---- Minecraft Crash Report ----\n\nTime: 2026-12-22\nDescription: Ticking entity\n\njava.lang.NullPointerException: algo\n\tat net.minecraft\n"
		os.WriteFile("crash-reports/crash-nuevo.txt", []byte(report), 0644)
		os.Exit(0)
	case "java":
		fmt.Fprintln(os.Stderr, "java.lang.UnsupportedClassVersionError: net/minecraft/server/Main has been compiled by a more recent version of the Java Runtime")
		os.Exit(1)
	case "selfstop":
		fmt.Println(`[Server thread/INFO]: Done (1.000s)! For help, type "help"`)
		os.Exit(0)
	case "eof":
		// como Paper: ignora el texto "stop" y recien termina cuando la
		// entrada se cierra
		fmt.Println(`[Server thread/INFO]: Done (1.000s)! For help, type "help"`)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
		}
		os.Exit(0)
	case "hang":
		fmt.Println(`[Server thread/INFO]: Done (1.000s)! For help, type "help"`)
		// no hace caso al stop: hay que cerrarlo a la fuerza. un select vacio no
		// sirve, el runtime lo detecta como deadlock y cierra el proceso
		time.Sleep(time.Hour)
	}

	fmt.Println(`[Server thread/INFO]: Done (1.000s)! For help, type "help"`)
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "stop" {
			fmt.Println("Stopping the server")
			os.Exit(0)
		}
		if name, ok := strings.CutPrefix(line, "join "); ok {
			fmt.Println("[12:00:00 INFO]: " + name + " joined the game")
			continue
		}
		if name, ok := strings.CutPrefix(line, "leave "); ok {
			fmt.Println("[12:00:00 INFO]: System chat: " + name + " left the game")
			continue
		}
		fmt.Println("echo: " + line)
	}
	os.Exit(0)
}

type harness struct {
	t   *testing.T
	sup *Supervisor

	mu     sync.Mutex
	events []Event
	modes  map[string]string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	t.Chdir(t.TempDir())

	h := &harness{t: t, modes: map[string]string{}}
	h.sup = New(config.NewStore(&config.Config{JavaPath: "java", JarName: "server.jar", RAMGB: 1}, ""))
	h.sup.command = func(dir, javaPath string, args []string) *exec.Cmd {
		h.mu.Lock()
		mode := h.modes[filepath.Base(dir)]
		h.mu.Unlock()
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), "MSM_FAKE_SERVER=1", "MSM_FAKE_MODE="+mode)
		cmd.Dir = dir
		return cmd
	}
	h.sup.prepare = func(*Supervisor, string, string, *instance.InstanceMeta) {}
	h.sup.detectMajor = func(string) (int, error) { return 0, errors.New("sin java en los tests") }
	h.sup.restartDelay = 20 * time.Millisecond
	h.sup.readStats = func(int) (procstats.Sample, error) { return procstats.Sample{}, errors.New("sin stats en los tests") }
	h.sup.stopTimeout = 5 * time.Second

	notices, cancel := h.sup.Subscribe()
	go func() {
		for notice := range notices {
			if notice.Event != nil {
				h.mu.Lock()
				h.events = append(h.events, *notice.Event)
				h.mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		h.sup.StopAll(5 * time.Second)
		cancel()
	})
	return h
}

func (h *harness) ready(name string, port int, mode string) {
	h.t.Helper()
	dir, err := instance.Create(name, instance.InstanceMeta{TunnelProvider: "none"})
	if err != nil {
		h.t.Fatal(err)
	}
	files := map[string]string{
		"server.jar":        "",
		"server.properties": fmt.Sprintf("server-port=%d\n", port),
		"eula.txt":          "eula=true\n",
	}
	for file, content := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0644); err != nil {
			h.t.Fatal(err)
		}
	}
	h.mu.Lock()
	h.modes[name] = mode
	h.mu.Unlock()
}

func (h *harness) waitFor(name, code string) Event {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		for _, event := range h.events {
			if event.Instance == name && event.Code == code {
				h.mu.Unlock()
				return event
			}
		}
		h.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("no llego %s para %s, llegaron %v", code, name, h.codes(name))
	return Event{}
}

func (h *harness) codes(name string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var codes []string
	for _, event := range h.events {
		if event.Instance == name {
			codes = append(codes, event.Code)
		}
	}
	return codes
}

func (h *harness) count(name, code string) int {
	n := 0
	for _, c := range h.codes(name) {
		if c == code {
			n++
		}
	}
	return n
}

func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("el servidor no termino")
	}
}

func codeOf(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}

func TestEveryCodeIsTranslated(t *testing.T) {
	for _, code := range allCodes {
		if !i18n.Has(code) {
			t.Errorf("falta la traduccion de %q", code)
		}
	}
}

func TestStartSendAndStop(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	status := h.sup.Status("mi_server")
	if status.State != StateRunning || status.PID == 0 || status.Port != 25565 {
		t.Errorf("got %+v", status)
	}

	if err := h.sup.Send("mi_server", "say hola"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !hasLine(h.sup.Logs("mi_server", 0), "echo: say hola") {
		if time.Now().After(deadline) {
			t.Fatalf("el comando no llego al servidor: %v", h.sup.Logs("mi_server", 0))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !hasLine(h.sup.Logs("mi_server", 0), "> say hola") {
		t.Error("el comando deberia quedar en la consola")
	}

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	h.waitFor("mi_server", CodeStopped)

	if got := h.sup.Status("mi_server").State; got != StateStopped {
		t.Errorf("state = %s", got)
	}
	if h.count("mi_server", CodeRestarting) != 0 {
		t.Error("un stop pedido no deberia reiniciar")
	}
}

func hasLine(lines []Line, text string) bool {
	for _, line := range lines {
		if line.Text == text {
			return true
		}
	}
	return false
}

func TestLogsAfterSeq(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	all := h.sup.Logs("mi_server", 0)
	if len(all) < 2 {
		t.Fatalf("got %v", all)
	}
	rest := h.sup.Logs("mi_server", all[0].Seq)
	if len(rest) != len(all)-1 || rest[0].Seq != all[1].Seq {
		t.Errorf("deberia devolver solo lo posterior a seq %d, got %v", all[0].Seq, rest)
	}
}

func TestSelfStopIsNotACrash(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "selfstop")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	h.waitFor("mi_server", CodeStopped)

	if got := h.sup.Status("mi_server").State; got != StateStopped {
		t.Errorf("state = %s", got)
	}
	if h.count("mi_server", CodeCrashed) != 0 {
		t.Errorf("salir con 0 no es una caida: %v", h.codes("mi_server"))
	}
}

func TestCrashRestartsUntilGivingUp(t *testing.T) {
	h := newHarness(t)
	h.sup.maxCrashes = 3
	h.ready("mi_server", 25565, "crash")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	// los eventos llegan al suscriptor en otra goroutine
	h.waitFor("mi_server", CodeRestartGaveUp)

	if got := h.count("mi_server", CodeCrashed); got != 3 {
		t.Errorf("caidas = %d, want 3: %v", got, h.codes("mi_server"))
	}
	if got := h.count("mi_server", CodeRestarting); got != 2 {
		t.Errorf("reinicios = %d, want 2", got)
	}
	status := h.sup.Status("mi_server")
	if status.State != StateCrashed || status.Restarts != 2 {
		t.Errorf("got %+v", status)
	}
}

func TestJavaMismatchDoesNotRestart(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "java")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))

	h.waitFor("mi_server", CodeJavaMismatch)
	if h.count("mi_server", CodeRestarting) != 0 {
		t.Error("con el java equivocado reiniciar no sirve de nada")
	}
	if got := h.sup.Status("mi_server").State; got != StateCrashed {
		t.Errorf("state = %s", got)
	}
}

func TestStopDuringRestartWait(t *testing.T) {
	h := newHarness(t)
	h.sup.restartDelay = time.Hour
	h.ready("mi_server", 25565, "crash")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRestarting)

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	if got := h.sup.Status("mi_server").State; got != StateStopped {
		t.Errorf("state = %s", got)
	}
}

func TestStopKillsAServerThatIgnoresIt(t *testing.T) {
	h := newHarness(t)
	h.sup.stopTimeout = 200 * time.Millisecond
	h.ready("mi_server", 25565, "hang")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	h.waitFor("mi_server", CodeKilled)
	if got := h.sup.Status("mi_server").State; got != StateStopped {
		t.Errorf("state = %s", got)
	}
}

func TestSeveralServersAtOnce(t *testing.T) {
	h := newHarness(t)
	h.ready("uno", 25565, "")
	h.ready("dos", 25566, "")

	for _, name := range []string{"uno", "dos"} {
		if err := h.sup.Start(name, StartOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	h.waitFor("uno", CodeRunning)
	h.waitFor("dos", CodeRunning)

	if err := h.sup.Stop("uno"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("uno"))
	if got := h.sup.Status("dos").State; got != StateRunning {
		t.Errorf("detener uno no deberia tocar al otro, state = %s", got)
	}
	if len(h.sup.Statuses()) != 2 {
		t.Errorf("got %v", h.sup.Statuses())
	}
}

func TestStartChecks(t *testing.T) {
	h := newHarness(t)

	if code := codeOf(h.sup.Start("no_existe", StartOptions{})); code != CodeInstanceNotFound {
		t.Errorf("got %q", code)
	}

	h.ready("sin_eula", 25565, "")
	os.Remove(filepath.Join(instance.Dir("sin_eula"), "eula.txt"))
	if code := codeOf(h.sup.Start("sin_eula", StartOptions{})); code != CodeEULANotAccepted {
		t.Errorf("got %q", code)
	}

	h.ready("sin_jar", 25566, "")
	os.Remove(filepath.Join(instance.Dir("sin_jar"), "server.jar"))
	if code := codeOf(h.sup.Start("sin_jar", StartOptions{})); code != CodeNotInstalled {
		t.Errorf("got %q", code)
	}

	h.ready("sin_properties", 25567, "")
	os.Remove(filepath.Join(instance.Dir("sin_properties"), "server.properties"))
	if code := codeOf(h.sup.Start("sin_properties", StartOptions{})); code != CodePropertiesMissing {
		t.Errorf("got %q", code)
	}

	if code := codeOf(h.sup.Stop("sin_eula")); code != CodeNotRunning {
		t.Errorf("got %q", code)
	}
	if code := codeOf(h.sup.Send("sin_eula", "say hola")); code != CodeNotRunning {
		t.Errorf("got %q", code)
	}
	for _, bad := range []string{"", "   ", "say a\nop yo"} {
		if code := codeOf(h.sup.Send("sin_eula", bad)); code != CodeCommandInvalid {
			t.Errorf("%q: got %q", bad, code)
		}
	}
}

func TestStartRejectsRunningAndPortConflicts(t *testing.T) {
	h := newHarness(t)
	h.ready("uno", 25565, "")
	h.ready("mismo_puerto", 25565, "")

	if err := h.sup.Start("uno", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if code := codeOf(h.sup.Start("uno", StartOptions{})); code != CodeAlreadyRunning {
		t.Errorf("got %q", code)
	}

	err := h.sup.Start("mismo_puerto", StartOptions{})
	if codeOf(err) != CodePortInUse {
		t.Fatalf("got %v", err)
	}
	if msg := err.(*i18n.Error).In("en"); !strings.Contains(msg, "25565") || !strings.Contains(msg, "uno") {
		t.Errorf("got %q", msg)
	}
}

func TestStartRejectsIncompatibleJavaUnlessIgnored(t *testing.T) {
	h := newHarness(t)
	h.sup.detectMajor = func(string) (int, error) { return 8, nil }
	h.ready("moderno", 25565, "")
	meta, _ := instance.LoadMeta(instance.Dir("moderno"))
	meta.LoaderType, meta.MCVersion = "paper", "1.21.1"
	if err := instance.SaveMeta(instance.Dir("moderno"), *meta); err != nil {
		t.Fatal(err)
	}

	if code := codeOf(h.sup.Start("moderno", StartOptions{})); code != CodeJavaIncompatible {
		t.Errorf("got %q", code)
	}
	if err := h.sup.Start("moderno", StartOptions{IgnoreJavaMismatch: true}); err != nil {
		t.Errorf("con IgnoreJavaMismatch deberia arrancar igual: %v", err)
	}
}

func TestRestartStartsAgain(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	if err := h.sup.Restart("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for h.count("mi_server", CodeRunning) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("no volvio a arrancar: %v", h.codes("mi_server"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPlayitIsSharedAcrossServers(t *testing.T) {
	h := newHarness(t)
	acquired, released := 0, 0
	h.sup.tunnels.exists = func(string) bool { return true }
	h.sup.tunnels.acquirePlayit = func() error { acquired++; return nil }
	h.sup.tunnels.releasePlayit = func() { released++ }

	for _, name := range []string{"uno", "dos"} {
		h.ready(name, map[string]int{"uno": 25565, "dos": 25566}[name], "")
		meta, _ := instance.LoadMeta(instance.Dir(name))
		meta.TunnelProvider = "playit"
		if err := instance.SaveMeta(instance.Dir(name), *meta); err != nil {
			t.Fatal(err)
		}
		if err := h.sup.Start(name, StartOptions{}); err != nil {
			t.Fatal(err)
		}
		h.waitFor(name, CodeRunning)
	}

	if err := h.sup.Stop("uno"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("uno"))
	h.sup.playitMu.Lock()
	if acquired != 1 || released != 0 {
		t.Errorf("con un servidor todavia usandolo no se deberia cerrar: acquired=%d released=%d", acquired, released)
	}
	h.sup.playitMu.Unlock()

	if err := h.sup.Stop("dos"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("dos"))
	h.sup.playitMu.Lock()
	if released != 1 {
		t.Errorf("al cerrar el ultimo se deberia liberar, released=%d", released)
	}
	h.sup.playitMu.Unlock()
	if got := h.sup.Status("dos").Tunnel; got.Provider != "" {
		t.Errorf("el tunel deberia quedar vacio al detenerse, got %+v", got)
	}
}

func TestMissingTunnelKeepsServerOnLAN(t *testing.T) {
	h := newHarness(t)
	h.sup.tunnels.exists = func(string) bool { return false }
	h.ready("mi_server", 25565, "")
	meta, _ := instance.LoadMeta(instance.Dir("mi_server"))
	meta.TunnelProvider = "ngrok"
	if err := instance.SaveMeta(instance.Dir("mi_server"), *meta); err != nil {
		t.Fatal(err)
	}

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeTunnelMissing)
	h.waitFor("mi_server", CodeRunning)
}

func TestOwnDomainLaunchesNothing(t *testing.T) {
	h := newHarness(t)
	h.sup.tunnels.acquirePlayit = func() error { t.Error("no deberia lanzar Playit"); return nil }
	h.ready("mi_server", 25565, "")
	meta, _ := instance.LoadMeta(instance.Dir("mi_server"))
	meta.TunnelProvider, meta.Domain = instance.DomainTunnel, "mc.ejemplo.com"
	if err := instance.SaveMeta(instance.Dir("mi_server"), *meta); err != nil {
		t.Fatal(err)
	}
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeTunnelDomain)
	h.waitFor("mi_server", CodeRunning)
	if got := h.sup.Status("mi_server").Tunnel; got.Address != "mc.ejemplo.com" {
		t.Errorf("got %+v", got)
	}
}

func TestOpensThePortAndClosesIt(t *testing.T) {
	cases := []struct {
		shared bool
		err    error
		code   string
		router RouterState
	}{
		{false, nil, CodePortOpened, RouterOpen},
		{true, nil, CodePortShared, RouterShared},
		{false, errors.New("sin router"), CodePortFailed, RouterFailed},
	}
	for _, test := range cases {
		h := newHarness(t)
		opened, closed := []string{}, 0
		h.sup.ExtraPorts = func(string) []Port { return []Port{{24454, UDP}} }
		h.sup.tunnels.openPort = func(port int, protocol string) (bool, func(), error) {
			opened = append(opened, fmt.Sprint(protocol, port))
			return test.shared, func() { closed++ }, test.err
		}
		h.ready("mi_server", 25570, "")
		meta, _ := instance.LoadMeta(instance.Dir("mi_server"))
		meta.TunnelProvider, meta.Domain, meta.OpenPort = instance.DomainTunnel, "mc.ejemplo.com", true
		if err := instance.SaveMeta(instance.Dir("mi_server"), *meta); err != nil {
			t.Fatal(err)
		}
		if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
			t.Fatal(err)
		}
		h.waitFor("mi_server", test.code)
		h.waitFor("mi_server", CodeRunning)
		if got := h.sup.Status("mi_server").Tunnel; got.Address != "mc.ejemplo.com" || got.Router != test.router {
			t.Errorf("got %+v", got)
		}
		if err := h.sup.Stop("mi_server"); err != nil {
			t.Fatal(err)
		}
		waitClosed(t, h.sup.Wait("mi_server"))
		want, closes := []string{"TCP25570", "UDP24454"}, 2
		if test.err != nil {
			want, closes = want[:1], 0
		}
		if !slices.Equal(opened, want) || closed != closes {
			t.Errorf("%s: opened=%v closed=%v", test.code, opened, closed)
		}
	}
}

func TestEventsAreKeptPerServer(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "selfstop")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))

	events := h.sup.Events("mi_server")
	if len(events) == 0 || events[len(events)-1].Code != CodeStopped {
		t.Errorf("got %v", events)
	}
	if msg := events[len(events)-1].Message("en"); msg != "Server stopped." {
		t.Errorf("got %q", msg)
	}
}

func TestStopClosesStdinSoTheServerCanExit(t *testing.T) {
	h := newHarness(t)
	h.sup.stopTimeout = time.Hour
	h.ready("mi_server", 25565, "eof")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	h.waitFor("mi_server", CodeStopped)
	if h.count("mi_server", CodeKilled) != 0 {
		t.Error("deberia terminar solo al cerrarle la entrada, sin matarlo")
	}
}

func TestTypedStopGoesThroughStop(t *testing.T) {
	h := newHarness(t)
	h.sup.stopTimeout = time.Hour
	h.ready("mi_server", 25565, "eof")

	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	if err := h.sup.Send("mi_server", "/STOP"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	h.waitFor("mi_server", CodeStopped)
	if h.count("mi_server", CodeCrashed) != 0 {
		t.Errorf("got %v", h.codes("mi_server"))
	}
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("no paso: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPlayersAreTrackedFromTheConsole(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")
	if err := os.WriteFile(filepath.Join(instance.Dir("mi_server"), "server.properties"), []byte("server-port=25565\nmax-players=8\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	for _, command := range []string{"join Steve", "join .BedrockAlex", "join Steve", "leave Steve"} {
		if err := h.sup.Send("mi_server", command); err != nil {
			t.Fatal(err)
		}
	}
	waitUntil(t, "que salga Steve", func() bool { return h.count("mi_server", CodePlayerLeft) == 1 })

	status := h.sup.Status("mi_server")
	if len(status.Players) != 1 || status.Players[0] != "BedrockAlex" || status.MaxPlayers != 8 {
		t.Errorf("got %+v", status)
	}
	if h.count("mi_server", CodePlayerJoined) != 3 {
		t.Errorf("got %v", h.codes("mi_server"))
	}

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	if got := h.sup.Status("mi_server").Players; len(got) != 0 {
		t.Errorf("al detenerse no deberia quedar nadie conectado, got %v", got)
	}
}

func TestStatsAreSampledWhileRunning(t *testing.T) {
	h := newHarness(t)
	h.sup.statsEvery = 20 * time.Millisecond
	var cpu time.Duration
	h.sup.readStats = func(int) (procstats.Sample, error) {
		cpu += 10 * time.Millisecond
		return procstats.Sample{CPU: cpu, Memory: 1 << 30}, nil
	}
	h.ready("mi_server", 25565, "")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)

	waitUntil(t, "que mida la memoria", func() bool { return h.sup.Status("mi_server").MemoryBytes == 1<<30 })
	if h.sup.Status("mi_server").CPUPercent <= 0 {
		t.Error("deberia calcular la CPU")
	}

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	if status := h.sup.Status("mi_server"); status.MemoryBytes != 0 || status.CPUPercent != 0 {
		t.Errorf("detenido no deberia mostrar consumo, got %+v", status)
	}
}

// otherProcessHolds simula que el menu de consola tiene tomada la instancia,
// con el PID del proceso padre del test, que esta vivo y no es este
func otherProcessHolds(t *testing.T, name string) {
	t.Helper()
	content := fmt.Sprintf(`{"pid":%d,"owner":"cli"}`, os.Getppid())
	if err := os.WriteFile(filepath.Join(instance.Dir(name), "instance.lock"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestStartRespectsTheConsoleLock(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")
	otherProcessHolds(t, "mi_server")

	if code := codeOf(h.sup.Start("mi_server", StartOptions{})); code != "instance.locked_cli" {
		t.Fatalf("got %q", code)
	}

	os.Remove(filepath.Join(instance.Dir("mi_server"), "instance.lock"))
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)
	if _, err := os.Stat(filepath.Join(instance.Dir("mi_server"), "instance.lock")); err != nil {
		t.Error("mientras corre deberia tener tomada la instancia")
	}

	if err := h.sup.Stop("mi_server"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, h.sup.Wait("mi_server"))
	if _, err := os.Stat(filepath.Join(instance.Dir("mi_server"), "instance.lock")); !os.IsNotExist(err) {
		t.Error("al terminar deberia soltarla")
	}
}

func TestRestartKeepsWorkingWithTheLock(t *testing.T) {
	h := newHarness(t)
	h.ready("mi_server", 25565, "")
	if err := h.sup.Start("mi_server", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("mi_server", CodeRunning)
	if err := h.sup.Restart("mi_server", StartOptions{}); err != nil {
		t.Fatalf("reiniciar no deberia chocar con su propio bloqueo: %v", err)
	}
	waitUntil(t, "que vuelva a arrancar", func() bool { return h.count("mi_server", CodeRunning) >= 2 })
}
