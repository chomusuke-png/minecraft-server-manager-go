package instance

import (
	"bufio"
	"fmt"
	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/prompt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

var InstancesRootDir = approot.Path("instances")

func GetAvailableInstances() ([]string, error) {
	if _, err := os.Stat(InstancesRootDir); os.IsNotExist(err) {
		if err := os.Mkdir(InstancesRootDir, 0755); err != nil {
			return nil, err
		}
		return []string{}, nil
	}

	entries, err := os.ReadDir(InstancesRootDir)
	if err != nil {
		return nil, err
	}

	var instances []string
	for _, entry := range entries {
		if entry.IsDir() {
			instances = append(instances, entry.Name())
		}
	}
	return instances, nil
}

// CreateInstance pregunta el nombre, la RAM y el tunel, y crea la instancia
// con eso ya guardado en su instance.json
func CreateInstance(reader *bufio.Reader, defaultRAMGB int) (string, error) {
	name, ok := prompt.Loop(reader, "\n[?] Nombre para la nueva instancia (sin espacios): ", func(input string) (string, bool, string) {
		if err := ValidateName(input); err != nil {
			return "", false, err.Error() + i18n.Translate(" Entrada incorrecta, reintente.")
		}
		if _, err := os.Stat(Dir(input)); err == nil {
			return "", false, i18n.S("La instancia '%s' ya existe. Entrada incorrecta, reintente.", input)
		}
		return input, true, ""
	})
	if !ok {
		return "", i18n.Errorf("no se pudo leer la entrada")
	}

	ramGB := promptRAM(reader, defaultRAMGB)
	tunnelProvider := PromptTunnelProvider(reader)

	instancePath, err := Create(name, InstanceMeta{RAMGB: ramGB, TunnelProvider: tunnelProvider})
	if err != nil {
		return "", err
	}

	logx.Success("Instancia '%s' creada en '%s' con %dGB de RAM.", name, instancePath, ramGB)
	return instancePath, nil
}

func promptRAM(reader *bufio.Reader, defaultValue int) int {
	promptText := i18n.Translate("[?] RAM asignada en GB") + prompt.Default(prompt.OriginDefault, defaultValue) + ": "
	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || value <= 0 {
			return 0, false, "Error: ingresa un número entero válido mayor a 0."
		}
		return value, true, ""
	})
}

func DeleteInstance(reader *bufio.Reader, instancePath string) error {
	name := filepath.Base(instancePath)

	logx.Warn("\nEsto borra '%s' por completo (mundo, backups, todo). No se puede deshacer.", instancePath)
	confirmed, ok := prompt.Loop(reader, i18n.S("[?] Escribe '%s' para confirmar (Enter para cancelar): ", name), func(input string) (bool, bool, string) {
		if input == "" {
			return false, true, ""
		}
		if input == name {
			return true, true, ""
		}
		return false, false, "No coincide, reintenta (o Enter para cancelar)."
	})
	if !ok || !confirmed {
		logx.Info("Cancelado, no se borró nada.")
		return nil
	}

	if err := os.RemoveAll(instancePath); err != nil {
		return i18n.Errorf("no se pudo borrar '%s': %w", instancePath, err)
	}

	logx.Success("Instancia '%s' borrada.", name)
	return nil
}

// instanceColumns son los encabezados de la tabla de instancias del menu
var instanceColumns = []string{i18n.Mark("NOMBRE"), "MINECRAFT", "LOADER", i18n.Mark("VERSION"), "RAM", i18n.Mark("PUERTO"), i18n.Mark("TUNEL")}

// FormatInstanceTable arma la tabla de instancias
func FormatInstanceTable(names []string) (string, []string) {
	cells := make([][]string, 0, len(names))
	for _, name := range names {
		cells = append(cells, instanceCells(name))
	}

	columns := make([]string, len(instanceColumns))
	for i, column := range instanceColumns {
		columns[i] = i18n.Translate(column)
	}

	widths := make([]int, len(columns))
	for i, column := range columns {
		widths[i] = utf8.RuneCountInString(column)
	}
	for _, row := range cells {
		for i, value := range row {
			if width := utf8.RuneCountInString(value); width > widths[i] {
				widths[i] = width
			}
		}
	}

	rows := make([]string, 0, len(cells))
	for _, row := range cells {
		rows = append(rows, joinColumns(row, widths))
	}
	return joinColumns(columns, widths), rows
}

