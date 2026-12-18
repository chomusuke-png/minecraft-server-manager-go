// el paquete i18n traduce los mensajes que el core le muestra a las personas.
// los mensajes viajan como un codigo mas sus datos, y recien se pasan a texto
// en el idioma de quien los va a leer: el CLI con este catalogo y el panel web
// con el suyo
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Default es el idioma que se usa cuando no se pidio ninguno o el pedido no
// esta traducido
const Default = "es"

// Params son los datos que se insertan en el texto, por nombre: {file}
type Params map[string]any

//go:embed locales/*.json
var files embed.FS

var catalogs = mustLoad()

func mustLoad() map[string]map[string]string {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}

	loaded := make(map[string]map[string]string, len(entries))
	for _, entry := range entries {
		data, err := files.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", entry.Name(), err))
		}
		loaded[strings.TrimSuffix(entry.Name(), ".json")] = catalog
	}
	return loaded
}

// Languages son los idiomas disponibles, ordenados
func Languages() []string {
	languages := make([]string, 0, len(catalogs))
	for language := range catalogs {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	return languages
}

// Normalize deja un idioma pedido ("en-US", "ES") en uno disponible, o en el
// default si no hay
func Normalize(language string) string {
	language = strings.ToLower(strings.TrimSpace(language))
	if base, _, found := strings.Cut(language, "-"); found {
		language = base
	}
	if _, ok := catalogs[language]; ok {
		return language
	}
	return Default
}

// Has dice si el codigo existe en el catalogo del idioma default
func Has(code string) bool {
	_, ok := catalogs[Default][code]
	return ok
}

var placeholder = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// T traduce un codigo. si falta en el idioma pedido usa el default, y si
// tampoco esta devuelve el codigo, para que se note sin romper nada
func T(language, code string, params Params) string {
	text, ok := catalogs[Normalize(language)][code]
	if !ok {
		if text, ok = catalogs[Default][code]; !ok {
			return code
		}
	}

	return placeholder.ReplaceAllStringFunc(text, func(match string) string {
		name := match[1 : len(match)-1]
		value, ok := params[name]
		if !ok {
			return match
		}
		return format(value)
	})
}

func format(value any) string {
	switch v := value.(type) {
	case []string:
		return strings.Join(v, ", ")
	case error:
		return v.Error()
	}
	return fmt.Sprint(value)
}

// Error es un error que se puede traducir: el codigo y los datos llegan
// intactos hasta quien lo muestra
type Error struct {
	Code   string
	Params Params
	// la causa original, si la hay
	Err error
}

// NewError arma un error traducible
func NewError(code string, params Params) *Error {
	return &Error{Code: code, Params: params}
}

// Wrap arma un error traducible que conserva la causa para errors.Is y As
func Wrap(err error, code string, params Params) *Error {
	return &Error{Code: code, Params: params, Err: err}
}

// Error es el texto en el idioma del programa (SetLanguage), que es el de la
// consola. el panel no lo usa: traduce con In al idioma de cada navegador
func (e *Error) Error() string {
	return e.In(Language())
}

// In es el texto en un idioma
func (e *Error) In(language string) string {
	return T(language, e.Code, e.Params)
}

func (e *Error) Unwrap() error {
	return e.Err
}
