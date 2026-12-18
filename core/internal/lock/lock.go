// el paquete lock evita que el menu de consola y el panel web usen la misma
// instancia a la vez: dos procesos de Java sobre el mismo mundo lo pueden
// corromper. quien usa una instancia deja instance.lock en su carpeta con su
// PID, y el resto lo respeta
package lock

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"minecraft-manager/internal/i18n"
)

// Owner es quien tiene tomada la instancia
type Owner string

const (
	OwnerCLI   Owner = "cli"
	OwnerPanel Owner = "panel"
)

const fileName = "instance.lock"

type info struct {
	PID   int       `json:"pid"`
	Owner Owner     `json:"owner"`
	Since time.Time `json:"since"`
}

// Lock es una instancia tomada. Release la libera
type Lock struct {
	path string
}

// isAlive se reemplaza en los tests
var isAlive = processAlive

// Acquire toma la instancia. si ya la tiene otro proceso que sigue vivo,
// devuelve un error que dice quien. un bloqueo de un proceso que ya no existe
// (se corto la luz, lo mataron) se descarta y se toma
func Acquire(instanceDir, instanceName string, owner Owner) (*Lock, error) {
	path := filepath.Join(instanceDir, fileName)
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			data, _ := json.Marshal(info{PID: os.Getpid(), Owner: owner, Since: time.Now()})
			_, writeErr := file.Write(data)
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				os.Remove(path)
				return nil, errors.Join(writeErr, closeErr)
			}
			return &Lock{path: path}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}

		held, ok := read(path)
		if ok && isAlive(held.PID) {
			return nil, heldError(instanceName, held)
		}
		// abandonado: se borra y se vuelve a intentar, una sola vez para no
		// pelear con otro proceso que lo este tomando justo ahora
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	held, _ := read(path)
	return nil, heldError(instanceName, held)
}

func heldError(instanceName string, held info) error {
	code := "instance.locked_panel"
	if held.Owner == OwnerCLI {
		code = "instance.locked_cli"
	}
	return i18n.NewError(code, i18n.Params{"name": instanceName, "pid": held.PID})
}

// Release libera la instancia. se puede llamar mas de una vez
func (l *Lock) Release() {
	if l == nil || l.path == "" {
		return
	}
	os.Remove(l.path)
	l.path = ""
}

// HeldBy dice quien tiene tomada la instancia, si es otro proceso vivo. un
// bloqueo de este mismo proceso no cuenta: el panel ya sabe lo que hace
func HeldBy(instanceDir string) (Owner, bool) {
	held, ok := read(filepath.Join(instanceDir, fileName))
	if !ok || held.PID == os.Getpid() || !isAlive(held.PID) {
		return "", false
	}
	return held.Owner, true
}

func read(path string) (info, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return info{}, false
	}
	var held info
	if err := json.Unmarshal(data, &held); err != nil || held.PID <= 0 {
		// un archivo roto no protege nada: se trata como abandonado
		return info{}, false
	}
	return held, true
}
