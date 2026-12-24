package relaunch

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"minecraft-manager/internal/approot"
)

const (
	good = "good"
	bad  = "bad"
)

// los programas de estos tests son copias de este mismo binario, y lo que hacen
// depende de un texto que se les agrega al final
func TestMain(m *testing.M) {
	if os.Getenv("MSM_TEST_FOLDER") == "" {
		os.Exit(m.Run())
	}
	folder := os.Getenv("MSM_TEST_FOLDER")
	log := func(text string) {
		file, _ := os.OpenFile(filepath.Join(folder, "log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		_, _ = file.WriteString(text + "\n")
		file.Close()
	}
	self, _ := os.Executable()
	content, _ := os.ReadFile(self)
	kind := string(content[len(content)-4:])
	log(kind)
	if kind != good {
		os.Exit(3)
	}
	_ = os.WriteFile(os.Getenv(readyEnv), nil, 0600)
	if code, err := strconv.Atoi(os.Getenv("MSM_TEST_EXIT")); err == nil {
		os.Exit(code)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	log("cerrado")
	os.Exit(0)
}

func program(t *testing.T, path, kind string) {
	t.Helper()
	content, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for len(kind) < 4 {
		kind = " " + kind
	}
	if err := os.WriteFile(path, append(content, kind...), 0755); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (self, folder string) {
	t.Helper()
	folder = t.TempDir()
	t.Chdir(folder)
	t.Setenv("MSM_TEST_FOLDER", folder)
	name := "msm"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if approot.Dir() != "." {
		t.Skip("los datos no van en la carpeta actual")
	}
	return filepath.Join(folder, name), folder
}

func logged(folder string) string {
	data, _ := os.ReadFile(filepath.Join(folder, "log"))
	return string(data)
}

func TestAVersionThatDoesNotOpenIsUndone(t *testing.T) {
	self, folder := setup(t)
	t.Setenv("MSM_TEST_EXIT", "0")
	program(t, self, bad)
	program(t, self+".old", good)
	if err := Save(State{From: "v1.0.0", To: "v1.1.0", Old: self + ".old", Servers: []string{"mia"}}); err != nil {
		t.Fatal(err)
	}
	if code := keepOpen(self, nil, nil, 20*time.Second); code != 0 {
		t.Errorf("got %d", code)
	}
	if got := logged(folder); got != " bad\ngood\n" {
		t.Errorf("got %q", got)
	}
	state, ok := load()
	if !ok || !state.Failed || len(state.Servers) != 1 {
		t.Errorf("la version vieja tiene que saber que paso: %+v", state)
	}
}

func TestWithoutAWorkingVersionItGivesUp(t *testing.T) {
	self, folder := setup(t)
	program(t, self, bad)
	program(t, self+".old", bad)
	_ = Save(State{Old: self + ".old"})
	if code := keepOpen(self, nil, nil, 20*time.Second); code != 3 {
		t.Errorf("got %d", code)
	}
	if got := logged(folder); got != " bad\n bad\n" {
		t.Errorf("got %q", got)
	}
}

func TestASignalClosesThePanel(t *testing.T) {
	self, folder := setup(t)
	program(t, self, good)
	signals := make(chan os.Signal, 1)
	go func() {
		for logged(folder) == "" {
			time.Sleep(10 * time.Millisecond)
		}
		signals <- os.Interrupt
	}()
	if code := keepOpen(self, nil, signals, 20*time.Second); code != 0 {
		t.Errorf("got %d", code)
	}
	if got := logged(folder); got != "good\ncerrado\n" {
		t.Errorf("got %q", got)
	}
}
