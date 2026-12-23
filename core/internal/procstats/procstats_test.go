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

func TestMachineMemory(t *testing.T) {
	used, total, err := MachineMemory()
	if errors.Is(err, ErrUnsupported) {
		t.Skip("sin soporte en este sistema")
	}
	if err != nil || total < 256<<20 || total > 1<<46 || used == 0 || used >= total {
		t.Errorf("got %d de %d %v", used, total, err)
	}
}

func TestMachineCPU(t *testing.T) {
	before, err := MachineCPU()
	if errors.Is(err, ErrUnsupported) {
		t.Skip("sin soporte en este sistema")
	}
	if err != nil || before.Total <= 0 || before.Busy <= 0 || before.Busy > before.Total {
		t.Fatalf("got %+v %v", before, err)
	}

	half := MachineSample{Busy: before.Busy + time.Second, Total: before.Total + 2*time.Second}
	if got := half.PercentSince(before); got != 50 {
		t.Errorf("got %v", got)
	}
	if got := before.PercentSince(before); got != 0 {
		t.Errorf("sin que pase el tiempo no hay uso: %v", got)
	}
}

func TestDiskSpace(t *testing.T) {
	free, total, err := DiskSpace(t.TempDir())
	if errors.Is(err, ErrUnsupported) {
		t.Skip("sin soporte en este sistema")
	}
	if err != nil || total == 0 || free > total {
		t.Errorf("got %d de %d %v", free, total, err)
	}
	if _, _, err := DiskSpace("/no/existe/de verdad"); err == nil {
		t.Error("una carpeta que no existe deberia fallar")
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
