package integration

import (
	"regexp"
	"strings"

	"minecraft-manager/internal/supervisor"
)

var lineStart = regexp.MustCompile(`^(?:\s*(?:\[[^\]]*\]|\([^)]*\)):?)*\s*`)

// un jugador podria escribir lo mismo que un plugin en el chat, pero su nombre
// queda al principio
func Message(line string) string {
	text := strings.TrimSpace(supervisor.PlainText(line))
	return text[len(lineStart.FindString(text)):]
}

func LastSeq(target Target) uint64 {
	lines := target.Servers.Logs(target.Name, 0)
	if len(lines) == 0 {
		return 0
	}
	return lines[len(lines)-1].Seq
}
