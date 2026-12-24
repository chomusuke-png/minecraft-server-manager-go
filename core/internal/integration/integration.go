package integration

import (
	"encoding/json"

	"minecraft-manager/internal/supervisor"
)

type Servers interface {
	Send(name, command string) error
	Status(name string) supervisor.Status
	Logs(name string, after uint64) []supervisor.Line
}

type Target struct {
	Name    string
	Dir     string
	Servers Servers
}

type Alert struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

type BuiltIn interface {
	BuiltIn(instanceDir string) bool
}

func Available(item Integration, instanceDir string) bool {
	if item.Jar(instanceDir) != "" {
		return true
	}
	found, ok := item.(BuiltIn)
	return ok && found.BuiltIn(instanceDir)
}

// la que necesita que entren desde internet por mas puertos que el de Minecraft.
// si solo hace falta verla desde el panel, como un mapa, es mejor una Page: un
// puerto abierto lo usa cualquiera, sin cuenta
type Ports interface {
	Ports(instanceDir string) []supervisor.Port
}

// la que guarda datos de cada mundo por su nombre. se le avisa con el servidor
// detenido, cuando el cambio ya esta hecho
type Worlds interface {
	WorldUsed(instanceDir, before, now string) error
	WorldRenamed(instanceDir, before, now string) error
	WorldDeleted(instanceDir, name string, active bool) error
}

// la ve quien puede ver los jugadores, aunque no pueda mandar comandos
type Page interface {
	// lo pide cualquiera que la mire, cada pocos segundos: no puede cambiar nada
	// ni llenar la consola
	Page(target Target) (any, error)
	Address(target Target) string
}

type Integration interface {
	// ID es tambien el nombre de su carpeta y como empiezan sus textos y codigos
	ID() string
	Errors() map[string]int
	Jar(instanceDir string) string
	State(target Target) (any, error)
	Watch(instanceDir, line string) *Alert
	Run(target Target, action string, input json.RawMessage) (any, error)
}
