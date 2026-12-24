package bluemap

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
)

type fakeServer struct {
	state    supervisor.State
	started  time.Time
	lines    []supervisor.Line
	commands []string
	on       map[string]func()
}

// say escribe como el servidor: solo la primera linea lleva la hora
func (f *fakeServer) say(texts ...string) {
	for _, text := range texts {
		f.lines = append(f.lines, supervisor.Line{Seq: uint64(len(f.lines) + 1), Time: time.Now(), Text: text})
	}
}

func (f *fakeServer) Send(_, command string) error {
	f.commands = append(f.commands, command)
	f.say("> " + command)
	if do := f.on[command]; do != nil {
		do()
	}
	return nil
}

func (f *fakeServer) Status(name string) supervisor.Status {
	return supervisor.Status{Name: name, State: f.state, StartedAt: f.started}
}

func (f *fakeServer) Logs(_ string, after uint64) []supervisor.Line { return f.lines[after:] }

func put(t *testing.T, content string, path ...string) {
	t.Helper()
	file := filepath.Join(path...)
	os.MkdirAll(filepath.Dir(file), 0755)
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

const webserverConf = "# The port\r\nenabled: true\r\n\r\n# Default is 8100\r\nport: 8100 # aca\r\n\r\nlog: {\r\n  file: \"x\"\r\n}\r\n"

func setup(t *testing.T) (*BlueMap, *fakeServer, integration.Target) {
	dir := t.TempDir()
	config := filepath.Join(dir, "plugins", "BlueMap")
	put(t, "# accept-download: false es lo normal\r\naccept-download: false\r\n", config, "core.conf")
	put(t, webserverConf, config, "webserver.conf")
	put(t, "world: \"world\"\ndimension: \"minecraft:the_nether\"\nname: \"Rojo # 1\"\nsorting: 100\n", config, "maps", "world_nether.conf")
	put(t, "dimension: \"minecraft:overworld\"\nname: \"world\"\nsorting: 0\n", config, "maps", "world.conf")
	server := &fakeServer{state: supervisor.StateRunning, started: time.Now().Add(-time.Hour), on: map[string]func(){}}
	bluemap := New()
	bluemap.answerTimeout = 200 * time.Millisecond
	return bluemap, server, integration.Target{Name: "mia", Dir: dir, Servers: server}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var translatable *i18n.Error
	if !errors.As(err, &translatable) || translatable.Code != code {
		t.Errorf("got %v, want %s", err, code)
	}
}

func stateOf(t *testing.T, b *BlueMap, target integration.Target) State {
	t.Helper()
	state, err := b.State(target)
	if err != nil {
		t.Fatal(err)
	}
	return state.(State)
}

func TestActivate(t *testing.T) {
	bluemap, server, target := setup(t)
	if got := stateOf(t, bluemap, target).Phase; got != PhaseSetup {
		t.Errorf("got %s", got)
	}
	// nunca acepta solo
	_, err := bluemap.Run(target, "activate", nil)
	wantCode(t, err, CodeInvalid)
	if bluemap.Address(target) != "" || len(server.commands) != 0 {
		t.Errorf("se activo sin aceptar: %v", server.commands)
	}

	// el puerto lo usa otro programa
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	taken := busy.Addr().(*net.TCPAddr).Port
	dir := filepath.Join(target.Dir, "plugins", "BlueMap")
	put(t, strings.Replace(webserverConf, "port: 8100", "port: "+strconv.Itoa(taken), 1), dir, "webserver.conf")

	found, err := bluemap.Run(target, "activate", json.RawMessage(`{"accept": true}`))
	if err != nil {
		t.Fatal(err)
	}
	if state := found.(State); state.Phase != PhaseLoading || state.OpenPort != 0 || len(state.Maps) != 2 {
		t.Errorf("got %+v", state)
	}
	if web := readWebserver(dir); !web.local || web.port == taken {
		t.Errorf("got %+v", web)
	}
	content := readConfig(dir, "webserver.conf")
	if !strings.Contains(content, "# Default is 8100\r\n") || !strings.Contains(content, "file: \"x\"") || strings.Count(content, "port:") != 1 {
		t.Errorf("perdio lo demas: %q", content)
	}
	if core := readConfig(dir, "core.conf"); !strings.HasPrefix(core, "# accept-download: false es lo normal\r\n") || !accepted(dir) {
		t.Errorf("got %q", core)
	}
	if len(server.commands) != 1 || server.commands[0] != "bluemap reload" {
		t.Errorf("got %v", server.commands)
	}
}

// ready lo deja activado y atendiendo
func ready(t *testing.T, target integration.Target) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	dir := filepath.Join(target.Dir, "plugins", "BlueMap")
	put(t, "accept-download: true\n", dir, "core.conf")
	put(t, "port: "+strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)+"\n", dir, "webserver.conf")
}

