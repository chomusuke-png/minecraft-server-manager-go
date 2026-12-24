package downloader

import (
	"minecraft-manager/internal/i18n"
	"slices"
)

type MCVersionList struct {
	Stable []string
	Known  []string
}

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

func (l MCVersionList) Supports(version string) bool {
	return slices.Contains(l.Known, version)
}

func (l MCVersionList) Closest(version string, limit int) []string {
	return closestMCVersions(version, l.Stable, limit)
}

func (l MCVersionList) Newest() string {
	if len(l.Stable) == 0 {
		return ""
	}
	return l.Stable[0]
}

type LoaderVersionList struct {
	Latest string
	Stable string
	Known  []string
}

var ErrNeedsArclightBase = i18n.Static("Arclight necesita la base: usa ArclightVersionsFor")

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

func ArclightBasesFor(mcVersion string) ([]string, error) {
	return arclightBases(mcVersion)
}

func ArclightVersionsFor(mcVersion, base string) (LoaderVersionList, error) {
	available, err := arclightVersions(mcVersion, base)
	if err != nil {
		return LoaderVersionList{}, err
	}
	return fromLoaderVersions(available), nil
}

func ArclightBaseLabel(base string) (string, bool) {
	label, ok := arclightBaseLabels[base]
	return label, ok
}

func (l LoaderVersionList) Default() string {
	if l.Stable != "" {
		return l.Stable
	}
	return l.Latest
}

// sin listado completo (Forge) se acepta cualquiera, igual que cuando se escribe
// a mano en el CLI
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
