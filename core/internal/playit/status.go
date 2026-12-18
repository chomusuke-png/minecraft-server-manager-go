package playit

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"

	"minecraft-manager/internal/config"
)

// Status es lo que el panel muestra del agente de Playit
type Status struct {
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
	// el link para vincular el agente a una cuenta, mientras no se haya usado
	ClaimURL string `json:"claimURL,omitempty"`
	Approved bool   `json:"approved"`
	// -1 si todavia no se sabe
	Tunnels int `json:"tunnels"`
}

// cuanto del final de playit.log se lee: el log se agrega entre arranques y lo
// que importa es lo ultimo
const statusTailBytes = 512 * 1024

// CurrentStatus lee el registro de procesos y el final de playit.log. el link
// de vinculacion solo se devuelve con el agente corriendo, porque uno viejo de
// un arranque anterior ya no sirve
func CurrentStatus(cfg *config.Config) Status {
	status := Status{Tunnels: -1}
	if _, err := os.Stat(cfg.PlayitPath); err == nil {
		status.Installed = true
	}

	reg := loadRegistry()
	status.Running = reg.PlayitPID != 0 && isAlive(reg.PlayitPID)

	file, err := os.Open(logPath)
	if err != nil {
		return status
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > statusTailBytes {
		_, _ = file.Seek(-statusTailBytes, io.SeekEnd)
	}

	claim, approved, tunnels := scanLog(file)
	status.Approved = approved
	status.Tunnels = tunnels
	if status.Running {
		status.ClaimURL = claim
	}
	return status
}

// scanLog recorre el log en orden: un link nuevo queda pendiente hasta que
// aparece la aprobacion, y el ultimo conteo de tuneles es el que vale
func scanLog(reader io.Reader) (claim string, approved bool, tunnels int) {
	tunnels = -1
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := ansiSequence.ReplaceAllString(scanner.Text(), "")
		if url := claimURL.FindString(line); url != "" {
			claim = url
			approved = false
			continue
		}
		if strings.Contains(strings.ToLower(line), "approved") {
			claim = ""
			approved = true
			continue
		}
		if count := tunnelCount.FindStringSubmatch(line); count != nil {
			tunnels, _ = strconv.Atoi(count[1])
		}
	}
	return claim, approved, tunnels
}