func TestState(t *testing.T) {
	bluemap, server, target := setup(t)
	ready(t, target)
	server.say("[02:46:06 INFO]: \x1b[1mBlueMap Status >", " ? 1 render-thread is running", " ⛏ map world is currently being updated", " ├ progress: 12,345%", " ├ remaining time: 2 hours 5 minutes", " └ updating region (0, 0)",
		"[02:46:06] [BlueMap-FJP-0/INFO]: ", "BlueMap Maps >", " ? world", " ├ is currently being updated: 12,345%", " └ has 2 pending tasks", " ? world_nether", " └ has 1 pending task", "[02:46:07 INFO]: <Malo> 99%")
	state := stateOf(t, bluemap, target)
	got, _ := json.Marshal(state)
	want := `{"phase":"ready","paused":false,"maps":[{"id":"world","dimension":"overworld","name":"world","state":"drawing","percent":12.345},{"id":"world_nether","dimension":"nether","name":"Rojo # 1","state":"waiting","percent":0}],"left":"2 hours 5 minutes","openPort":` + strconv.Itoa(state.OpenPort) + `}`
	if string(got) != want || state.OpenPort == 0 {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	page, _ := bluemap.Page(target)
	if text, _ := json.Marshal(page); !strings.HasPrefix(string(text), `{"phase":"ready","drawing":{"id":"world"`) || len(server.commands) != 2 {
		t.Errorf("got %s %v", text, server.commands)
	}
	// la siguiente vez espera un rato, y cuando no queda nada ya no pregunta
	bluemap.Page(target)
	if len(server.commands) != 2 {
		t.Errorf("got %v", server.commands)
	}
	bluemap.asked[target.Dir] = time.Now().Add(-time.Minute)
	server.on["bluemap maps"] = func() { server.say("[1 INFO]: BlueMap Maps >", " ? world", " ? world_nether") }
	page, _ = bluemap.Page(target)
	if text, _ := json.Marshal(page); string(text) != `{"phase":"ready","drawing":null}` || len(server.commands) != 4 {
		t.Errorf("got %s %v", text, server.commands)
	}
	bluemap.asked[target.Dir] = time.Now().Add(-time.Minute)
	bluemap.Page(target)
	if len(server.commands) != 4 {
		t.Errorf("got %v", server.commands)
	}

	put(t, `{"render-threads-enabled": false, "maps": {"world_nether": {"update-enabled": false}}}`, target.Dir, "bluemap", "pluginState.json")
	if state := stateOf(t, bluemap, target); !state.Paused || state.Maps[1].State != Frozen || state.Left != "" {
		t.Errorf("got %+v", state)
	}

	server.state = supervisor.StateStopped
	if state := stateOf(t, bluemap, target); state.Phase != PhaseStopped || bluemap.Address(target) != "" {
		t.Errorf("got %+v", state)
	}
}

func TestActions(t *testing.T) {
	bluemap, server, target := setup(t)
	ready(t, target)
	server.on["bluemap maps"] = func() { server.say("[1 INFO]: BlueMap Maps >", " ? world", " ? world_nether") }
	saved := func(content string) func() {
		return func() { put(t, content, target.Dir, "bluemap", "pluginState.json") }
	}
	server.on["bluemap stop"] = saved(`{"render-threads-enabled": false}`)
	server.on["bluemap start"] = saved(`{"render-threads-enabled": true}`)
	server.on["bluemap freeze world"] = saved(`{"maps": {"world": {"update-enabled": false}}}`)
	server.on["bluemap purge world_nether"] = func() { server.say("[1 INFO]: Scheduled a new task to purge map world_nether") }

	for _, test := range [][2]string{{"pause", `{}`}, {"resume", `{}`}, {"freeze", `{"map": "world"}`}, {"redraw", `{"map": "world_nether"}`}, {"refresh", `{}`}} {
		if _, err := bluemap.Run(target, test[0], json.RawMessage(test[1])); err != nil {
			t.Errorf("%s: %v", test[0], err)
		}
	}
	// no contesta
	_, err := bluemap.Run(target, "unfreeze", json.RawMessage(`{"map": "world"}`))
	wantCode(t, err, CodeNoAnswer)

	server.commands = nil
	for _, test := range [][2]string{{"redraw", `{"map": "world"}`}, {"freeze", `{"map": "otro"}`}, {"freeze", `{"map": "world\nstop"}`}, {"nada", `{"map": "world"}`}} {
		_, err := bluemap.Run(target, test[0], json.RawMessage(test[1]))
		wantCode(t, err, CodeInvalid)
	}
	if len(server.commands) != 0 {
		t.Errorf("se mando %v", server.commands)
	}
}
