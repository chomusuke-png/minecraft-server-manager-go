package properties

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

func UseWorld(serverDir, name string) error {
	return Set(serverDir, map[string]string{"level-name": escape(name)})
}

// Minecraft crea el mundo al iniciar, con lo que digan estas claves
func NewWorld(serverDir, name, seed, levelType string) error {
	return Set(serverDir, map[string]string{
		"level-name": escape(name),
		"level-seed": escape(strings.TrimSpace(seed)),
		"level-type": escapePropertyValue(levelType),
	})
}

// Java lee el archivo como latin1 en las versiones viejas: lo que no es ASCII va
// como \uXXXX, que entienden todas
func escape(value string) string {
	var out strings.Builder
	for _, char := range value {
		switch {
		case char == '\\' || char == ':':
			out.WriteString(`\` + string(char))
		case char < ' ' || char > '~':
			for _, unit := range utf16.Encode([]rune{char}) {
				fmt.Fprintf(&out, `\u%04X`, unit)
			}
		default:
			out.WriteRune(char)
		}
	}
	return out.String()
}

func Unescape(value string) string {
	var units []uint16
	chars := []rune(value)
	for i := 0; i < len(chars); i++ {
		if chars[i] == '\\' && i+1 < len(chars) {
			i++
			if chars[i] == 'u' && i+4 < len(chars) {
				if unit, err := strconv.ParseUint(string(chars[i+1:i+5]), 16, 16); err == nil {
					units = append(units, uint16(unit))
					i += 4
					continue
				}
			}
		}
		units = utf16.AppendRune(units, chars[i])
	}
	return string(utf16.Decode(units))
}
