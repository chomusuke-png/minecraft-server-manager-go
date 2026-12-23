package mods

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Culprit es un mod que hizo caer el servidor por usar clases que solo existen
// en el cliente
type Culprit struct {
	Jar string
	// falso si el registro apunta a mas de un mod y no se sabe cual fue
	Sure bool
}

// lo que dice cada loader cuando un mod pide una clase del cliente: Forge,
// NeoForge nuevo y Fabric. sin loader que lo filtre, Java no la encuentra
var clientClassError = regexp.MustCompile(
	`Attempted to load class \S+ for invalid dist DEDICATED_SERVER` +
		`|Attempted to load class \S+ which is not present on the dedicated server` +
		`|Cannot load class \S+ in environment type SERVER` +
		`|(?:NoClassDefFoundError|ClassNotFoundException): (?:net[/.]minecraft[/.]client|com[/.]mojang[/.]blaze3d|org[/.]lwjgl)[/.]`)

var (
	// los titulos de cada mod en los informes de Forge y NeoForge
	sectionTitle = regexp.MustCompile(`^-- (?:MOD|Mod loading issue for:) (\S+) --$`)
	sectionFile  = regexp.MustCompile(`(?i)^\s*Mod file: .*?([^/\\]+\.jar)`)
	// "Oculus (oculus) has failed to load correctly" y "provided by 'sodium'"
	failedMod = regexp.MustCompile(`\(([a-z0-9_.-]+)\) has failed to load|provided by '([a-z0-9_.-]+)'`)

	stackFrame = regexp.MustCompile(`^\s*(?:at |\.\.\. \d+ (?:more|common))`)
	frameJar   = regexp.MustCompile(`~?\[([^\[\]]+?\.jar)`)
	frameModID = regexp.MustCompile(`TRANSFORMER/([a-z0-9_.-]+)@`)
	frameClass = regexp.MustCompile(`^\s*at (?:[^\s(]*/)?([\w$.]+)\.[\w$<>]+\(`)

	quietLog = regexp.MustCompile(`^\[.*[/ ](?:INFO|WARN|DEBUG|TRACE)\]`)
	errorLog = regexp.MustCompile(`^\[.*[/ ](?:ERROR|FATAL)\]`)
)

type jarInfo struct {
	name string
	ids  []string
	// los que necesita si o si para cargar en un servidor
	requires []string
}

func enabledJars(serverDir string) []jarInfo {
	addons, err := List(serverDir, KindMods)
	if err != nil {
		return nil
	}
	var jars []jarInfo
	for _, addon := range addons {
		if addon.Enabled {
			jars = append(jars, readJarInfo(filepath.Join(serverDir, string(KindMods), addon.Name)))
		}
	}
	return jars
}

func readJarInfo(path string) jarInfo {
	jar := jarInfo{name: filepath.Base(path)}
	if meta, err := readForgeModsToml(path); err == nil {
		if meta.ModLoader != "" {
			jar.requires = append(jar.requires, meta.ModLoader)
		}
		for _, mod := range meta.Mods {
			jar.ids = append(jar.ids, mod.ModID)
			for _, dep := range meta.Dependencies[mod.ModID] {
				required := dep.Type == "" || strings.EqualFold(dep.Type, "required")
				if dep.Mandatory != nil {
					required = *dep.Mandatory
				}
				if required && !strings.EqualFold(dep.Side, "CLIENT") {
					jar.requires = append(jar.requires, dep.ModID)
				}
			}
		}
	}
	if content, err := readJarEntry(path, "fabric.mod.json"); err == nil {
		var meta struct {
			ID      string                     `json:"id"`
			Depends map[string]json.RawMessage `json:"depends"`
		}
		if json.Unmarshal(content, &meta) == nil && meta.ID != "" {
			jar.ids = append(jar.ids, meta.ID)
			for id := range meta.Depends {
				jar.requires = append(jar.requires, id)
			}
		}
	}
	return jar
}

