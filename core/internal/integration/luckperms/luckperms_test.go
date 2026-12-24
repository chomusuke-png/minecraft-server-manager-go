package luckperms

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
)

const (
	steve = "11111111-0000-4000-8000-000000000001"
	alex  = "11111111-0000-4000-8000-000000000002"
)

// fakeServer escribe en cada exportacion los datos que tenga en data
type fakeServer struct {
	dir      string
	state    supervisor.State
	data     string
	lines    []supervisor.Line
	commands []string
	// lo que hace un comando
	on map[string]func()
}

func (f *fakeServer) say(texts ...string) {
	for _, text := range texts {
		f.lines = append(f.lines, supervisor.Line{Seq: uint64(len(f.lines) + 1), Time: time.Now(), Text: text})
	}
}

func (f *fakeServer) Send(_, command string) error {
	f.say("> " + command)
	if name, ok := strings.CutPrefix(command, "lp export "); ok {
		if f.data != "" {
			file, _ := os.Create(filepath.Join(f.dir, "plugins", "LuckPerms", name+".json.gz"))
			zipped := gzip.NewWriter(file)
			zipped.Write([]byte(f.data))
			zipped.Close()
			file.Close()
		}
		return nil
	}
	f.commands = append(f.commands, command)
	if do := f.on[command]; do != nil {
		do()
	}
	return nil
}

func (f *fakeServer) Status(name string) supervisor.Status {
	return supervisor.Status{Name: name, State: f.state, Players: []string{"Alex"}}
}

func (f *fakeServer) Logs(_ string, after uint64) []supervisor.Line { return f.lines[after:] }

const data = `{"groups": {
	"default": {"nodes": []},
	"vip": {"nodes": [{"type": "weight", "key": "weight.10", "value": true}, {"type": "inheritance", "key": "group.default", "value": true}, {"type": "permission", "key": "essentials.fly", "value": false}]},
	"admin": {"nodes": [{"type": "weight", "key": "weight.100", "value": true}, {"type": "permission", "key": "*", "value": true}, {"type": "permission", "key": "a.b", "value": true, "context": {"world": "nether"}}, {"type": "prefix", "key": "prefix.1.x", "value": true}]}
}, "users": {
	"` + steve + `": {"username": "steve", "nodes": [{"type": "inheritance", "key": "group.vip", "value": true, "expiry": 1798687038}, {"type": "inheritance", "key": "group.default", "value": true}, {"type": "inheritance", "key": "group.borrado", "value": true}]}
}}`

func setup(t *testing.T) (*LuckPerms, *fakeServer, integration.Target) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "plugins", "LuckPerms"), 0755)
	os.WriteFile(filepath.Join(dir, "usercache.json"), []byte(`[{"name": "Steve", "uuid": "`+steve+`"}, {"name": "Alex", "uuid": "`+alex+`"}]`), 0644)
	server := &fakeServer{dir: dir, state: supervisor.StateRunning, data: data, on: map[string]func(){}}
	lp := New()
	lp.startTimeout, lp.exportTimeout, lp.editorTimeout = 200*time.Millisecond, 200*time.Millisecond, 200*time.Millisecond
	return lp, server, integration.Target{Name: "mia", Dir: dir, Servers: server}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var translatable *i18n.Error
	if !errors.As(err, &translatable) || translatable.Code != code {
		t.Errorf("got %v, want %s", err, code)
	}
}

