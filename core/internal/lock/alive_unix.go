//go:build !windows

package lock

import (
	"errors"
	"syscall"
)

// la señal 0 no le hace nada al proceso: solo dice si existe. EPERM es que
// existe pero es de otro usuario
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
