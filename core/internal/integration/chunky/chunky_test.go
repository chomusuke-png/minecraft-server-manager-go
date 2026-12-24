package chunky

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	answers  map[string][]string
}

func (f *fakeServer) say(at time.Time, texts ...string) {
	for _, text := range texts {
		f.lines = append(f.lines, supervisor.Line{Seq: uint64(len(f.lines) + 1), Time: at, Text: text})
	}
}

func (f *fakeServer) Send(_, command string) error {
	f.commands = append(f.commands, command)
	f.say(time.Now(), "> "+command)
	f.say(time.Now(), f.answers[command]...)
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

func putJar(t *testing.T, entry, content string, path ...string) {
	t.Helper()
	file := filepath.Join(path...)
	os.MkdirAll(filepath.Dir(file), 0755)
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	jar := zip.NewWriter(out)
	inside, _ := jar.Create(entry)
	inside.Write([]byte(content))
	jar.Close()
}

func setup(t *testing.T) (*Chunky, *fakeServer, integration.Target) {
	dir := t.TempDir()
	putJar(t, "plugin.yml", "name: Chunky\nversion: 1.4.40\n", dir, "plugins", "Chunky.jar")
	server := &fakeServer{state: supervisor.StateRunning, started: time.Now().Add(-time.Minute), answers: map[string][]string{}}
	chunky := New()
	chunky.answerTimeout = 100 * time.Millisecond
	return chunky, server, integration.Target{Name: "mia", Dir: dir, Servers: server}
}

func stateOf(t *testing.T, c *Chunky, target integration.Target) State {
	t.Helper()
	state, err := c.State(target)
	if err != nil {
		t.Fatal(err)
	}
	return state.(State)
}

const saved = "world=world\ncancelled=false\ncenter-x=0.0\ncenter-z=0.0\nradius=1500.0\nshape=circle\nchunks=47\ntime=7193\n"

func TestTasks(t *testing.T) {
	c, server, target := setup(t)
	now := time.Now()
	if got := stateOf(t, c, target); len(got.Tasks) != 0 || !slices.Equal(got.Worlds, []string{"world", "world_nether", "world_the_end"}) {
		t.Fatalf("got %+v", got)
	}
	only := func() Task {
		t.Helper()
		got := stateOf(t, c, target)
		if len(got.Tasks) != 1 {
			t.Fatalf("got %+v", got.Tasks)
		}
		return got.Tasks[0]
	}

	server.say(now, "[13:44:16 INFO]: \x1b[32m[Chunky] Tarea en world. Chunks procesados: 21 (0,06%), tiempo estimado restante: 1:54:31, Promedio de: 5,2 cps, Chunk actual: 5, 2\x1b[0m")
	if got := only(); got != (Task{World: "world", State: Running, Chunks: 21, Percent: 0.06, Left: 6871, Rate: 5.2}) {
		t.Errorf("got %+v", got)
	}
	put(t, saved, target.Dir, "plugins", "Chunky", "tasks", "world.properties")
	server.say(now, "[13:44:41] [Server thread/INFO]: [Chunky] Task running for world. Processed: 324 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27")
	if got := only(); got.Shape != "circle" || got.Radius != 1500 || got.Total != 35721 || got.Chunks != 324 || got.State != Running {
		t.Errorf("got %+v", got)
	}

	server.say(now, "[13:44:42 INFO]: <Steve> [Chunky] Task paused for world.")
	server.say(now, "[13:44:42 INFO]: [Chunky] Task paused for world_nether.")
	if got := only(); got.State != Running {
		t.Errorf("got %+v", got)
	}
	server.say(now, "[13:44:43 INFO]: [Chunky] Task paused for world.")
	if got := only(); got.State != Paused || got.Chunks != 47 || got.Percent < 0.13 || got.Percent > 0.14 {
		t.Errorf("got %+v", got)
	}

	server.lines = nil
	server.say(server.started.Add(-time.Second), "[Chunky] Task running for world. Processed: 324 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27")
	if got := only(); got.State != Paused {
		t.Errorf("got %+v", got)
	}
	server.say(now.Add(-30*time.Second), "[Chunky] Task running for world. Processed: 324 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27")
	if got := only(); got.State != Paused {
		t.Errorf("got %+v", got)
	}
	server.state = supervisor.StateStopped
	if got := only(); got.State != Paused || stateOf(t, c, target).Running {
		t.Errorf("got %+v", got)
	}

	put(t, strings.NewReplacer("false", "true", "=47", "=35721").Replace(saved), target.Dir, "plugins", "Chunky", "tasks", "world.properties")
	if got := only(); got.State != Done || got.Percent != 100 {
		t.Errorf("got %+v", got)
	}
	put(t, strings.Replace(saved, "false", "true", 1), target.Dir, "plugins", "Chunky", "tasks", "world.properties")
	if got := stateOf(t, c, target); len(got.Tasks) != 0 {
		t.Errorf("got %+v", got.Tasks)
	}
	server.state = supervisor.StateRunning
	server.say(now, "[Chunky] Task finished for world. Processed: 225 chunks (100.00%), Total time: 0:00:12")
	if got := only(); got.State != Done || got.Chunks != 225 {
		t.Errorf("got %+v", got)
	}
}

func TestWatch(t *testing.T) {
	c, _, target := setup(t)
	done := "[13:44:36 INFO]: [Chunky] Task finished for world_nether. Processed: 225 chunks (100.00%), Total time: 0:00:12"
	if alert := c.Watch(target.Dir, done); alert == nil || alert.Code != "chunky.done" || alert.Params["world"] != "world_nether" || alert.Params["main"] != false {
		t.Errorf("got %+v", alert)
	}
	if alert := c.Watch(target.Dir, strings.Replace(done, "world_nether", "world", 1)); alert == nil || alert.Params["main"] != true {
		t.Errorf("got %+v", alert)
	}
	for _, line := range []string{
		"[Chunky] Task running for world. Processed: 324 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27",
		"[Chunky] Task stopped for world.",
		"<Steve> " + done[17:],
		"Done (29.834s)! For help, type \"help\"",
	} {
		if alert := c.Watch(target.Dir, line); alert != nil {
			t.Errorf("%s: %+v", line, alert)
		}
	}
}

func TestSettings(t *testing.T) {
	c, server, target := setup(t)
	put(t, "language: en\nsilent: true\nupdate-interval: 60\n", target.Dir, "plugins", "Chunky", "config.yml")
	server.say(time.Now(), "[Chunky] This plugin will not function correctly when pause-when-empty-seconds is enabled.")
	server.say(time.Now().Add(-50*time.Second), "[Chunky] Task running for world. Processed: 3 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27")
	got := stateOf(t, c, target)
	if !got.Silent || !got.Restart || len(got.Tasks) != 1 || got.Tasks[0].State != Running {
		t.Errorf("got %+v", got)
	}
}

func TestAsMod(t *testing.T) {
	c, _, target := setup(t)
	os.Rename(filepath.Join(target.Dir, "plugins", "Chunky.jar"), filepath.Join(target.Dir, "plugins", "Chunky.jar.disabled"))
	if jar := c.Jar(target.Dir); jar != "" {
		t.Errorf("got %q", jar)
	}
	putJar(t, "fabric.mod.json", `{"id": "chunky"}`, target.Dir, "mods", "Chunky-Fabric.jar")
	os.MkdirAll(filepath.Join(target.Dir, "world", "dimensions", "aether", "the_aether"), 0755)
	put(t, strings.Replace(saved, "world=world", "world=minecraft:overworld", 1), target.Dir, "config", "chunky", "tasks", "minecraft", "overworld.properties")
	got := stateOf(t, c, target)
	if c.Jar(target.Dir) != "Chunky-Fabric.jar" || !slices.Contains(got.Worlds, "aether:the_aether") || len(got.Tasks) != 1 || got.Tasks[0].World != "minecraft:overworld" {
		t.Errorf("got %+v", got)
	}
}

func TestRun(t *testing.T) {
	c, server, target := setup(t)
	code := func(err error) string {
		var found *i18n.Error
		errors.As(err, &found)
		if found == nil {
			return ""
		}
		return found.Code
	}
	run := func(action, input string) (Answer, error) {
		answer, err := c.Run(target, action, json.RawMessage(input))
		if err != nil {
			return Answer{}, err
		}
		return answer.(Answer), nil
	}

	start := "chunky start world circle 0 -200 1500 1500"
	server.answers[start] = []string{
		"[Chunky] Task running for world_nether. Processed: 3 chunks (0.91%), ETA: 0:43:56, Rate: 13.4 cps, Current: 2, 27",
		"[Chunky] The server only has 1 GB disk space remaining. If you wish to start anyway, type '/chunky confirm'.",
	}
	answer, err := run("start", `{"world": "world", "shape": "circle", "radius": 1500, "x": 0, "z": -200}`)
	if err != nil || !answer.Confirm || !strings.HasPrefix(answer.Message, "The server only") {
		t.Errorf("got %+v %v", answer, err)
	}

	server.commands = nil
	server.answers["chunky cancel world"] = []string{"[Chunky] If you are sure you want to cancel, type '/chunky confirm'."}
	server.answers["chunky confirm"] = []string{"[Chunky] Task cancelled for world."}
	if answer, err := run("cancel", `{"world": "world"}`); err != nil || answer.Confirm || !slices.Equal(server.commands, []string{"chunky cancel world", "chunky confirm"}) {
		t.Errorf("got %+v %v %v", answer, err, server.commands)
	}
	if _, err := run("pause", `{"world": "world"}`); code(err) != CodeNoAnswer {
		t.Errorf("got %v", err)
	}

	server.commands = nil
	for _, each := range [][2]string{
		{"start", `{"world": "world\nstop", "shape": "circle", "radius": 1500}`},
		{"start", `{"world": "otro", "shape": "circle", "radius": 1500}`},
		{"start", `{"world": "world", "shape": "circle; stop", "radius": 1500}`},
		{"start", `{"world": "world", "shape": "circle", "radius": 1}`},
		{"start", `{"world": "world", "shape": "circle", "radius": 1500, "x": 30000001}`},
		{"start", `{"radius": "x"}`},
		{"trim", `{"world": "world"}`},
	} {
		if _, err := run(each[0], each[1]); code(err) != CodeInvalid {
			t.Errorf("%v: %v", each, err)
		}
	}
	if len(server.commands) != 0 {
		t.Errorf("no deberia haber mandado nada: %v", server.commands)
	}
}

func TestArclightWorlds(t *testing.T) {
	chunky, server, target := setup(t)
	os.MkdirAll(filepath.Join(target.Dir, "world", "DIM-1"), 0755)
	os.MkdirAll(filepath.Join(target.Dir, "world", "DIM1"), 0755)
	if got := stateOf(t, chunky, target).Worlds; !slices.Equal(got, []string{"world", "world/DIM-1", "world/DIM1"}) {
		t.Errorf("got %v", got)
	}
	server.say(time.Now(), "[Chunky] Task running for world/DIM-1. Processed: 47 chunks (58,02%), ETA: 0:00:01, Rate: 28,2 cps, Current: -4, -3")
	if tasks := stateOf(t, chunky, target).Tasks; len(tasks) != 1 || tasks[0].World != "world/DIM-1" || tasks[0].Chunks != 47 {
		t.Errorf("got %+v", tasks)
	}

	os.MkdirAll(filepath.Join(target.Dir, "world_nether"), 0755)
	if got := stateOf(t, chunky, target).Worlds; got[1] != "world_nether" {
		t.Errorf("got %v", got)
	}
}

func TestSavedWorldsAreNotOffered(t *testing.T) {
	c, server, target := setup(t)
	put(t, "", target.Dir, "world", "level.dat")
	put(t, "", target.Dir, "abierto", "level.dat")
	put(t, "", target.Dir, "abierto", "session.lock")
	put(t, "", target.Dir, "guardado", "level.dat")
	put(t, "", target.Dir, "guardado", "session.lock")
	before := server.started.Add(-time.Hour)
	os.Chtimes(filepath.Join(target.Dir, "guardado", "session.lock"), before, before)
	put(t, "world=guardado\nradius=100\nchunks=5\ncancelled=false\n", target.Dir, "plugins", "Chunky", "tasks", "guardado.properties")

	state := stateOf(t, c, target)
	if slices.Contains(state.Worlds, "guardado") || !slices.Contains(state.Worlds, "abierto") || !slices.Contains(state.Worlds, "world_nether") {
		t.Errorf("got %v", state.Worlds)
	}
	if len(state.Tasks) != 1 || !state.Tasks[0].Unloaded {
		t.Errorf("got %+v", state.Tasks)
	}
}

func TestTasksFollowTheirWorld(t *testing.T) {
	dir := t.TempDir()
	c := New()
	plugin := func(world string) string { return "world=" + world + "\nchunks=5\n" }
	for _, name := range []string{"casa", "casa_nether", "casa2"} {
		put(t, plugin(name), dir, "plugins", "Chunky", "tasks", name+".properties")
	}
	put(t, "world=minecraft:overworld\nchunks=1\n", dir, "config", "chunky", "tasks", "minecraft", "overworld.properties")
	seen := func() string {
		var names []string
		for name, task := range savedTasks(dir) {
			names = append(names, name+strings.Repeat("!", int(task.chunks/9)))
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	check := func(err error, want string) {
		t.Helper()
		if got := seen(); err != nil || got != want {
			t.Errorf("got %v %q, want %q", err, got, want)
		}
	}
	check(c.WorldUsed(dir, "casa", "nuevo"), "casa casa2 casa_nether")
	put(t, "world=minecraft:overworld\nchunks=9\n", dir, "config", "chunky", "tasks", "minecraft", "overworld.properties")
	check(c.WorldRenamed(dir, "casa", "hogar"), "casa2 hogar hogar_nether minecraft:overworld!")
	check(c.WorldUsed(dir, "nuevo", "hogar"), "casa2 hogar hogar_nether minecraft:overworld")
	check(c.WorldDeleted(dir, "nuevo", false), "casa2 hogar hogar_nether minecraft:overworld")
	check(c.WorldDeleted(dir, "hogar", true), "casa2")
}
