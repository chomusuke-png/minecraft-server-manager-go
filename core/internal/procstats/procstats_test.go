package procstats

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestReadOwnProcess(t *testing.T) {
	before, err := Read(os.Getpid())
	if errors.Is(err, ErrUnsupported) {
		t.Skip("sin soporte en este sistema")
	}
	if err != nil {
		t.Fatal(err)
	}
	if before.Memory == 0 {
		t.Error("el proceso del test deberia usar algo de memoria")
	}

	// gasta algo de CPU para que la segunda lectura sea mayor
	deadline := time.Now().Add(50 * time.Millisecond)
	for x := 0; time.Now().Before(deadline); x++ {
		_ = x * x
	}
	after, err := Read(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if after.CPU < before.CPU {
		t.Errorf("el tiempo de CPU no deberia bajar: %v -> %v", before.CPU, after.CPU)
	}
}

func TestReadMissingProcess(t *testing.T) {
	if _, err := Read(999999999); err == nil {
		t.Error("un PID que no existe deberia fallar")
	}
}

func TestCPUPercent(t *testing.T) {
	before := Sample{CPU: time.Second}
	after := Sample{CPU: 3 * time.Second}
	if got := CPUPercent(before, after, 2*time.Second, 2); got != 50 {
		t.Errorf("2 s de CPU en 2 s con 2 nucleos es 50%%, got %v", got)
	}
	if got := CPUPercent(after, before, time.Second, 4); got != 0 {
		t.Errorf("si baja (otro proceso con el mismo PID) deberia ser 0, got %v", got)
	}
}