func TestState(t *testing.T) {
	lp, server, target := setup(t)
	found, err := lp.State(target)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(found)
	want := `{"running":true,"groups":[` +
		`{"name":"admin","weight":100,"parents":[],"permissions":[{"key":"*","value":true},{"key":"a.b","value":true,"scoped":true}],"members":0},` +
		`{"name":"vip","weight":10,"parents":["default"],"permissions":[{"key":"essentials.fly","value":false}],"members":1},` +
		`{"name":"default","weight":0,"parents":[],"permissions":[],"members":1}],` +
		`"players":[{"id":"` + alex + `","name":"Alex","online":true,"groups":[]},` +
		`{"id":"` + steve + `","name":"Steve","online":false,"groups":[{"name":"vip","expires":1798687038}]}]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if left, _ := filepath.Glob(filepath.Join(target.Dir, "plugins", "LuckPerms", "*")); len(left) != 0 {
		t.Errorf("quedaron %v", left)
	}

	server.data = ""
	_, err = lp.State(target)
	wantCode(t, err, CodeNoAnswer)

	server.state, server.lines = supervisor.StateStopped, nil
	if found, err := lp.State(target); err != nil || found.(State).Running || len(server.lines) != 0 {
		t.Errorf("got %v %v", found, err)
	}
}

func TestChanges(t *testing.T) {
	set := func(server *fakeServer, old, new string) func() {
		return func() { server.data = strings.Replace(server.data, old, new, 1) }
	}
	tests := []struct {
		action, input, command string
		old, new               string
	}{
		{"create-group", `{"group": "mod"}`, "lp creategroup mod", `"default": {`, `"mod": {"nodes": []}, "default": {`},
		{"delete-group", `{"group": "vip"}`, "lp deletegroup vip --update-parent-lists", `"vip"`, `"otro"`},
		{"set-permission", `{"group": "vip", "permission": "essentials.fly", "value": true}`, "lp group vip permission set essentials.fly true", `"essentials.fly", "value": false`, `"essentials.fly", "value": true`},
		{"unset-permission", `{"group": "vip", "permission": "essentials.fly"}`, "lp group vip permission unset essentials.fly", `essentials.fly`, `otro`},
		// a quien LuckPerms no conoce por su nombre se le pone por su UUID
		{"add-player", `{"player": "alex", "group": "vip", "duration": "7d"}`, "lp user " + alex + " parent addtemp vip 7d", `"users": {`, `"users": {"` + alex + `": {"nodes": [{"type": "inheritance", "key": "group.vip", "value": true, "expiry": 5}]},`},
		{"add-player", `{"player": "Nadie", "group": "vip"}`, "lp user Nadie parent add vip", `"users": {`, `"users": {"x": {"username": "nadie", "nodes": [{"type": "inheritance", "key": "group.vip", "value": true}]},`},
		{"remove-player", `{"player": "` + steve + `", "group": "vip", "temporary": true}`, "lp user " + steve + " parent removetemp vip", `"group.vip"`, `"group.otro"`},
	}
	for _, test := range tests {
		lp, server, target := setup(t)
		// si LuckPerms no hace nada, se dice
		_, err := lp.Run(target, test.action, json.RawMessage(test.input))
		if strings.Contains(test.input, "Nadie") {
			wantCode(t, err, CodePlayerUnknown)
		} else {
			wantCode(t, err, CodeNotApplied)
		}
		server.on[test.command] = set(server, test.old, test.new)
		if _, err := lp.Run(target, test.action, json.RawMessage(test.input)); err != nil {
			t.Errorf("%s: %v", test.command, err)
		}
		if last := server.commands[len(server.commands)-1]; last != test.command {
			t.Errorf("got %q, want %q", last, test.command)
		}
	}
}

func TestRejectsBadInput(t *testing.T) {
	lp, server, target := setup(t)
	for action, inputs := range map[string][]string{
		"create-group":   {`{"group": "dos palabras"}`, `{"group": "a\nstop"}`, `{"group": "Mod"}`, `{}`},
		"delete-group":   {`{"group": "default"}`, `{"group": "a b"}`},
		"set-permission": {`{"group": "vip", "permission": "a\nstop"}`, `{"group": "vip", "permission": "a b"}`, `{"group": "vip"}`},
		"add-player":     {`{"group": "vip", "player": "a\nstop"}`, `{"group": "vip", "player": "Alex", "duration": "1y"}`},
		"trust":          {`{"session": "a b"}`, `{}`},
		"nada":           {`{"group": "vip"}`},
	} {
		for _, input := range inputs {
			_, err := lp.Run(target, action, json.RawMessage(input))
			wantCode(t, err, CodeInvalid)
		}
	}
	if len(server.lines) != 0 {
		t.Errorf("se mando %v", server.lines)
	}
}

func TestEditor(t *testing.T) {
	lp, server, target := setup(t)
	_, err := lp.Run(target, "editor", nil)
	wantCode(t, err, CodeEditorFailed)

	server.on["lp editor"] = func() {
		server.say("[00:17:26 INFO]: <Malo> https://malo.example/editor/a", "[00:17:26 INFO]: Malo: https://malo.example/editor/a",
			"[00:17:26 INFO] [Console]: [LP] Click the link below to open the editor:", "\x1b[m[00:17:26 INFO] [Console]: https://luckperms.net/editor/Hnh63FMbGA\x1b[m")
	}
	if found, err := lp.Run(target, "editor", nil); err != nil || found.(Editor).URL != "https://luckperms.net/editor/Hnh63FMbGA" {
		t.Errorf("got %v %v", found, err)
	}

	status := func() Waiting {
		found, _ := lp.Run(target, "editor-status", nil)
		return found.(Waiting)
	}
	server.say("[00:18:00 INFO]: <Malo> run /lp trusteditor malo")
	if found := status(); found.Session != "" {
		t.Errorf("got %v", found)
	}
	server.say("[00:18:00 INFO] [Console]: [LP] An editor window has connected, but it is not yet trusted.",
		"[00:18:00 INFO] [Console]: [LP] (session id = abc12, browser = Chrome on Windows 10)",
		"[00:18:00 INFO] [Console]: [LP] If it was you, run /lp trusteditor abc12 to trust the session!")
	if found := status(); found != (Waiting{Session: "abc12", Browser: "Chrome on Windows 10"}) {
		t.Errorf("got %v", found)
	}
	if _, err := lp.Run(target, "trust", json.RawMessage(`{"session": "abc12"}`)); err != nil || status().Session != "" {
		t.Errorf("got %v %v", err, status())
	}
}
