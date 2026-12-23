// el paquete procstats lee cuanta CPU y memoria usa un proceso, para mostrar
// lo que consume cada servidor
package procstats

import (
	"errors"
	"time"
)

// Sample es una lectura: el tiempo de CPU acumulado desde que arranco el
// proceso y la memoria que tiene en uso ahora
type Sample struct {
	CPU    time.Duration
	Memory uint64
}

var ErrUnsupported = errors.New("procstats: no disponible en este sistema")

// Read lee el proceso. el porcentaje de CPU sale de comparar dos lecturas
func Read(pid int) (Sample, error) {
	return read(pid)
}

// MachineMemory es la RAM que usan todos los programas de la maquina y la que
// tiene, en bytes. la que el sistema ocupa de cache no cuenta como usada
func MachineMemory() (used, total uint64, err error) {
	available, total, err := machineMemory()
	return total - min(available, total), total, err
}

// MachineSample es cuanto trabajo la CPU de toda la maquina y cuanto tiempo
// paso, sumando los nucleos, desde que se encendio
type MachineSample struct {
	Busy, Total time.Duration
}

// MachineCPU lee la CPU de la maquina. el porcentaje sale de comparar dos
func MachineCPU() (MachineSample, error) {
	return machineCPU()
}

// PercentSince es el uso desde una lectura anterior, de 0 a 100
func (s MachineSample) PercentSince(before MachineSample) float64 {
	if s.Total <= before.Total || s.Busy < before.Busy {
		return 0
	}
	return min(100, float64(s.Busy-before.Busy)/float64(s.Total-before.Total)*100)
}

// DiskSpace es lo libre y el tamano del disco donde esta una carpeta, en bytes
func DiskSpace(path string) (free, total uint64, err error) {
	return diskSpace(path)
}

// CPUPercent es el uso entre dos lecturas, sobre el total de la maquina: 100
// es todos los nucleos ocupados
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
