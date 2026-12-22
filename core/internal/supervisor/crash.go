package supervisor

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
)

// crashFile guarda la ultima caida en la carpeta de la instancia, para que el
// aviso siga despues de cerrar el panel
const crashFile = "msm_crash.json"

// cuantas lineas de consola se guardan con la caida, por si Minecraft no
// alcanza a escribir su informe
const crashTailLines = 300

const maxReasonLength = 300

// Crash es la ultima caida de un servidor
type Crash struct {
	Time   time.Time   `json:"time"`
	Code   string      `json:"code"`
	Params i18n.Params `json:"params,omitempty"`
	// no se va a reiniciar solo
	Final bool `json:"final"`
	// el informe que dejo Minecraft o Java, relativo a la instancia
	Report string `json:"report,omitempty"`
	// lo que dice el informe que paso
	Reason string `json:"reason,omitempty"`
	HasLog bool   `json:"has_log"`
	// los mods que parecen ser solo de cliente y no se desactivaron solos
	Suspects []Suspect `json:"suspects,omitempty"`
	// Code y Params como texto. lo completa quien lo muestra, en su idioma
	Message string `json:"message,omitempty"`
}

type storedCrash struct {
	Crash
	Tail []string `json:"tail,omitempty"`
}

func readCrash(dir string) (storedCrash, bool) {
	var stored storedCrash
	data, err := os.ReadFile(filepath.Join(dir, crashFile))
	if err != nil || json.Unmarshal(data, &stored) != nil || stored.Code == "" {
		return storedCrash{}, false
	}
	return stored, true
}

func hasCrash(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, crashFile))
	return err == nil
}

// write dice si se pudo guardar. si no, el aviso igual se ve hasta cerrar el
// panel
func (stored storedCrash) write(dir string) bool {
	data, err := json.MarshalIndent(stored, "", "    ")
	return err == nil && os.WriteFile(filepath.Join(dir, crashFile), data, 0644) == nil
}

// ForgetCrash borra el aviso de caida, cuando alguien vuelve a iniciar el
// servidor a mano
func ForgetCrash(dir string) {
	_ = os.Remove(filepath.Join(dir, crashFile))
}

// CrashLog es lo que hay para leer de la ultima caida: el informe si se puede
// abrir, o si no el final de la consola. source es el archivo de donde sale,
// vacio si es la consola
func CrashLog(dir string) (source, text string, ok bool) {
	stored, ok := readCrash(dir)
	if !ok {
		return "", "", false
	}
	if stored.Report != "" {
		if report, err := files.ReadText(dir, stored.Report); err == nil {
			return stored.Report, report.Content, true
		}
	}
	return "", strings.Join(stored.Tail, "\n"), len(stored.Tail) > 0
}

// findReport busca el informe de caida que se escribio desde since: el de
// Minecraft, o el de Java si se cayo la propia maquina virtual
func findReport(dir string, since time.Time) string {
	// el disco puede redondear la fecha hacia abajo
	since = since.Add(-2 * time.Second)
	newest, found := since, ""
	for _, pattern := range []string{"crash-reports/crash-*.txt", "hs_err_pid*.log"} {
		matches, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
		for _, path := range matches {
			info, err := os.Stat(path)
			if err != nil || !info.ModTime().After(newest) {
				continue
			}
			if relative, err := filepath.Rel(dir, path); err == nil {
				newest, found = info.ModTime(), filepath.ToSlash(relative)
			}
		}
	}
	return found
}

// reportReason saca del informe de Minecraft la descripcion y la excepcion:
//
//	Description: Exception in server tick loop
//
//	java.lang.IllegalStateException: Failed to initialize server
func reportReason(dir, report string) string {
	file, err := os.Open(filepath.Join(dir, filepath.FromSlash(report)))
	if err != nil {
		return ""
	}
	defer file.Close()

	reason := ""
	scanner := bufio.NewScanner(file)
	for lines := 0; scanner.Scan() && lines < 60; lines++ {
		line := strings.TrimSpace(scanner.Text())
		if reason == "" {
			reason, _ = strings.CutPrefix(line, "Description: ")
			if reason == line {
				reason = ""
			}
			continue
		}
		if line != "" {
			reason += " · " + line
			break
		}
	}
	if runes := []rune(reason); len(runes) > maxReasonLength {
		reason = string(runes[:maxReasonLength]) + "…"
	}
	return reason
}

// noteCrash guarda la caida y la deja en el estado del servidor
func (s *Supervisor) noteCrash(srv *server, result runResult, code string, params i18n.Params, suspects []Suspect) {
	stored := storedCrash{Crash: Crash{Time: time.Now(), Code: code, Params: params, Report: result.report, Suspects: suspects}}
	if result.report != "" {
		stored.Reason = reportReason(srv.dir, result.report)
	}

	s.mu.Lock()
	// solo lo que salio en este intento
	first, _ := slices.BinarySearchFunc(srv.logs, result.firstLine, func(line Line, seq uint64) int {
		if line.Seq <= seq {
			return -1
		}
		return 1
	})
	for _, line := range srv.logs[max(first, len(srv.logs)-crashTailLines):] {
		stored.Tail = append(stored.Tail, stripANSI(line.Text))
	}
	stored.HasLog = stored.Report != "" || len(stored.Tail) > 0
	crash := stored.Crash
	srv.crash = &crash
	s.mu.Unlock()

	stored.write(srv.dir)
}

// giveUp deja el servidor caido hasta que alguien lo inicie a mano, con el
// motivo definitivo en el aviso
func (s *Supervisor) giveUp(srv *server, code string, params i18n.Params) {
	stored, ok := readCrash(srv.dir)

	s.mu.Lock()
	// no se modifica el que esta: puede haber un Status apuntandole
	crash := Crash{Time: time.Now()}
	if srv.crash != nil {
		crash = *srv.crash
	}
	crash.Code, crash.Params, crash.Final = code, params, true
	srv.crash = &crash
	s.mu.Unlock()

	if !ok {
		stored = storedCrash{}
	}
	stored.Crash = crash
	saved := stored.write(srv.dir)
	s.mu.Lock()
	srv.crashSaved = saved
	s.mu.Unlock()
	s.finish(srv, StateCrashed, code, params)
}
