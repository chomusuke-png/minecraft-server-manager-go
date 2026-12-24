package integration

import (
	"regexp"
	"strings"

	"minecraft-manager/internal/supervisor"
)

// las partes que el servidor pone antes de cada mensaje, como la hora
var lineStart = regexp.MustCompile(`^(?:\s*(?:\[[^\]]*\]|\([^)]*\)):?)*\s*`)

// Message es una linea de la consola sin colores ni lo que va entre corchetes
// adelante. un jugador podria escribir lo mismo que un plugin en el chat, pero su
// nombre queda al principio
func Message(line string) string {
	text := strings.TrimSpace(supervisor.PlainText(line))
	return text[len(lineStart.FindString(text)):]
}

// LastSeq es la ultima linea que hay en la consola, para leer solo lo que venga
// despues de mandar un comando
func LastSeq(target Target) uint64 {
	lines := target.Servers.Logs(target.Name, 0)
	if len(lines) == 0 {
		return 0
	}
	return lines[len(lines)-1].Seq
}
