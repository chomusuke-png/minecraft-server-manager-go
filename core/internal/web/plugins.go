package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"minecraft-manager/internal/hangar"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
)

const (
	codePluginsUnsupported  = "plugin.unsupported"
	codePluginSearchFailed  = "plugin.search_failed"
	codePluginNoVersion     = "plugin.no_version"
	codePluginInstalled     = "plugin.already_installed"
	codePluginExternal      = "plugin.external"
	codePluginDependency    = "plugin.dependency_unavailable"
	codePluginInstallFailed = "plugin.install_failed"
)

// mas dependencias que esto es un error de quien lo publico
const maxPluginDownloads = 20

// canSearchPlugins dice si se pueden buscar: hace falta saber la version de
// Minecraft para ofrecer solo lo compatible
func canSearchPlugins(meta *instance.InstanceMeta) bool {
	return meta != nil && meta.MCVersion != "" && (meta.LoaderType == "paper" || meta.LoaderType == "arclight")
}

func pluginInstance(r *http.Request) (instance.Summary, error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err == nil && !canSearchPlugins(summary.Meta) {
		err = i18n.NewError(codePluginsUnsupported, nil)
	}
	return summary, err
}

type pluginHit struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Icon        string `json:"icon,omitempty"`
	URL         string `json:"url"`
	Downloads   int64  `json:"downloads"`
	Installed   bool   `json:"installed"`
}

func (s *Server) handleSearchPlugins(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	results, err := s.hangar.Search(strings.TrimSpace(r.URL.Query().Get("q")), summary.Meta.MCVersion, max(0, offset))
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codePluginSearchFailed, i18n.Params{"error": err}))
		return
	}
	installed := mods.InstalledPlugins(summary.Dir)
	hits := make([]pluginHit, 0, len(results.Projects))
	for _, project := range results.Projects {
		icon := project.Avatar
		if !strings.HasPrefix(icon, s.hangar.CDN) {
			icon = ""
		}
		_, already := installed[strings.ToLower(project.Name)]
		hits = append(hits, pluginHit{
			ID: project.ID, Title: project.Name, Description: project.Description, Author: project.Namespace.Owner,
			Icon: icon, URL: project.Page(), Downloads: project.Stats.Downloads, Installed: already,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "total": results.Pagination.Count})
}

// handleInstallPlugin baja un plugin y lo que necesita. como al subir uno, se
// puede con el servidor andando: se carga en el proximo reinicio
func (s *Server) handleInstallPlugin(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := strconv.Atoi(r.PathValue("project"))
	if err != nil || project <= 0 {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "project"}))
		return
	}
	job, err := s.jobs.start(summary.Name, "plugin", languageOf(r), func(report func(JobProgress)) error {
		defer s.sizes.forget(summary.Name)
		err := s.installPlugin(summary.Dir, project, summary.Meta.MCVersion, report)
		var translatable *i18n.Error
		if err != nil && !errors.As(err, &translatable) {
			return i18n.Wrap(err, codePluginInstallFailed, i18n.Params{"error": err})
		}
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) installPlugin(dir string, project int, mcVersion string, report func(JobProgress)) error {
	installed := mods.InstalledPlugins(dir)
	versions, err := s.resolvePlugins(project, mcVersion, installed)
	if err != nil {
		return err
	}

	// se baja todo antes de tocar la carpeta, para no dejar un plugin sin lo
	// que necesita
	temp, err := os.MkdirTemp("", "msm-plugins-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	defer watchDownloads(report, temp)()

	var paths []string
	for i, version := range versions {
		file := version.Download().File
		if file.Size > mods.MaxUploadBytes {
			return i18n.NewError("addon.too_large", i18n.Params{"maxMB": mods.MaxUploadBytes >> 20})
		}
		folder := filepath.Join(temp, strconv.Itoa(i))
		if err := os.Mkdir(folder, 0755); err != nil {
			return err
		}
		path := filepath.Join(folder, filepath.Base(file.Name))
		if err := s.hangar.Fetch(version.Download(), path); err != nil {
			return err
		}

		// el nombre que declara puede no ser el de su pagina
		jar, found := installed[strings.ToLower(mods.PluginName(path))]
		if !found && mods.Exists(dir, mods.KindPlugins, filepath.Base(path)) {
			jar, found = filepath.Base(path), true
		}
		switch {
		case !found:
			paths = append(paths, path)
		case i == 0:
			return i18n.NewError(codePluginInstalled, i18n.Params{"file": jar})
		}
	}

	// primero las dependencias
	for i := len(paths) - 1; i >= 0; i-- {
		file, err := os.Open(paths[i])
		if err != nil {
			return err
		}
		err = mods.Save(dir, mods.KindPlugins, filepath.Base(paths[i]), file)
		file.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// resolvePlugins elige la version del plugin y las de todo lo que necesita y no
// esta instalado. el pedido va primero
func (s *Server) resolvePlugins(project int, mcVersion string, installed map[string]string) ([]hangar.Version, error) {
	root, err := s.hangar.Project(project)
	if err != nil {
		return nil, err
	}
	type wanted struct {
		id           int
		name, parent string
	}
	var versions []hangar.Version
	seen := map[int]bool{project: true}
	for pending := []wanted{{id: project, name: root.Name}}; len(pending) > 0; pending = pending[1:] {
		if len(versions) == maxPluginDownloads {
			return nil, i18n.Errorf("el plugin pide demasiadas dependencias")
		}
		current := pending[0]
		missing := i18n.NewError(codePluginDependency, i18n.Params{"name": current.parent, "dependency": current.name, "version": mcVersion})
		if current.id == 0 {
			return nil, missing
		}
		version, ok, err := s.hangar.Latest(current.id, mcVersion)
		if err != nil {
			return nil, err
		}
		file := version.Download()
		switch {
		case ok && file.URL != "" && file.File.Name != "":
			versions = append(versions, version)
		case current.parent != "":
			return nil, missing
		case ok:
			// se baja del sitio de su autor, sin nada con que comprobarlo
			return nil, i18n.NewError(codePluginExternal, i18n.Params{"name": current.name})
		default:
			return nil, i18n.NewError(codePluginNoVersion, i18n.Params{"name": current.name, "version": mcVersion})
		}

		for _, dependency := range version.Dependencies() {
			_, already := installed[strings.ToLower(dependency.Name)]
			if !dependency.Required || already || seen[dependency.ProjectID] {
				continue
			}
			if dependency.ProjectID != 0 {
				seen[dependency.ProjectID] = true
			}
			pending = append(pending, wanted{dependency.ProjectID, dependency.Name, current.name})
		}
	}
	return versions, nil
}
