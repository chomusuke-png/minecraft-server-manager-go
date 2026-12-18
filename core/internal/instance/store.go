package instance

import (
	"errors"
	"minecraft-manager/internal/i18n"
	"os"
	"path/filepath"
	"strings"

	"minecraft-manager/internal/properties"
)

var (
	ErrExists   = errors.New("la instancia ya existe")
	ErrNotFound = errors.New("la instancia no existe")
)

// DefaultTunnel es el tunel de una instancia que no guardo ninguno, ya sea
// porque es vieja o porque no tiene instance.json
const DefaultTunnel = "playit"

// ValidateName revisa que el nombre sirva como carpeta dentro de instances/ y
// que no pueda apuntar afuera de ella, porque desde el panel web llega escrito
// por quien sea que tenga acceso
func ValidateName(name string) error {
	if name == "" {
		return i18n.NewError("instance.name_empty", nil)
	}
	if name == "." || strings.Contains(name, "..") || strings.ContainsAny(name, ` /\:`) {
		return i18n.NewError("instance.name_invalid", nil)
	}
	return nil
}

// Dir es la carpeta de una instancia, sin revisar si existe
func Dir(name string) string {
	return filepath.Join(InstancesRootDir, name)
}

// Create crea la carpeta de la instancia con su instance.json inicial
func Create(name string, meta InstanceMeta) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}

	path := Dir(name)
	if _, err := os.Stat(path); err == nil {
		return "", i18n.Wrap(ErrExists, "instance.exists", i18n.Params{"name": name})
	}
	if err := os.MkdirAll(path, 0755); err != nil {
		return "", i18n.Wrap(err, "instance.create_failed", i18n.Params{"error": err})
	}
	if err := SaveMeta(path, meta); err != nil {
		return "", i18n.Wrap(err, "instance.meta_save_failed", i18n.Params{"error": err})
	}
	return path, nil
}

// Remove borra la instancia completa: mundo, configuracion y todo lo demas
func Remove(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}

	path := Dir(name)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return i18n.Wrap(ErrNotFound, "instance.not_found", i18n.Params{"name": name})
	}
	if err := os.RemoveAll(path); err != nil {
		return i18n.Wrap(err, "instance.remove_failed", i18n.Params{"name": name, "error": err})
	}
	return nil
}

// Summary es lo que se sabe de una instancia sin arrancarla
type Summary struct {
	Name string
	Dir  string
	// nil si la instancia no tiene instance.json o no se pudo leer
	Meta *InstanceMeta
	// 0 si todavia no tiene server.properties
	Port int
}

// Tunnel es el tunel efectivo, con el default para las que no guardaron uno
func (s Summary) Tunnel() string {
	if s.Meta != nil && s.Meta.TunnelProvider != "" {
		return s.Meta.TunnelProvider
	}
	return DefaultTunnel
}

// Get lee una instancia por nombre
func Get(name string) (Summary, error) {
	if err := ValidateName(name); err != nil {
		return Summary{}, err
	}
	path := Dir(name)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return Summary{}, i18n.Wrap(ErrNotFound, "instance.not_found", i18n.Params{"name": name})
	}
	return summaryOf(name), nil
}

// List devuelve todas las instancias, en el mismo orden que el menu del CLI
func List() ([]Summary, error) {
	names, err := GetAvailableInstances()
	if err != nil {
		return nil, err
	}

	summaries := make([]Summary, 0, len(names))
	for _, name := range names {
		summaries = append(summaries, summaryOf(name))
	}
	return summaries, nil
}

func summaryOf(name string) Summary {
	summary := Summary{Name: name, Dir: Dir(name)}
	if meta, err := LoadMeta(summary.Dir); err == nil {
		summary.Meta = meta
	}
	if port, ok := properties.ReadPort(summary.Dir); ok {
		summary.Port = port
	}
	return summary
}

// ValidTunnel dice si el proveedor de tunel es uno de los que se saben lanzar
func ValidTunnel(provider string) bool {
	for _, known := range tunnelProviders {
		if known.value == provider {
			return true
		}
	}
	return false
}
