//go:build windows

package playit

import (
	"fmt"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// launch abre playit en su propia ventana de consola, vía PowerShell, para
// que el usuario pueda ver su estado (y, en el primer arranque, el link para
// vincular la cuenta) mientras el manager sigue con lo suyo.
func launch(absolutePlayitPath string) (int, error) {
	if Headless {
		return launchHeadless(absolutePlayitPath)
	}
	logx.Info("Lanzando Playit...")

	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		"(Start-Process -FilePath $env:MCM_PLAYIT_PATH -PassThru).Id")
	cmd.Env = append(os.Environ(), "MCM_PLAYIT_PATH="+absolutePlayitPath)

	output, err := cmd.Output()
	if err != nil {
		return 0, i18n.Errorf("error al lanzar ventana de playit: %w", err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(output)))
	if err != nil {
		return 0, i18n.Errorf("no se pudo obtener el PID de playit: %w", err)
	}
	return pid, nil
}

func kill(pid int) {
	logx.Info("Cerrando ventana de Playit...")

	killCommand := exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid), "/T")
	killCommand.Stdout = nil
	killCommand.Stderr = nil
	_ = killCommand.Run()
}

func isAlive(pid int) bool {
	output, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(output), strconv.Itoa(pid))
}

// launchHeadless es como lo arranca el panel web: sin ventana, porque quien lo
// usa puede estar en otra maquina, y con la salida en playit.log, que es de
// donde el panel saca el link para vincular la cuenta. va en su propio grupo
// de procesos para que el Ctrl+C del panel no lo cierre antes de Release
func launchHeadless(absolutePlayitPath string) (int, error) {
	logx.Info("Lanzando Playit (salida en '%s')...", logPath)

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return 0, i18n.Errorf("no se pudo abrir %s: %w", logPath, err)
	}

	cmd := exec.Command(absolutePlayitPath, "--stdout")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | createNoWindow, HideWindow: true}
	output := &ansiStripper{w: logFile}
	cmd.Stdout = output
	cmd.Stderr = output

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return 0, i18n.Errorf("error al lanzar playit: %w", err)
	}
	go func() {
		cmd.Wait()
		logFile.Close()
	}()
	return cmd.Process.Pid, nil
}
