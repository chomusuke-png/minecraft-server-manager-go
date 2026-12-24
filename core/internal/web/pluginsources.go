package web

import (
	"slices"
	"strconv"

	"minecraft-manager/internal/hangar"
	"minecraft-manager/internal/modrinth"
)

// los ID van como texto porque los de Modrinth lo son
type pluginSource interface {
	title(project string) (string, error)
	release(project, version string) (pluginRelease, error)
	latest(project, mcVersion string) (release pluginRelease, ok bool, err error)
	fetch(release pluginRelease, destination string) error
}

type pluginRelease struct {
	id    string
	file  string
	size  int64
	needs []pluginNeed

	hangar   hangar.Download
	modrinth modrinth.File
}

type pluginNeed struct{ project, name string }

func (s *Server) pluginSource(name string) pluginSource {
	switch name {
	case sourceHangar:
		return hangarSource{s.hangar}
	case sourceModrinth:
		return modrinthSource{s.modrinth}
	}
	return nil
}

type hangarSource struct{ *hangar.Client }

// los ID ya se revisaron al leer el pedido, o salieron de Hangar
func hangarID(id string) int {
	number, _ := strconv.Atoi(id)
	return number
}

func (h hangarSource) title(project string) (string, error) {
	found, err := h.Project(hangarID(project))
	return found.Name, err
}

func hangarRelease(version hangar.Version) pluginRelease {
	download := version.Download()
	release := pluginRelease{id: strconv.Itoa(version.ID), hangar: download}
	if download.URL != "" {
		release.file, release.size = download.File.Name, download.File.Size
	}
	for _, dependency := range version.Dependencies() {
		if !dependency.Required {
			continue
		}
		need := pluginNeed{name: dependency.Name}
		if dependency.ProjectID != 0 {
			need.project = strconv.Itoa(dependency.ProjectID)
		}
		release.needs = append(release.needs, need)
	}
	return release
}

func (h hangarSource) release(project, version string) (pluginRelease, error) {
	found, err := h.Version(hangarID(project), hangarID(version))
	return hangarRelease(found), err
}

func (h hangarSource) latest(project, mcVersion string) (pluginRelease, bool, error) {
	found, ok, err := h.Latest(hangarID(project), mcVersion)
	return hangarRelease(found), ok, err
}

func (h hangarSource) fetch(release pluginRelease, destination string) error {
	return h.Fetch(release.hangar, destination)
}

type modrinthSource struct{ *modrinth.Client }

func (m modrinthSource) title(project string) (string, error) {
	found, err := m.Project(project)
	return found.Title, err
}

func (m modrinthSource) convert(version modrinth.Version) (pluginRelease, error) {
	release := pluginRelease{id: version.ID}
	if jar, ok := version.Jar(); ok {
		release.file, release.size, release.modrinth = jar.Name, jar.Size, jar
	}
	var projects []string
	for _, dependency := range version.Dependencies {
		if dependency.Type != "required" {
			continue
		}
		release.needs = append(release.needs, pluginNeed{project: dependency.Project, name: dependency.File})
		if dependency.Project != "" {
			projects = append(projects, dependency.Project)
		}
	}
	if len(projects) == 0 {
		return release, nil
	}
	// vienen sin nombre, y hace falta para saber si ya estan instalados
	found, err := m.Projects(projects)
	if err != nil {
		return release, err
	}
	for i, need := range release.needs {
		if at := slices.IndexFunc(found, func(p modrinth.Project) bool { return p.ID == need.project }); at >= 0 {
			release.needs[i].name = found[at].Title
		}
	}
	return release, nil
}

func (m modrinthSource) release(_, version string) (pluginRelease, error) {
	found, err := m.Version(version)
	if err != nil {
		return pluginRelease{}, err
	}
	return m.convert(found)
}

func (m modrinthSource) latest(project, mcVersion string) (pluginRelease, bool, error) {
	found, ok, err := m.Latest(project, mcVersion)
	if err != nil || !ok {
		return pluginRelease{}, false, err
	}
	release, err := m.convert(found)
	return release, true, err
}

func (m modrinthSource) fetch(release pluginRelease, destination string) error {
	return m.Fetch(release.modrinth, destination)
}
