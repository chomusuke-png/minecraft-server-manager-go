// Package java resuelve qué runtime de Java usar para una instancia.
//
// Un único java_path global no alcanza en cuanto hay instancias de distintas
// eras: lo anterior a 1.17 necesita Java 8 y no corre en 17+, mientras que 1.20.5+
// pide 21. Los rangos son mutuamente excluyentes, así que cada instancia tiene que
// poder apuntar a su propio runtime.
package java

import (
	"bufio"
	"fmt"
	"minecraft-manager/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/logx"
)

// RuntimesRootDir guarda los JDK descargados, al lado de instances/
var RuntimesRootDir = approot.Path("runtimes")

// Requirement es el rango de majors de Java que sirven para una instancia.
// Min 0 significa que no se pudo determinar y no se valida nada; Max 0 significa
// que no hay tope superior.
type Requirement struct {
	Min int
	Max int
}

// Require deduce el Java necesario a partir de la versión de Minecraft.
//
// El tope superior sólo existe para la era pre-1.17, que es anterior al sistema
// de módulos de Java y no corre en 17+. De 1.17 en adelante no se pone tope: está
// verificado que Forge 1.19.1 (que pide 17) arranca sin problemas en Java 21, así
// que tratar el requisito como exacto haría descargar un runtime al vacío.
func Require(mcVersion string) Requirement {
	// desde la 26.1 minecraft numera por año, y Mojang pide Java 25 para todas.
	// Es el respaldo sin conexion: al instalar manda el Java que declara Mojang,
	// que no se desactualiza cuando suba de version
	if isYearVersion(mcVersion) {
		return Requirement{Min: 25}
	}

	minor, patch, ok := parseMCVersion(mcVersion)
	if !ok {
		return Requirement{}
	}

	switch {
	case minor < 17:
		return Requirement{Min: 8, Max: 11}
	case minor < 20, minor == 20 && patch < 5:
		return Requirement{Min: 17}
	default:
		return Requirement{Min: 21}
	}
}

// loaderMaxJava pone tope a los loaders que no corren en Java nuevos aunque la
// version de Minecraft si lo permita. Arclight avisa al arrancar que llega hasta
// Java 22, y en Java 25 se cae apenas inicia
var loaderMaxJava = map[string]int{
	"arclight": 22,
}

// RequireFor es Require con el tope propio del loader, si tiene
func RequireFor(loaderType, mcVersion string) Requirement {
	req := Require(mcVersion)

	maxMajor, capped := loaderMaxJava[loaderType]
	if !capped || req.Min == 0 || req.Min > maxMajor {
		return req
	}
	if req.Max == 0 || req.Max > maxMajor {
		req.Max = maxMajor
	}
	return req
}

// WithMojangMinimum sube el minimo al Java que declara Mojang para la version,
// solo si es mas alto que el de la tabla. Mojang a veces declara uno que ya no
// tiene soporte, como el 16 de la 1.17, y el tope de la era pre-1.17 o el de
// un loader siguen saliendo de la tabla. 0 = Mojang no se pudo consultar
func (r Requirement) WithMojangMinimum(major int) Requirement {
	if major > r.Min {
		r.Min = major
	}
	return r
}

// isYearVersion reconoce la numeracion por año (26.1, 26.1.2, 26.4-snapshot-1)
// que reemplazo a la 1.X despues de la 1.21.11
func isYearVersion(mcVersion string) bool {
	first, _, found := strings.Cut(strings.TrimSpace(mcVersion), ".")
	if !found {
		return false
	}
	year, err := strconv.Atoi(first)
	return err == nil && year >= 26
}

func (r Requirement) Satisfies(major int) bool {
	if r.Min == 0 {
		return true
	}
	if major < r.Min {
		return false
	}
	return r.Max == 0 || major <= r.Max
}

func (r Requirement) String() string {
	switch {
	case r.Min == 0:
		return i18n.Translate("cualquier Java")
	case r.Max == 0:
		return i18n.S("Java %d o superior", r.Min)
	case r.Max == r.Min:
		return fmt.Sprintf("Java %d", r.Min)
	default:
		return i18n.S("Java %d a %d", r.Min, r.Max)
	}
}