// NeededBy devuelve los mods activos que no cargan sin este
func NeededBy(serverDir, jarName string) []string {
	jars := enabledJars(serverDir)
	at := slices.IndexFunc(jars, func(jar jarInfo) bool { return jar.name == jarName })
	if at < 0 {
		return nil
	}
	var needed []string
	for i, jar := range jars {
		if i != at && slices.ContainsFunc(jar.requires, func(id string) bool { return slices.Contains(jars[at].ids, id) }) {
			needed = append(needed, jar.name)
		}
	}
	return needed
}

// Protected dice si esta en mods_whitelist.txt
func Protected(serverDir, jarName string) bool {
	return loadWhitelist(serverDir)[normalizeModName(jarName)]
}

// ClientCulprits busca los mods que hicieron caer el servidor por ser solo de
// cliente. report es el informe de la caida, si hubo, y console lo que mostro
// la consola en ese intento
func ClientCulprits(serverDir, report string, console []string) []Culprit {
	reportLines := strings.Split(strings.ReplaceAll(report, "\r\n", "\n"), "\n")
	hasError := func(lines []string) bool { return slices.ContainsFunc(lines, clientClassError.MatchString) }

	lines := reportLines
	if !hasError(lines) {
		if lines = lastError(console); !hasError(lines) {
			return nil
		}
	}
	return findCulprits(lines, &jarIndex{dir: filepath.Join(serverDir, string(KindMods)), jars: enabledJars(serverDir)})
}

// lastError devuelve el ultimo error de la consola. los anteriores no cuentan:
// un mod puede registrar un error, o Mixin avisar que falta una clase del
// cliente, y seguir cargando sin problema
func lastError(console []string) []string {
	var last, block []string
	quiet := false
	keep := func() {
		if !quiet && slices.ContainsFunc(block, func(line string) bool {
			return stackFrame.MatchString(line) || clientClassError.MatchString(line)
		}) {
			last = block
		}
		block = nil
	}
	for _, line := range console {
		isQuiet, isError := quietLog.MatchString(line), errorLog.MatchString(line)
		if isQuiet || isError {
			keep()
			quiet = isQuiet
		} else if quiet && strings.HasPrefix(line, "Exception in thread") {
			// lo que escribe Java al morir no lleva el encabezado del registro
			keep()
			quiet = false
		}
		block = append(block, line)
	}
	keep()
	return last
}

func findCulprits(lines []string, index *jarIndex) []Culprit {
	var culprits []Culprit
	add := func(jar string, sure bool) {
		for i := range culprits {
			if culprits[i].Jar == jar {
				culprits[i].Sure = culprits[i].Sure && sure
				return
			}
		}
		culprits = append(culprits, Culprit{Jar: jar, Sure: sure})
	}

	// de quien esta hablando el registro
	owner := ""
	for i, line := range lines {
		if strings.HasPrefix(line, "-- ") {
			owner = ""
			if title := sectionTitle.FindStringSubmatch(line); title != nil {
				owner = index.section(title[1], lines[i+1:])
			}
		} else if failed := failedMod.FindStringSubmatch(line); failed != nil {
			if jar := index.byID(failed[1] + failed[2]); jar != "" {
				owner = jar
			}
		}
		if !clientClassError.MatchString(line) {
			continue
		}

		// el primer mod de la traza es el que nombro la clase
		direct := ""
		for _, frame := range lines[i+1:] {
			if !stackFrame.MatchString(frame) {
				break
			}
			if direct = index.byFrame(frame); direct != "" {
				break
			}
		}
		sure := direct == "" || owner == "" || direct == owner
		if direct != "" {
			add(direct, sure)
		}
		if owner != "" && owner != direct {
			add(owner, sure)
		}
	}
	return culprits
}

type jarIndex struct {
	dir     string
	jars    []jarInfo
	classes map[string]string
}

func (index *jarIndex) byName(name string) string {
	for _, jar := range index.jars {
		if strings.EqualFold(jar.name, name) {
			return jar.name
		}
	}
	return ""
}

