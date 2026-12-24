// Package integration es lo que tienen en comun las integraciones: ventanas del
// panel que manejan un plugin o un mod. cada una va en su propia carpeta
package integration

import (
	"encoding/json"

	"minecraft-manager/internal/supervisor"
)

// Servers es lo que una integracion puede hacer con los servidores
type Servers interface {
	Send(name, command string) error
	Status(name string) supervisor.Status
	Logs(name string, after uint64) []supervisor.Line
}

// Target es la instancia sobre la que trabaja
type Target struct {
	Name    string
	Dir     string
	Servers Servers
}

// Alert es algo que paso y que se avisa en todo el panel
type Alert struct {
	// Code dice que texto lleva, y Params lo que va adentro
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

// BuiltIn lo tiene ademas la integracion de algo que algunos servidores ya traen,
// sin un .jar en sus carpetas
type BuiltIn interface {
	BuiltIn(instanceDir string) bool
}

// Available dice si se puede usar en una instancia
func Available(item Integration, instanceDir string) bool {
	if item.Jar(instanceDir) != "" {
		return true
	}
	found, ok := item.(BuiltIn)
	return ok && found.BuiltIn(instanceDir)
}

// Page lo tiene ademas la integracion que suma una pestaña a la instancia, con una
// pagina que sirve ella misma. la ve quien puede ver los jugadores, aunque no
// pueda mandar comandos
type Page interface {
	// Page dice que hay para mostrar. lo pide cualquiera que la mire, cada pocos
	// segundos: no puede cambiar nada ni llenar la consola
	Page(target Target) (any, error)
	// Address es donde atiende en esta maquina, como "127.0.0.1:8100". vacia si
	// ahora no hay nada
	Address(target Target) string
}

type Integration interface {
	// ID es tambien el nombre de su carpeta y como empiezan sus textos y codigos
	ID() string
	// Errors son sus codigos de error, con el estado HTTP que le toca a cada uno
	Errors() map[string]int
	// Jar es el archivo del plugin o mod que necesita, vacio si no esta
	// instalado y activo
	Jar(instanceDir string) string
	// State es lo que muestra su ventana
	State(target Target) (any, error)
	// Watch lee cada linea de la consola, por si hay algo que avisar. es nil
	// casi siempre
	Watch(instanceDir, line string) *Alert
	// Run hace una de sus acciones. input es el cuerpo de la request, o nil
	Run(target Target, action string, input json.RawMessage) (any, error)
}
