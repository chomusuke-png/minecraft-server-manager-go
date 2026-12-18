package app

import (
	"bufio"
	"fmt"
	"minecraft-manager/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/prompt"
	"minecraft-manager/internal/updater"
)

const (
	appName      = "MINECRAFT SERVER MANAGER"
	appAuthor    = "chomusuke-png (Zumito)"
	headerWidth  = 90
	headerMargin = "  "
)

func runMenuLoop(reader *bufio.Reader, cfg *config.Config, version string) string {
	for {
		selectedInstanceDir, action := selectInstanceFlow(reader, cfg, version)
		if selectedInstanceDir == "" {
			return ""
		}

		if action == "update" || action == "delete" {
			// actualizar y borrar tocan los archivos: no con el panel usandola
			instanceLock, err := lock.Acquire(selectedInstanceDir, filepath.Base(selectedInstanceDir), lock.OwnerCLI)
			if err != nil {
				logx.Error("%v", err)
				continue
			}
			if action == "update" {
				if err := updater.UpdateLoader(selectedInstanceDir, reader, cfg.JavaPath); err != nil {
					logx.Error("Error actualizando loader: %v", err)
				}
			} else if err := instance.DeleteInstance(reader, selectedInstanceDir); err != nil {
				logx.Error("Error borrando instancia: %v", err)
			}
			instanceLock.Release()
			continue
		}

		return selectedInstanceDir
	}
}

func selectInstanceFlow(reader *bufio.Reader, cfg *config.Config, version string) (string, string) {
	instances, err := instance.GetAvailableInstances()
	if err != nil {
		logx.Error("Error leyendo instancias: %v", err)
		return "", ""
	}

	clearScreen()

	printHeader(version)
	printInstances(instances)
	printActions()

	result, ok := prompt.Loop(reader, "\n[?] Opción: ", func(input string) (menuChoice, bool, string) {
		choice := strings.ToUpper(input)

		switch choice {
		case "Q":
			return menuChoice{}, true, ""

		case "C":
			path, err := instance.CreateInstance(reader, cfg.RAMGB)
			if err != nil {
				logx.Error("Error creando instancia: %v", err)
				return menuChoice{}, true, ""
			}
			return menuChoice{path: path}, true, ""

		case "U":
			if len(instances) == 0 {
				return menuChoice{}, false, "No hay instancias disponibles para actualizar."
			}
			return menuChoice{path: selectExistingInstance(reader, instances, i18n.Mark("actualizar")), action: "update"}, true, ""

		case "D":
			if len(instances) == 0 {
				return menuChoice{}, false, "No hay instancias disponibles para borrar."
			}
			return menuChoice{path: selectExistingInstance(reader, instances, i18n.Mark("borrar")), action: "delete"}, true, ""

		default:
			idx, err := strconv.Atoi(choice)
			if err != nil || idx < 1 || idx > len(instances) {
				return menuChoice{}, false, "Entrada incorrecta, reintente."
			}
			return menuChoice{path: filepath.Join(instance.InstancesRootDir, instances[idx-1])}, true, ""
		}
	})

	if !ok {
		return "", ""
	}
	return result.path, result.action
}

// printHeader muestra el nombre del proyecto con la version del ejecutable
// alineada al margen derecho, y el autor debajo
func printHeader(version string) {
	if version == "" {
		version = "dev"
	}

	line := strings.Repeat("=", headerWidth)
	title := headerMargin + appName
	// el margen se descuenta dos veces: el de la izquierda ya viene en title y
	// el de la derecha es el que despega la version del borde
	padding := headerWidth - len(title) - len(version) - len(headerMargin)
	if padding < 1 {
		padding = 1
	}

	fmt.Println("\n" + line)
	i18n.Printf("%s%s%s\n", title, strings.Repeat(" ", padding), version)
	i18n.Printf("%spor %s\n", headerMargin, appAuthor)
	fmt.Println(line)
}

func printInstances(instances []string) {
	i18n.Println("\nINSTANCIAS")

	if len(instances) == 0 {
		i18n.Println("  (no hay instancias creadas)")
		return
	}

	printInstanceTable(instances, "  ")
}

// printInstanceTable imprime la tabla numerada de instancias, con el
// encabezado de columnas alineado sobre la primera de ellas
func printInstanceTable(instances []string, indent string) {
	header, rows := instance.FormatInstanceTable(instances)
	numberWidth := len(strconv.Itoa(len(instances)))

	i18n.Printf("%s%s%s\n", indent, strings.Repeat(" ", numberWidth+2), header)
	for i, row := range rows {
		i18n.Printf("%s%*d) %s\n", indent, numberWidth, i+1, row)
	}
}

func printActions() {
	i18n.Println("\nACCIONES")
	i18n.Println("  C) crear nueva instancia")
	i18n.Println("  U) actualizar loader de una instancia")
	i18n.Println("  D) borrar una instancia")
	i18n.Println("  Q) salir")
}

type menuChoice struct {
	path   string
	action string
}

func clearScreen() {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "cls")
	} else {
		cmd = exec.Command("clear")
	}
	cmd.Stdout = os.Stdout
	cmd.Run()
}

func selectExistingInstance(reader *bufio.Reader, instances []string, purpose string) string {
	i18n.Printf("\n[?] Selecciona la instancia a %s:\n", i18n.Translate(purpose))
	printInstanceTable(instances, "  ")

	path, ok := prompt.Loop(reader, "[?] Opción: ", func(input string) (string, bool, string) {
		idx, err := strconv.Atoi(input)
		if err != nil || idx < 1 || idx > len(instances) {
			return "", false, "Entrada incorrecta, reintente."
		}
		return filepath.Join(instance.InstancesRootDir, instances[idx-1]), true, ""
	})
	if !ok {
		return ""
	}
	return path
}
