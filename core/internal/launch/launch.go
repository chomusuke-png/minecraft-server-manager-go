// el paquete launch arma lo necesario para arrancar el servidor de una
// instancia: que java usar, con cuanta RAM y con que argumentos. no arranca
// nada ni pregunta nada, eso lo hacen el runner del CLI y el supervisor
package launch

import (
	"bytes"
	"fmt"
	"io"
	"minecraft-manager/internal/i18n"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
)

// Requirement es el Java que necesita la instancia: el de la tabla, subido al
// que declaro Mojang al instalarla si ese es mas alto
func Requirement(meta *instance.InstanceMeta) java.Requirement {
	return java.RequireFor(meta.LoaderType, meta.MCVersion).WithMojangMinimum(meta.JavaMajor)
}

// JavaPath es el java de la instancia, o el global si no tiene uno propio
func JavaPath(cfg *config.Config, meta *instance.InstanceMeta) string {
	if meta.JavaPath != "" {
		return meta.JavaPath
	}
	return cfg.JavaPath
}

// RAM es la RAM de la instancia, o la global si no tiene una propia
func RAM(cfg *config.Config, meta *instance.InstanceMeta) int {
	if meta.RAMGB > 0 {
		return meta.RAMGB
	}
	return cfg.RAMGB
}

// VerifyTarget confirma que exista lo que hace falta para arrancar antes de
// invocar a Java, que para un @argfile faltante falla con un error opaco.
func VerifyTarget(instanceDir, jarName string, meta *instance.InstanceMeta) error {
	if len(meta.LaunchArgs) == 0 {
		jarPath := filepath.Join(instanceDir, jarName)
		if _, err := os.Stat(jarPath); err != nil {
			return i18n.Errorf("no se encuentra %s. Ejecuta el downloader primero", jarPath)
		}
		return nil
	}

	for i, arg := range meta.LaunchArgs {
		var required string
		switch {
		case strings.HasPrefix(arg, "@"):
			required = strings.TrimPrefix(arg, "@")
		case arg == "-jar" && i+1 < len(meta.LaunchArgs):
			// Quilt arranca con su propio lanzador en vez de un args file
			required = meta.LaunchArgs[i+1]
		default:
			continue
		}
		// Java resuelve las rutas relativas al cwd, que es el dir de la instancia.
		requiredPath := filepath.Join(instanceDir, filepath.FromSlash(required))
		if _, err := os.Stat(requiredPath); err != nil {
			return i18n.Errorf(
				"falta '%s', requerido por launch_args de instance.json.\nReinstala el loader desde el menú de actualización",
				requiredPath,
			)
		}
	}
	return nil
}

// JavaArgs arma la línea completa de argumentos de la JVM.
func JavaArgs(jarName string, meta *instance.InstanceMeta, ramGB int) []string {
	ramArgs := []string{
		fmt.Sprintf("-Xmx%dG", ramGB),
		fmt.Sprintf("-Xms%dG", ramGB),
	}

	if len(meta.LaunchArgs) == 0 {
		return append(ramArgs, "-jar", jarName, "nogui")
	}

	// La RAM va después de @user_jvm_args.txt, para que el valor del manager gane
	// si el usuario descomentó un -Xmx ahí, y antes del args file del loader,
	// porque ese declara la main class y todo lo que le sigue ya es argumento del
	// programa y no de la JVM.
	insertAt := 0
	if meta.LaunchArgs[0] == "@user_jvm_args.txt" {
		insertAt = 1
	}
	return slices.Insert(slices.Clone(meta.LaunchArgs), insertAt, ramArgs...)
}

// MismatchSniffer deja pasar la salida del servidor a Out y de paso detecta el
// error que tira la JVM cuando el major no corresponde. Es una heurística: si el
// marcador llegara partido entre dos Write no se detecta, y ahí cae el chequeo
// de DetectMajor de quien lo use.
type MismatchSniffer struct {
	Out io.Writer

	mu       sync.Mutex
	detected bool
}

var javaMismatchMarkers = [][]byte{
	// Java demasiado viejo para los .class del servidor.
	[]byte("UnsupportedClassVersionError"),
	[]byte("has been compiled by a more recent version of the Java Runtime"),
	[]byte("Unsupported class file major version"),
	// Java demasiado nuevo: correr un loader pre-1.17 en 17+ no falla por versión
	// de clase sino con un IllegalAccessError, porque el sistema de módulos ya no
	// exporta los internals de los que dependía modlauncher.
	[]byte("does not export sun.security.util"),
	[]byte("because module java.base does not export"),
}

func (s *MismatchSniffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	if !s.detected {
		for _, marker := range javaMismatchMarkers {
			if bytes.Contains(p, marker) {
				s.detected = true
				break
			}
		}
	}
	s.mu.Unlock()
	return s.Out.Write(p)
}

// Detected dice si ya paso por la salida un error de version de Java
func (s *MismatchSniffer) Detected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.detected
}