// parseMCVersion saca el minor y el patch de un "1.<minor>.<patch>".
func parseMCVersion(mcVersion string) (minor int, patch int, ok bool) {
	parts := strings.Split(strings.TrimSpace(mcVersion), ".")
	if len(parts) < 2 || parts[0] != "1" {
		return 0, 0, false
	}

	minor, ok = leadingInt(parts[1])
	if !ok {
		return 0, 0, false
	}

	if len(parts) > 2 {
		// Ignora sufijos tipo "5-pre1": alcanza el número de adelante.
		patch, _ = leadingInt(parts[2])
	}
	return minor, patch, true
}

func leadingInt(value string) (int, bool) {
	end := 0
	for end < len(value) && value[end] >= '0' && value[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	parsed, err := strconv.Atoi(value[:end])
	return parsed, err == nil
}

// java -version reporta 1.8.0_502 en Java 8 y 17.0.20 de Java 9 en adelante.
var reportedVersionPattern = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

// DetectMajor ejecuta el binario y devuelve su major de Java.
func DetectMajor(javaPath string) (int, error) {
	// java -version escribe en stderr, no en stdout.
	output, err := exec.Command(Absolute(javaPath), "-version").CombinedOutput()
	if err != nil {
		return 0, i18n.Errorf("no se pudo ejecutar '%s': %w", javaPath, err)
	}

	major, err := parseMajor(output)
	if err != nil {
		return 0, i18n.Errorf("no se pudo interpretar la versión de '%s': %w", javaPath, err)
	}
	return major, nil
}

// parseMajor saca el major de la salida de java -version, separado de
// DetectMajor para poder probarlo sin ejecutar un java real
func parseMajor(output []byte) (int, error) {
	match := reportedVersionPattern.FindSubmatch(output)
	if match == nil {
		return 0, i18n.Errorf("formato desconocido: %s", output)
	}

	first, err := strconv.Atoi(string(match[1]))
	if err != nil {
		return 0, err
	}
	if first != 1 {
		return first, nil
	}

	second, err := strconv.Atoi(string(match[2]))
	if err != nil {
		return 0, i18n.Errorf("versión legacy ilegible: %s", output)
	}
	return second, nil
}

// AskLine lee una línea de respuesta del usuario. Se inyecta en vez de recibir un
// *bufio.Reader porque el runner ya le cedió os.Stdin a su forwarder y tiene que
// leer del canal compartido: un reader nuevo competiría por la misma entrada.
// El segundo valor es false cuando ya no se puede leer más (EOF).
type AskLine func(promptText string) (string, bool)

// FromReader adapta el bufio.Reader compartido a AskLine.
func FromReader(reader *bufio.Reader) AskLine {
	return func(promptText string) (string, bool) {
		fmt.Print(i18n.Translate(promptText))
		raw, err := reader.ReadString('\n')
		line := strings.TrimSpace(raw)
		if err != nil && line == "" {
			return "", false
		}
		return line, true
	}
}

// Resolve elige el runtime de una instancia que se está creando o actualizando.
// Si el Java del sistema ya cumple, ofrece igual la opción de atar la instancia a
// un runtime propio; si no cumple, va directo a conseguir uno.
//
// la ruta que devuelve queda como Portable, porque es la que se guarda en
// instance.json
func Resolve(reader *bufio.Reader, req Requirement, candidate string) (string, error) {
	resolved, err := resolve(FromReader(reader), req, candidate)
	if err != nil {
		return "", err
	}
	return Portable(resolved), nil
}

func resolve(ask AskLine, req Requirement, candidate string) (string, error) {

	if req.Min == 0 {
		// Versión no reconocida: no hay nada que validar.
		return candidate, nil
	}

	logx.Info("Esta instancia requiere %s.", req)

	if candidate != "" {
		major, err := DetectMajor(candidate)
		switch {
		case err != nil:
			logx.Detail("'%s' no está disponible.", candidate)
		case req.Satisfies(major):
			if !wantsDedicated(ask, candidate, major) {
				return candidate, nil
			}
		default:
			logx.Warn("'%s' es Java %d y no cumple el requisito.", candidate, major)
		}
	}

	if found := findInRuntimes(req); found != "" {
		logx.Detail("Usando runtime ya descargado: %s", found)
		return found, nil
	}

	return obtain(ask, req)
}

// ResolveAuto es Resolve sin preguntar nada, para el panel web: se queda con el
// candidato si cumple, si no con un runtime ya descargado, y si tampoco hay
// descarga el que corresponde de Adoptium. la ruta que devuelve queda como
// Portable, igual que la de Resolve
func ResolveAuto(req Requirement, candidate string) (string, error) {
	if req.Min == 0 {
		return candidate, nil
	}

	if candidate != "" {
		if major, err := DetectMajor(candidate); err == nil && req.Satisfies(major) {
			return Portable(candidate), nil
		}
	}

	if found := findInRuntimes(req); found != "" {
		return Portable(found), nil
	}

	if !AutoDownloadSupported() {
		return "", i18n.Errorf("hace falta %s y la descarga automática no está implementada para %s/%s", req, runtime.GOOS, runtime.GOARCH)
	}

	path, err := download(req.Min)
	if err != nil {
		return "", err
	}
	return Portable(path), nil
}

// Repair consigue un runtime después de que el arranque falló. Recibe el AskLine
// porque el runner no puede abrir un reader sobre stdin.
func Repair(ask AskLine, req Requirement) (string, error) {
	if found := findInRuntimes(req); found != "" {
		logx.Detail("Hay un runtime que sí cumple: %s", found)
		return Portable(found), nil
	}
	resolved, err := obtain(ask, req)
	if err != nil {
		return "", err
	}
	return Portable(resolved), nil
}

// wantsDedicated pregunta si atar la instancia a su propio runtime aunque el Java
// del sistema alcance. Sirve para no romper instancias viejas cuando se actualiza
// el Java global de la máquina.
func wantsDedicated(ask AskLine, candidate string, major int) bool {
	i18n.Println("\n[?] Java para esta instancia:")
	i18n.Printf("  1) Usar el del sistema ('%s', Java %d)\n", candidate, major)
	i18n.Println("  2) Instalar un Java dedicado para esta instancia")

	choice, ok := choose(ask, "\n[?] Opción [1-2]: ", "1", "2")
	return ok && choice == "2"
}

// download es Download, reemplazable en los tests para no bajar un JDK real
var download = Download

// obtain consigue un runtime que cumpla req, automáticamente o a mano. Si la
// descarga falla (sin internet, Adoptium caido) vuelve al menu en vez de
// cancelar todo, para poder reintentar o indicar una ruta
func obtain(ask AskLine, req Requirement) (string, error) {
	for {
		i18n.Printf("\n[?] ¿Cómo conseguir %s?\n", req)
		if AutoDownloadSupported() {
			i18n.Printf("  1) Descargarlo automáticamente de Adoptium (queda en runtimes/)\n")
		} else {
			i18n.Printf("  1) (no disponible: la descarga automática no está implementada para %s/%s)\n", runtime.GOOS, runtime.GOARCH)
		}
		i18n.Println("  2) Indicar la ruta a un Java que ya tengas instalado")
		i18n.Println("  3) Cancelar")

		choice, ok := choose(ask, "\n[?] Opción [1-3]: ", "1", "2", "3")
		if !ok || choice == "3" {
			return "", i18n.Errorf("hace falta %s para esta instancia", req)
		}

		if choice == "2" {
			return askManualPath(ask, req)
		}

		if !AutoDownloadSupported() {
			logx.Error("La descarga automática no está implementada para %s/%s.", runtime.GOOS, runtime.GOARCH)
			return askManualPath(ask, req)
		}

		path, err := download(req.Min)
		if err == nil {
			return path, nil
		}
		logx.Error("%v", err)
		logx.Info("Puedes reintentar la descarga o indicar la ruta a un Java que ya tengas instalado.")
	}
}

func askManualPath(ask AskLine, req Requirement) (string, error) {
	for {
		promptText := i18n.S("[?] Ruta al ejecutable de %s (vacío para cancelar): ", req)
		path, ok := ask(promptText)
		if !ok || path == "" {
			return "", i18n.Errorf("hace falta %s para esta instancia", req)
		}

		// Arrastrar desde el explorador de Windows pega la ruta entre comillas.
		path = strings.Trim(path, `"`)

		major, err := DetectMajor(path)
		if err != nil {
			logx.Error("No se pudo ejecutar '%s': %v", path, err)
			continue
		}
		if !req.Satisfies(major) {
			logx.Error("'%s' es Java %d, y hace falta %s.", path, major, req)
			continue
		}

		logx.Success("Java %d validado en '%s'.", major, path)
		return path, nil
	}
}

func choose(ask AskLine, promptText string, valid ...string) (string, bool) {
	for {
		answer, ok := ask(promptText)
		if !ok {
			logx.Error("\nNo se pudo leer la entrada.")
			return "", false
		}
		if slices.Contains(valid, answer) {
			return answer, true
		}
		logx.Error("Entrada incorrecta, reintente.")
	}
}

// findInRuntimes busca un java ya descargado que cumpla req. Los zips de Adoptium
// traen un directorio raíz con la versión adentro, así que se prueban los dos
// niveles en vez de asumir la profundidad.
func findInRuntimes(req Requirement) string {
	patterns := []string{
		filepath.Join(RuntimesRootDir, "*", "bin", binaryName()),
		filepath.Join(RuntimesRootDir, "*", "*", "bin", binaryName()),
	}

	var candidates []runtimeCandidate
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, match := range matches {
			major, err := DetectMajor(match)
			if err != nil {
				continue
			}
			candidates = append(candidates, runtimeCandidate{path: match, major: major})
		}
	}
	return pickRuntime(candidates, req)
}