func (index *jarIndex) byID(id string) string {
	for _, jar := range index.jars {
		if slices.Contains(jar.ids, id) {
			return jar.name
		}
	}
	return ""
}

func (index *jarIndex) section(id string, rest []string) string {
	for _, line := range rest {
		if strings.HasPrefix(line, "-- ") {
			break
		}
		if file := sectionFile.FindStringSubmatch(line); file != nil {
			if jar := index.byName(file[1]); jar != "" {
				return jar
			}
		}
	}
	return index.byID(id)
}

func (index *jarIndex) byFrame(frame string) string {
	if match := frameJar.FindStringSubmatch(frame); match != nil {
		if jar := index.byName(match[1]); jar != "" {
			return jar
		}
	}
	if match := frameModID.FindStringSubmatch(frame); match != nil {
		if jar := index.byID(match[1]); jar != "" {
			return jar
		}
	}
	if match := frameClass.FindStringSubmatch(frame); match != nil {
		return index.byClass(match[1])
	}
	return ""
}

func (index *jarIndex) byClass(class string) string {
	if index.classes == nil {
		index.classes = map[string]string{}
		for _, jar := range index.jars {
			reader, err := zip.OpenReader(filepath.Join(index.dir, jar.name))
			if err != nil {
				continue
			}
			for _, entry := range reader.File {
				if name, ok := strings.CutSuffix(entry.Name, ".class"); ok {
					if _, taken := index.classes[name]; !taken {
						index.classes[name] = jar.name
					}
				}
			}
			reader.Close()
		}
	}
	return index.classes[strings.ReplaceAll(class, ".", "/")]
}

// workingFile guarda los mods con los que el servidor llego a encender. si uno
// de esos agrega bloques, sacarlo los borraria del mundo
const workingFile = "msm_mods.json"

func jarKeys(jar jarInfo) []string {
	if len(jar.ids) == 0 {
		return []string{"file:" + normalizeModName(jar.name)}
	}
	return jar.ids
}

// EnabledKeys identifica los mods activos por su ID, para reconocerlos aunque
// se actualicen y cambie el nombre del archivo
func EnabledKeys(serverDir string) []string {
	var keys []string
	for _, jar := range enabledJars(serverDir) {
		keys = append(keys, jarKeys(jar)...)
	}
	return keys
}

func loadWorking(serverDir string) (keys []string, known bool) {
	data, err := os.ReadFile(filepath.Join(serverDir, workingFile))
	if err != nil || json.Unmarshal(data, &keys) != nil {
		return nil, false
	}
	return keys, true
}

// RememberWorking anota que el servidor encendio con estos mods
func RememberWorking(serverDir string, keys []string) {
	before, known := loadWorking(serverDir)
	if !known && len(keys) == 0 {
		return
	}
	all := slices.Concat(before, keys)
	slices.Sort(all)
	all = slices.Compact(all)
	if known && len(all) == len(before) {
		return
	}
	if data, err := json.Marshal(all); err == nil {
		_ = os.WriteFile(filepath.Join(serverDir, workingFile), data, 0644)
	}
}

// ForgetWorking borra lo anotado, para cuando el servidor corre sin que nadie
// lleve la cuenta
func ForgetWorking(serverDir string) {
	_ = os.Remove(filepath.Join(serverDir, workingFile))
}

// MayHaveWorked dice si el servidor pudo haber encendido con este mod. sin
// nada anotado no se sabe, asi que es que si
func MayHaveWorked(serverDir, jarName string) bool {
	keys, known := loadWorking(serverDir)
	if !known {
		return true
	}
	jar := readJarInfo(filepath.Join(serverDir, string(KindMods), jarName))
	return slices.ContainsFunc(jarKeys(jar), func(key string) bool { return slices.Contains(keys, key) })
}

// EnabledMod es el .jar activo del mod con ese ID, vacio si no esta
func EnabledMod(serverDir, id string) string {
	for _, jar := range enabledJars(serverDir) {
		if slices.Contains(jar.ids, id) {
			return jar.name
		}
	}
	return ""
}
