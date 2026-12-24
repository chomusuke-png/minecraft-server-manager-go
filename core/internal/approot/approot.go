package approot

import (
	"os"
	"path/filepath"
	"strings"
)

var root = resolve()

func Dir() string {
	return root
}

func Path(elements ...string) string {
	return filepath.Join(append([]string{root}, elements...)...)
}

func Resolve(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return Path(path)
}

func resolve() string {
	executable, err := os.Executable()
	if err != nil {
		return "."
	}
	if evaluated, err := filepath.EvalSymlinks(executable); err == nil {
		executable = evaluated
	}
	return rootFor(filepath.Dir(executable))
}

// con `go run` y `go test` el binario vive en el build cache (un go-build*
// temporal): ahi se usa el directorio actual, que es donde esta el codigo
func rootFor(executableDir string) string {
	if executableDir == "" || executableDir == "." {
		return "."
	}
	if strings.Contains(filepath.ToSlash(executableDir), "/go-build") {
		return "."
	}
	return executableDir
}
