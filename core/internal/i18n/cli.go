package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
)

// el CLI no usa codigos como el panel: el texto en español es la clave, al
// estilo gettext. asi los mensajes siguen leyendose en el codigo y logx, los
// menus y los errores se traducen solos. cli/<idioma>.json lleva cada texto en
// español con su traduccion; uno que falte se muestra en español, y un test
// revisa que no falte ninguno

//go:embed cli/*.json
var cliFiles embed.FS

var cliCatalogs = mustLoadCLI()

func mustLoadCLI() map[string]map[string]string {
	entries, err := cliFiles.ReadDir("cli")
	if err != nil {
		panic(err)
	}
	loaded := make(map[string]map[string]string, len(entries))
	for _, entry := range entries {
		data, err := cliFiles.ReadFile("cli/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic(fmt.Sprintf("i18n: cli/%s: %v", entry.Name(), err))
		}
		loaded[strings.TrimSuffix(entry.Name(), ".json")] = catalog
	}
	return loaded
}

var current atomic.Value

func init() {
	current.Store(Default)
}

// SetLanguage elige el idioma de los mensajes del programa. se llama al
// arrancar con el language de config.json; vacio sigue el idioma del sistema
func SetLanguage(language string) {
	if strings.TrimSpace(language) == "" {
		current.Store(SystemLanguage())
		return
	}
	current.Store(Normalize(language))
}

// Language es el idioma actual de los mensajes del programa
func Language() string {
	return current.Load().(string)
}

// Translate devuelve el texto en el idioma actual. los saltos de linea del
// principio y del final no son parte de la clave, para que "\nTexto" y "Texto"
// compartan traduccion
func Translate(text string) string {
	language := Language()
	if language == Default {
		return text
	}
	catalog := cliCatalogs[language]
	if catalog == nil {
		return text
	}

	core := strings.Trim(text, "\n")
	translated, ok := catalog[core]
	if !ok || core == "" {
		return text
	}
	start := strings.Index(text, core)
	return text[:start] + translated + text[start+len(core):]
}

// S es fmt.Sprintf con el formato traducido
func S(format string, args ...any) string {
	return fmt.Sprintf(Translate(format), args...)
}

// Errorf es fmt.Errorf con el formato traducido: %w sigue funcionando
func Errorf(format string, args ...any) error {
	return fmt.Errorf(Translate(format), args...)
}

// Printf es fmt.Printf con el formato traducido
func Printf(format string, args ...any) {
	fmt.Printf(Translate(format), args...)
}

// Println traduce cada texto antes de imprimirlo
func Println(texts ...string) {
	translated := make([]any, len(texts))
	for i, text := range texts {
		translated[i] = Translate(text)
	}
	fmt.Println(translated...)
}

// staticError es un error fijo, de los que se crean al cargar el paquete: el
// idioma todavia no se eligio, asi que se traduce recien al mostrarlo
type staticError string

func (e staticError) Error() string {
	return Translate(string(e))
}

// Static crea un error fijo que se muestra en el idioma actual. dos con el
// mismo texto son iguales para errors.Is
func Static(text string) error {
	return staticError(text)
}

// Mark no hace nada: marca un texto que se traduce en otro lado, como las
// opciones de un menu, para que el test del catalogo lo encuentre
func Mark(text string) string {
	return text
}
