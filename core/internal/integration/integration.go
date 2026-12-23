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

type Integration interface {
	ID() string
	// Jar es el archivo del plugin o mod que necesita, vacio si no esta
	// instalado y activo
	Jar(instanceDir string) string
	// State es lo que muestra su ventana
	State(target Target) (any, error)
	// Run hace una de sus acciones. input es el cuerpo de la request, o nil
	Run(target Target, action string, input json.RawMessage) (any, error)
}
