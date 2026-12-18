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
