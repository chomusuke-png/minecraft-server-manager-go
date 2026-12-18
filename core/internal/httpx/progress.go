package httpx

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
)

const (
	progressBarWidth       = 30
	progressRedrawInterval = 100 * time.Millisecond
)

type ProgressReader struct {
	Reader io.Reader
	Total  int64
	// Path es el archivo que se esta descargando, para que quien escucha sepa
	// de que descarga es cada aviso
	Path string

	read      int64
	startedAt time.Time
	lastPrint time.Time
}

func (pr *ProgressReader) Read(p []byte) (int, error) {
	n, err := pr.Reader.Read(p)
	pr.read += int64(n)

	if pr.Total <= 0 {
		return n, err
	}

	if pr.startedAt.IsZero() {
		pr.startedAt = time.Now()
	}

	now := time.Now()
	if err != nil || now.Sub(pr.lastPrint) >= progressRedrawInterval {
		pr.lastPrint = now
		fmt.Print(formatProgressLine(pr.read, pr.Total, now.Sub(pr.startedAt)))
		notify(Progress{Path: pr.Path, Read: pr.read, Total: pr.Total})
	}

	return n, err
}

func formatProgressLine(read, total int64, elapsed time.Duration) string {
	fraction := float64(read) / float64(total)
	if fraction > 1 {
		fraction = 1
	}
	if fraction < 0 {
		fraction = 0
	}

	filled := int(fraction * progressBarWidth)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", progressBarWidth-filled)

	return i18n.S("\r[*] Descargando... [%s] %5.1f%%  %s/%s  %s",
		bar, fraction*100, formatMB(read), formatMB(total), formatSpeed(read, elapsed))
}

func formatMB(bytes int64) string {
	return fmt.Sprintf("%.1fMB", float64(bytes)/(1024*1024))
}

func formatSpeed(bytesRead int64, elapsed time.Duration) string {
	seconds := elapsed.Seconds()
	if seconds <= 0 {
		return "-- KB/s"
	}

	bytesPerSec := float64(bytesRead) / seconds
	if bytesPerSec >= 1024*1024 {
		return fmt.Sprintf("%.1f MB/s", bytesPerSec/(1024*1024))
	}
	return fmt.Sprintf("%.0f KB/s", bytesPerSec/1024)
}

// Progress es un aviso de avance de una descarga
type Progress struct {
	Path  string
	Read  int64
	Total int64
}

var (
	listenersMu sync.Mutex
	listeners   = map[int]func(Progress){}
	nextID      int
)

// OnProgress recibe el avance de todas las descargas, cada pocas decimas de
// segundo. el panel lo usa para mostrar la barra de las tareas: cada tarea se
// queda con las de su carpeta. stop deja de escuchar
func OnProgress(listener func(Progress)) (stop func()) {
	listenersMu.Lock()
	id := nextID
	nextID++
	listeners[id] = listener
	listenersMu.Unlock()

	return func() {
		listenersMu.Lock()
		delete(listeners, id)
		listenersMu.Unlock()
	}
}

func notify(progress Progress) {
	listenersMu.Lock()
	current := make([]func(Progress), 0, len(listeners))
	for _, listener := range listeners {
		current = append(current, listener)
	}
	listenersMu.Unlock()

	for _, listener := range current {
		listener(progress)
	}
}