// instanceCells lee los datos de una instancia y devuelve el valor de cada
// columna, con "-" en los que todavia no existen
func instanceCells(name string) []string {
	summary := summaryOf(name)
	loader, version, loaderVersion, ram := "-", "-", "-", "-"

	if meta := summary.Meta; meta != nil {
		if meta.LoaderType != "" {
			loader = meta.LoaderType
		}
		if meta.MCVersion != "" {
			version = meta.MCVersion
		}
		// vanilla no tiene version propia, y las instancias viejas se crearon
		// antes de que se guardara
		if meta.LoaderVersion != "" {
			loaderVersion = meta.LoaderVersion
		}
		if meta.RAMGB > 0 {
			ram = fmt.Sprintf("%dGB", meta.RAMGB)
		}
	}

	port := "-"
	if summary.Port > 0 {
		port = strconv.Itoa(summary.Port)
	}

	return []string{name, version, loader, loaderVersion, ram, port, summary.Tunnel()}
}

// joinColumns pega los valores de una fila rellenando cada uno hasta el ancho
// de su columna, sin dejar espacios al final de la linea
func joinColumns(values []string, widths []int) string {
	var row strings.Builder
	for i, value := range values {
		if i > 0 {
			row.WriteString("  ")
		}
		row.WriteString(value)
		if i < len(values)-1 {
			row.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(value)))
		}
	}
	return row.String()
}

func PromptRAMUpdate(reader *bufio.Reader, current int) int {
	// 0 es usar el valor global de config.json
	promptText := i18n.Translate("[?] RAM asignada en GB") + prompt.Default(prompt.OriginCurrent, current) + ": "
	if current == 0 {
		promptText = i18n.Mark("[?] RAM asignada en GB [global de config.json]: ")
	}

	return prompt.LoopDefault(reader, promptText, current, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || value <= 0 {
			return 0, false, "Valor inválido, ingresa un número entero mayor a 0."
		}
		return value, true, ""
	})
}

// tunnelProviders es el orden en que se numeran los tuneles en los menus
var tunnelProviders = []struct {
	value string
	label string
}{
	{"playit", "Playit"},
	{"ngrok", "ngrok"},
	{"none", i18n.Mark("Ninguno")},
}

const recommendedTunnel = DefaultTunnel

func PromptTunnelProvider(reader *bufio.Reader) string {
	i18n.Println("\n[?] Túnel para exponer el servidor a internet:")
	return promptTunnel(reader, "")
}

func PromptTunnelProviderUpdate(reader *bufio.Reader, current string) string {
	if current == "" {
		current = recommendedTunnel
	}

	i18n.Println("\n[?] Túnel:")
	return promptTunnel(reader, current)
}

// promptTunnel marca la recomendada y, al actualizar, la actual. Enter elige
// la actual si hay, o la recomendada al crear
func promptTunnel(reader *bufio.Reader, current string) string {
	labels := make([]string, len(tunnelProviders))
	notes := make([]string, len(tunnelProviders))
	for i, provider := range tunnelProviders {
		labels[i] = provider.label
		switch {
		case provider.value == recommendedTunnel && provider.value == current:
			notes[i] = i18n.Mark("recomendado y actual")
		case provider.value == recommendedTunnel:
			notes[i] = i18n.Mark("recomendado")
		case provider.value == current:
			notes[i] = i18n.Mark("actual")
		}
	}
	fmt.Print(prompt.Options("  ", labels, notes))

	defaultValue, enterHint := recommendedTunnel, prompt.EnterPicksRecommended
	if current != "" {
		defaultValue, enterHint = current, prompt.EnterKeepsCurrent
	}

	promptText := prompt.MenuQuestion(len(tunnelProviders), enterHint)
	return prompt.LoopDefault(reader, promptText, defaultValue, func(input string) (string, bool, string) {
		choice, err := strconv.Atoi(input)
		if err != nil || choice < 1 || choice > len(tunnelProviders) {
			return "", false, "Entrada incorrecta, reintente."
		}
		return tunnelProviders[choice-1].value, true, ""
	})
}

func PromptBackupKeepMinUpdate(reader *bufio.Reader, current int) int {
	promptText := i18n.Translate("[?] Mínimo de backups a conservar (0 = el global)") + prompt.Default(prompt.OriginCurrent, current) + ": "
	if current == 0 {
		promptText = i18n.Mark("[?] Mínimo de backups a conservar (0 = el global) [global de config.json]: ")
	}

	return prompt.LoopDefault(reader, promptText, current, func(input string) (int, bool, string) {
		value, err := strconv.Atoi(input)
		if err != nil || value < 0 {
			return 0, false, "Valor inválido, ingresa un número entero mayor o igual a 0."
		}
		return value, true, ""
	})
}