type runtimeCandidate struct {
	path  string
	major int
}

// pickRuntime elige, entre los que cumplen, el de major mas bajo: es el mismo
// que bajaria Download y el mas compatible con mods viejos. el orden alfabetico
// de las carpetas no sirve porque pone jdk-21 antes que jdk-8
func pickRuntime(candidates []runtimeCandidate, req Requirement) string {
	best := -1
	for i, candidate := range candidates {
		if !req.Satisfies(candidate.major) {
			continue
		}
		if best == -1 || candidate.major < candidates[best].major {
			best = i
		}
	}
	if best == -1 {
		return ""
	}
	return candidates[best].path
}

// Absolute expande una ruta de java relativa a absoluta.
//
// Hace falta porque tanto el instalador de Forge como el servidor se lanzan con
// cmd.Dir apuntando al directorio de la instancia: una ruta como
// "runtimes/jdk-17/.../java.exe" se buscaría desde ahí y no desde la raíz del
// programa. Las relativas se anclan al directorio de datos, que es contra el que
// Portable las deja relativas.
func Absolute(javaPath string) string {
	// Un comando pelado como "java" lo resuelve el PATH, no hay que tocarlo.
	if !isPath(javaPath) {
		return javaPath
	}
	absolute, err := filepath.Abs(approot.Resolve(filepath.FromSlash(javaPath)))
	if err != nil {
		return javaPath
	}
	return absolute
}

// Portable deja relativa al directorio de datos una ruta de java que vive
// adentro de el, como los JDK de runtimes/. Asi instance.json sigue sirviendo si
// se mueve la carpeta del programa. Las rutas de afuera y los comandos pelados
// quedan igual
func Portable(javaPath string) string {
	if !isPath(javaPath) {
		return javaPath
	}

	root, err := filepath.Abs(approot.Dir())
	if err != nil {
		return javaPath
	}
	relative, err := filepath.Rel(root, Absolute(javaPath))
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return javaPath
	}
	return filepath.ToSlash(relative)
}

// Missing indica si una ruta de java apunta a un archivo que ya no esta, por
// ejemplo porque el JDK se actualizo y cambio de carpeta. Un comando pelado lo
// resuelve el PATH y no cuenta como faltante
func Missing(javaPath string) bool {
	if !isPath(javaPath) {
		return false
	}
	_, err := os.Stat(Absolute(javaPath))
	return err != nil
}

func isPath(javaPath string) bool {
	return javaPath != "" && strings.ContainsAny(javaPath, `/\`)
}

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "java.exe"
	}
	return "java"
}
