package lock

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minecraft-manager/internal/i18n"
)

func codeOf(err error) string {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return translatable.Code
	}
	return ""
}

func TestAcquireAndRelease(t *testing.T) {
	dir := t.TempDir()
	first, err := Acquire(dir, "mi_server", OwnerPanel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir, "mi_server", OwnerCLI); codeOf(err) != "instance.locked_panel" {
		t.Errorf("mientras esta tomada nadie mas deberia poder, got %v", err)
	}
	first.Release()
	first.Release()

	second, err := Acquire(dir, "mi_server", OwnerCLI)
	if err != nil {
		t.Fatalf("al liberarla deberia poder tomarse: %v", err)
	}
	second.Release()
	if _, err := os.Stat(filepath.Join(dir, fileName)); !os.IsNotExist(err) {
		t.Error("Release deberia borrar el archivo")
	}
}

func TestHeldByOtherProcess(t *testing.T) {
	dir := t.TempDir()
	original := isAlive
	isAlive = func(pid int) bool { return pid == 4242 }
	defer func() { isAlive = original }()

	os.WriteFile(filepath.Join(dir, fileName), []byte(`{"pid":4242,"owner":"cli"}`), 0644)
	if owner, held := HeldBy(dir); !held || owner != OwnerCLI {
		t.Errorf("got %q %v", owner, held)
	}
	_, err := Acquire(dir, "mi_server", OwnerPanel)
	if codeOf(err) != "instance.locked_cli" {
		t.Fatalf("got %v", err)
	}
	if msg := err.(*i18n.Error).In("en"); !strings.Contains(msg, "4242") {
		t.Errorf("got %q", msg)
	}
}

func TestStaleLockIsTakenOver(t *testing.T) {
	dir := t.TempDir()
	original := isAlive
	isAlive = func(int) bool { return false }
	defer func() { isAlive = original }()

	os.WriteFile(filepath.Join(dir, fileName), []byte(`{"pid":4242,"owner":"cli"}`), 0644)
	if _, held := HeldBy(dir); held {
		t.Error("un proceso muerto no deberia contar")
	}
	lock, err := Acquire(dir, "mi_server", OwnerPanel)
	if err != nil {
		t.Fatalf("deberia tomar un bloqueo abandonado: %v", err)
	}
	lock.Release()

	os.WriteFile(filepath.Join(dir, fileName), []byte(`basura`), 0644)
	if lock, err := Acquire(dir, "mi_server", OwnerPanel); err != nil {
		t.Errorf("un archivo roto deberia tratarse como abandonado: %v", err)
	} else {
		lock.Release()
	}
}

func TestOwnLockIsNotHeldBy(t *testing.T) {
	dir := t.TempDir()
	lock, err := Acquire(dir, "mi_server", OwnerPanel)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if _, held := HeldBy(dir); held {
		t.Error("el bloqueo de este mismo proceso no deberia contar como de otro")
	}
}

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Error("este proceso esta vivo")
	}
	if processAlive(999999999) {
		t.Error("un PID que no existe no deberia estar vivo")
	}
}
