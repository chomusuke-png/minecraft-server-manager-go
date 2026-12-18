package eula

import (
	"bufio"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/prompt"
	"os"
	"path/filepath"
	"strings"
)

// Accepted dice si la instancia ya tiene el EULA aceptado en su eula.txt
func Accepted(serverDir string) bool {
	content, err := os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	return err == nil && strings.Contains(string(content), "eula=true")
}

// Accept deja el EULA aceptado sin preguntar. quien llama es el que tiene que
// haberle mostrado el EULA al usuario y recibido su respuesta
func Accept(serverDir string) error {
	return os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=true\n"), 0644)
}

func EnsureEulaAccepted(reader *bufio.Reader, serverDir string) error {
	if Accepted(serverDir) {
		return nil
	}

	logx.Warn("\nEl EULA de Minecraft no ha sido aceptado.")

	accepted, ok := prompt.Loop(reader, "[?] ¿Aceptas el EULA? (y/n): ", func(input string) (bool, bool, string) {
		switch strings.ToLower(input) {
		case "y", "s", "si", "yes":
			return true, true, ""
		case "n", "no":
			return false, true, ""
		}
		return false, false, "Entrada incorrecta, reintente."
	})
	if !ok {
		return i18n.Errorf("no se pudo leer la respuesta")
	}

	if !accepted {
		return i18n.Errorf("EULA rechazado por el usuario")
	}

	return Accept(serverDir)
}
