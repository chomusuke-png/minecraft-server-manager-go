package downloader

import (
	"minecraft-manager/internal/i18n"
	"slices"
)

// el catalogo responde las mismas preguntas que los menus del CLI, pero sin
// preguntar nada: que versiones de Minecraft soporta cada loader y que
// versiones de loader hay para cada una. es lo que va a consultar el panel web

// MCVersionList son las versiones de Minecraft que publica un loader, de la mas
// nueva a la mas vieja
type MCVersionList struct {
	// solo releases, sin rc, pre ni snapshots
	Stable []string
	// todas las que acepta el loader, para validar una escrita a mano
	Known []string
}

// MCVersionsFor consulta a la API del loader que versiones de Minecraft soporta
func MCVersionsFor(loaderType string) (MCVersionList, error) {
	resolver, ok := mcVersionResolvers[loaderType]
	if !ok {
		return MCVersionList{}, i18n.Errorf("tipo de loader desconocido: %s", loaderType)
	}
	available, err := resolver()
	if err != nil {
		return MCVersionList{}, err
	}
	return MCVersionList{Stable: available.stable, Known: available.known}, nil
}

// Supports dice si el loader publico esa version
func (l MCVersionList) Supports(version string) bool {
	return slices.Contains(l.Known, version)
}

// Closest sugiere las estables mas cercanas a una version que no se soporta
func (l MCVersionList) Closest(version string, limit int) []string {
	return closestMCVersions(version, l.Stable, limit)
}

// Newest es la release mas reciente, lo que toma Enter al crear una instancia
func (l MCVersionList) Newest() string {
	if len(l.Stable) == 0 {
		return ""
	}
	return l.Stable[0]
}

// LoaderVersionList son las versiones de un loader para una version de Minecraft
type LoaderVersionList struct {
	Latest string
	// vacio si el loader no publico ninguna estable para esa version
	Stable string
	// vacio en Forge, que solo publica latest y recommended
	Known []string
}

var ErrNeedsArclightBase = i18n.Static("Arclight necesita la base: usa ArclightVersionsFor")

// LoaderVersionsFor consulta las versiones del loader para esa version de
// Minecraft. vanilla no tiene version propia y devuelve la lista vacia
func LoaderVersionsFor(loaderType, mcVersion string) (LoaderVersionList, error) {
	switch loaderType {
	case "vanilla":
		return LoaderVersionList{}, nil
	case "arclight":
		return LoaderVersionList{}, ErrNeedsArclightBase
	}
	available, err := resolveLoaderVersions(loaderType, mcVersion)
	if err != nil {
		return LoaderVersionList{}, err
	}
	return fromLoaderVersions(available), nil
}

// ArclightBasesFor son los loaders sobre los que corre Arclight en esa version
// de Minecraft ("neoforge", "forge" o "fabric"), en el orden del menu
func ArclightBasesFor(mcVersion string) ([]string, error) {
	return arclightBases(mcVersion)
}

// ArclightVersionsFor son las versiones de Arclight sobre una base, ya con la
// base adelante como se guardan en instance.json
func ArclightVersionsFor(mcVersion, base string) (LoaderVersionList, error) {
	available, err := arclightVersions(mcVersion, base)
	if err != nil {
		return LoaderVersionList{}, err
	}
	return fromLoaderVersions(available), nil
}

// ArclightBaseLabel es el nombre para mostrar de una base de Arclight
func ArclightBaseLabel(base string) (string, bool) {
	label, ok := arclightBaseLabels[base]
	return label, ok
}

// Default es la que se instala si no se elige ninguna: la estable, o la mas
// reciente si el loader no publico estable para esa version
func (l LoaderVersionList) Default() string {
	if l.Stable != "" {
		return l.Stable
	}
	return l.Latest
}

// Accepts dice si se puede instalar esa version. sin listado completo (Forge)
// se acepta cualquiera, igual que cuando se escribe a mano en el CLI
func (l LoaderVersionList) Accepts(version string) bool {
	if version == "" {
		return false
	}
	if len(l.Known) == 0 {
		return true
	}
	return slices.Contains(l.Known, version)
}

func fromLoaderVersions(available loaderVersions) LoaderVersionList {
	return LoaderVersionList{Latest: available.latest, Stable: available.stable, Known: available.known}
}
