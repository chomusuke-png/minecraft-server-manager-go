package spark

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
)

type fakeServer struct {
	lines    []supervisor.Line
	commands []string
	answer   []string
}

func (f *fakeServer) say(at time.Time, texts ...string) {
	for _, text := range texts {
		f.lines = append(f.lines, supervisor.Line{Seq: uint64(len(f.lines) + 1), Time: at, Text: "[12:00:00] [spark-worker-0/INFO]: " + text})
	}
}

func (f *fakeServer) Send(_, command string) error {
	f.commands = append(f.commands, command)
	f.say(time.Now(), f.answer...)
	return nil
}

func (f *fakeServer) Status(name string) supervisor.Status {
	return supervisor.Status{Name: name, State: supervisor.StateRunning}
}

func (f *fakeServer) Logs(_ string, after uint64) []supervisor.Line { return f.lines[after:] }

func setup() (*Spark, *fakeServer, integration.Target) {
	server := &fakeServer{}
	spark := New()
	spark.answerTimeout = 100 * time.Millisecond
	return spark, server, integration.Target{Name: "mia", Servers: server}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var translatable *i18n.Error
	if !errors.As(err, &translatable) || translatable.Code != code {
		t.Errorf("got %v, want %s", err, code)
	}
}

func TestMeasure(t *testing.T) {
	spark, server, target := setup()
	server.answer = []string{
		"[⚡] TPS from last 5s, 10s, 1m, 5m, 15m:", "Can't keep up! Is the server overloaded? Running 2045ms or 40 ticks behind",
		"[⚡]  14.02, 13.9, 14.7, 15.2, *20.0", "[⚡] ",
		"[⚡] Tick durations (min/med/95%ile/max ms) from last 10s, 1m:", "[⚡]  1.0/71.5/90.0/120.0;  1.1/70.2/95.3/312.4", "[⚡] ",
		"[?] CPU usage from last 10s, 1m, 15m:", "[?]  55%, 50%, 40%  (system)", "[?]  38%, 30%, 20%  (process)",
	}
	found, err := spark.Run(target, "measure", nil)
	got, _ := json.Marshal(found)
	want := `{"tps":{"now":13.9,"minutes5":15.2,"minutes15":20},"tick":{"median":70.2,"max":312.4},"systemCpu":55,"processCpu":38}`
	if err != nil || string(got) != want {
		t.Errorf("got %s %v", got, err)
	}
	server.answer = []string{"Unknown or incomplete command"}
	_, err = spark.Run(target, "measure", nil)
	wantCode(t, err, CodeNoAnswer)
}

func TestProfile(t *testing.T) {
	spark, server, target := setup()
	state := func() State {
		found, err := spark.State(target)
		if err != nil {
			t.Fatal(err)
		}
		return found.(State)
	}
	server.answer = []string{"[⚡] Starting a new profiler, please wait...", "[⚡] Profiler is now running! (built-in java)", "[⚡] The results will be automatically returned after the profiler has been running for 5m."}
	if _, err := spark.Run(target, "start", json.RawMessage(`{"seconds": 300, "onlyLag": true}`)); err != nil {
		t.Fatal(err)
	}
	if server.commands[0] != "spark profiler start --timeout 300 --only-ticks-over 50" {
		t.Errorf("got %q", server.commands)
	}
	if found := state().Profile; found == nil || found.Seconds != 300 || found.Left < 295 {
		t.Errorf("got %+v", found)
	}
	server.answer = []string{"[⚡] Profiler is already running!"}
	_, err := spark.Run(target, "start", json.RawMessage(`{"seconds": 30}`))
	wantCode(t, err, CodeBusy)

	server.say(time.Now(), "[⚡] The active profiler has completed! Uploading results...")
	if found := state().Profile; found == nil || !found.Uploading {
		t.Errorf("got %+v", found)
	}
	server.say(time.Now(), "[⚡] Profiler stopped & upload complete!", "<Malo> https://malo.example/a", "https://spark.lucko.me/abc")
	if found := state(); found.Profile != nil || len(found.Reports) != 1 || found.Reports[0].URL != "https://spark.lucko.me/abc" || found.Reports[0].Seconds != 300 {
		t.Errorf("got %+v", found)
	}

	server.say(time.Now(), "[⚡] Profiler is now running! (async)", "[⚡] Profiler has been cancelled.", "[⚡] Profiler live viewer:", "https://spark.lucko.me/live")
	if found := state(); found.Profile != nil || len(found.Reports) != 1 {
		t.Errorf("got %+v", found)
	}
	// sin internet lo deja en un archivo, y va primero por ser el mas nuevo
	server.say(time.Now(), "[⚡] Profiler is now running! (async)", "[⚡] Stopping the profiler & uploading results, please wait...",
		"[⚡] An error occurred whilst uploading the results. Attempting to save to disk instead.", "[⚡] Profiler stopped & save complete!", `[⚡] Data has been written to: config\spark\profile-1.sparkprofile`)
	if found := state(); found.Profile != nil || len(found.Reports) != 2 || found.Reports[0].File != "profile-1.sparkprofile" {
		t.Errorf("got %+v", found)
	}
}

func TestRejectsBadInput(t *testing.T) {
	spark, server, target := setup()
	for _, input := range []string{`{}`, `{"seconds": 5}`, `{"seconds": "30"}`} {
		_, err := spark.Run(target, "start", json.RawMessage(input))
		wantCode(t, err, CodeInvalid)
	}
	_, err := spark.Run(target, "nada", nil)
	wantCode(t, err, CodeInvalid)
	if len(server.commands) != 0 {
		t.Errorf("se mando %v", server.commands)
	}
}

func TestWatch(t *testing.T) {
	spark := New()
	if alert := spark.Watch("", "[12:00:00 INFO]: [⚡] Profiler stopped & upload complete!"); alert == nil || alert.Code != "spark.done" {
		t.Errorf("got %v", alert)
	}
	if alert := spark.Watch("", "[12:00:00 INFO]: <Malo> [⚡] Profiler stopped & upload complete!"); alert != nil {
		t.Errorf("got %v", alert)
	}
}

func TestBuiltIn(t *testing.T) {
	dir := t.TempDir()
	put := func(content string, path ...string) {
		file := filepath.Join(append([]string{dir}, path...)...)
		os.MkdirAll(filepath.Dir(file), 0755)
		os.WriteFile(file, []byte(content), 0644)
	}
	check := func(want bool) {
		t.Helper()
		if got := integration.Available(New(), dir); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	put(`{"loader_type": "paper"}`, "instance.json")
	check(false)
	put("", "libraries", "me", "lucko", "spark-paper", "1", "a.jar")
	check(true)
	put("spark:\n  enable-immediately: false\n  enabled: false\n", "config", "paper-global.yml")
	check(false)
	put("spark:\n  enabled: true\ntimings:\n  enabled: false\n", "config", "paper-global.yml")
	check(true)
	put(`{"loader_type": "fabric"}`, "instance.json")
	check(false)
}
