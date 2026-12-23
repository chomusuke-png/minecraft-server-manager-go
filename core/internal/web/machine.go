package web

import (
	"net/http"
	"sync"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/procstats"
)

const (
	// lo menos que tiene que durar una medida para no ir a los saltos
	machineMinSpan = 2 * time.Second
	// con una lectura mas vieja saldria un promedio de hace rato
	machineMaxSpan = time.Minute
	// la primera medida no tiene con que comparar: se espera un poco
	machineFirstSpan = 300 * time.Millisecond
)

// machineCPU mide la CPU de la maquina entre un pedido y el siguiente, asi no
// hay que estar midiendo si nadie mira
type machineCPU struct {
	mu      sync.Mutex
	last    procstats.MachineSample
	at      time.Time
	percent float64
}

func (m *machineCPU) read() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.at) > machineMaxSpan {
		first, err := procstats.MachineCPU()
		if err != nil {
			return 0
		}
		m.last, m.at = first, time.Now()
		time.Sleep(machineFirstSpan)
	} else if time.Since(m.at) < machineMinSpan {
		// otro navegador acaba de preguntar
		return m.percent
	}
	now, err := procstats.MachineCPU()
	if err != nil {
		return 0
	}
	m.percent = now.PercentSince(m.last)
	m.last, m.at = now, time.Now()
	return m.percent
}

// handleMachine da la CPU y la RAM de la maquina, con lo que usan todos los
// programas. son 0 si no se saben
func (s *Server) handleMachine(w http.ResponseWriter, r *http.Request) {
	used, total, _ := procstats.MachineMemory()
	var memory float64
	if total > 0 {
		memory = float64(used) / float64(total) * 100
	}
	writeJSON(w, http.StatusOK, map[string]float64{"cpuPercent": s.machine.read(), "memoryPercent": memory})
}

const (
	lowDisk = 5 << 30
	// en un disco chico, 5 GB puede ser lo normal
	lowDiskShare = 10
)

func isLowDisk(free, total uint64) bool {
	return total > 0 && free < min(lowDisk, total/lowDiskShare)
}

// handleDisk da lo que queda libre donde estan los servidores y si es poco: un
// mundo que no se puede guardar entero queda danado
func (s *Server) handleDisk(w http.ResponseWriter, r *http.Request) {
	free, total, _ := procstats.DiskSpace(approot.Dir())
	writeJSON(w, http.StatusOK, map[string]any{"free": free, "low": isLowDisk(free, total)})
}
