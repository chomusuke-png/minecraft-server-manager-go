package supervisor

import (
	"os"
	"path/filepath"
	"strings"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/properties"
)

// cuantas veces se desactivan mods de cliente en un mismo arranque
const maxClientModRounds = 10

// por que un mod sospechoso no se desactivo solo
const (
	SuspectUnsure    = "unsure"
	SuspectWorked    = "worked"
	SuspectNeeded    = "needed"
	SuspectProtected = "protected"
	SuspectLimit     = "limit"
	SuspectFailed    = "failed"
)

// Suspect es un mod que parece ser solo de cliente
type Suspect struct {
	Mod string `json:"mod"`
	Why string `json:"why"`
	// los mods que no cargan sin este
	NeededBy []string `json:"needed_by,omitempty"`
}

// handleClientMods busca en la caida mods que solo sirven en el cliente.
// desactiva los que no dejan dudas y devuelve el resto, para que decida alguien
func (s *Supervisor) handleClientMods(srv *server, result runResult, round int) (disabled []string, suspects []Suspect) {
	report := ""
	if result.report != "" {
		if content, err := files.ReadText(srv.dir, result.report); err == nil {
			report = content.Content
		}
	}

	s.mu.Lock()
	var console []string
	for _, line := range srv.logs {
		if line.Seq > result.firstLine {
			console = append(console, stripANSI(line.Text))
		}
	}
	s.mu.Unlock()

	hasWorld := worldExists(srv.dir)
	for _, culprit := range mods.ClientCulprits(srv.dir, report, console) {
		suspect := Suspect{Mod: culprit.Jar}
		neededBy := mods.NeededBy(srv.dir, culprit.Jar)
		switch {
		case mods.Protected(srv.dir, culprit.Jar):
			suspect.Why = SuspectProtected
		case !culprit.Sure:
			suspect.Why = SuspectUnsure
		case result.ready || hasWorld && mods.MayHaveWorked(srv.dir, culprit.Jar):
			suspect.Why = SuspectWorked
		case len(neededBy) > 0:
			suspect.Why, suspect.NeededBy = SuspectNeeded, neededBy
		case round >= maxClientModRounds:
			suspect.Why = SuspectLimit
		default:
			if mods.SetEnabled(srv.dir, mods.KindMods, culprit.Jar, false) == nil {
				disabled = append(disabled, culprit.Jar)
				continue
			}
			suspect.Why = SuspectFailed
		}
		suspects = append(suspects, suspect)
	}
	return disabled, suspects
}

func worldExists(dir string) bool {
	name, _ := properties.Value(dir, "level-name")
	if name = strings.TrimSpace(name); name == "" {
		name = "world"
	}
	_, err := os.Stat(filepath.Join(dir, name, "level.dat"))
	return err == nil
}
