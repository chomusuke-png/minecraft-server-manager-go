package backup

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"minecraft-manager/internal/schedule"
)

// las carpetas y archivos propios que se usan mientras se restaura
const workPrefix = ".msm-"

// lo que no hace falta guardar: registros, lo que esta atado a este arranque, y
// el mapa de BlueMap, que pesa mucho y se vuelve a dibujar solo
var neverCopied = []string{"bluemap", "logs", "crash-reports", "debug", "instance.lock", "msm_crash.json", "ngrok.yml", "ngrok.log", schedule.FileName, schedule.FileName + ".tmp"}

// lo que vuelve a dejar el instalador del servidor
var reinstalled = []string{"libraries", "versions", "cache", "bundler", ".fabric", ".quilt", ".mixin.out"}

// copied dice si una entrada de la carpeta de la instancia va en las copias.
// known es si se sabe que servidor es: si no, no se podria volver a instalar y
// se guarda tambien
func copied(name, jarName string, known bool) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, workPrefix) || slices.Contains(neverCopied, lower) || strings.HasPrefix(lower, "hs_err_pid") {
		return false
	}
	if !known {
		return true
	}
	return !slices.Contains(reinstalled, lower) && lower != strings.ToLower(jarName) && !strings.HasSuffix(lower, ".jar")
}

// topLevel son las entradas de la instancia que van en las copias
func topLevel(dir, jarName string, known bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if copied(entry.Name(), jarName, known) {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// sources es la lista que se le pasa a restic. omitted son las rutas que no se
// guardan porque se pueden volver a bajar: de esas carpetas se listan los hijos
func sources(dir, jarName string, known bool, omitted []string) ([]string, error) {
	names, err := topLevel(dir, jarName, known)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, name := range names {
		if !slices.ContainsFunc(omitted, func(each string) bool { return path.Dir(each) == name }) {
			result = append(result, name)
			continue
		}
		children, err := os.ReadDir(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if full := path.Join(name, child.Name()); !slices.Contains(omitted, full) {
				result = append(result, full)
			}
		}
	}
	return result, nil
}

// los datos de una copia van en sus etiquetas, escapados porque restic las
// separa con comas
func (c Copy) tags() []string {
	var tags []string
	add := func(key, value string) {
		if value != "" {
			tags = append(tags, "--tag", key+"="+url.QueryEscape(value))
		}
	}
	add("kind", string(c.Kind))
	add("note", c.Note)
	add("loader", c.LoaderType)
	add("mc", c.MCVersion)
	add("version", c.LoaderVersion)
	if c.Pinned {
		tags = append(tags, "--tag", pinnedTag)
	}
	return tags
}

const pinnedTag = "pinned=1"

func skippedTags(skipped []string) []string {
	var tags []string
	for _, name := range skipped {
		tags = append(tags, "skipped="+url.QueryEscape(name))
	}
	return tags
}

func (c *Copy) applyTags(tags []string) {
	for _, tag := range tags {
		key, escaped, _ := strings.Cut(tag, "=")
		value, err := url.QueryUnescape(escaped)
		if err != nil {
			continue
		}
		switch key {
		case "kind":
			c.Kind = Kind(value)
		case "note":
			c.Note = value
		case "loader":
			c.LoaderType = value
		case "mc":
			c.MCVersion = value
		case "version":
			c.LoaderVersion = value
		case "pinned":
			c.Pinned = true
		case "skipped":
			c.Skipped = append(c.Skipped, value)
		}
	}
	slices.Sort(c.Skipped)
}
