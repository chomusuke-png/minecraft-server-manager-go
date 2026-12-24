package procstats

import (
	"errors"
	"time"
)

type Sample struct {
	CPU    time.Duration
	Memory uint64
}

var ErrUnsupported = errors.New("procstats: no disponible en este sistema")

func Read(pid int) (Sample, error) {
	return read(pid)
}

// la que el sistema ocupa de cache no cuenta como usada
func MachineMemory() (used, total uint64, err error) {
	available, total, err := machineMemory()
	return total - min(available, total), total, err
}

type MachineSample struct {
	Busy, Total time.Duration
}

func MachineCPU() (MachineSample, error) {
	return machineCPU()
}

func (s MachineSample) PercentSince(before MachineSample) float64 {
	if s.Total <= before.Total || s.Busy < before.Busy {
		return 0
	}
	return min(100, float64(s.Busy-before.Busy)/float64(s.Total-before.Total)*100)
}

func DiskSpace(path string) (free, total uint64, err error) {
	return diskSpace(path)
}

func CPUPercent(before, after Sample, elapsed time.Duration, cpus int) float64 {
	if elapsed <= 0 || cpus <= 0 || after.CPU < before.CPU {
		return 0
	}
	percent := float64(after.CPU-before.CPU) / float64(elapsed) / float64(cpus) * 100
	if percent > 100 {
		return 100
	}
	return percent
}
