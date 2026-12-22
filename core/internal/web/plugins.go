package web

import (
	"cmp"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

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
	codePluginNeeds         = "plugin.needs_first"
	codePluginNotAPlugin    = "plugin.not_a_plugin"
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

const (
	sourceHangar = "hangar"
	sourceSpigot = "spigot"
)

type pluginHit struct {
	Source      string `json:"source"`
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author,omitempty"`
	Icon        string `json:"icon,omitempty"`
	URL         string `json:"url"`
	Downloads   int64  `json:"downloads"`
	Installed   bool   `json:"installed"`
	// si declara funcionar en la version de Minecraft del servidor
	Compatible bool `json:"compatible"`
	// solo se baja del sitio de su autor
	External bool `json:"external"`
}

type pluginResults struct {
	Hits []pluginHit `json:"hits"`
	More bool        `json:"more"`
	// los sitios que no respondieron
	Failed []string `json:"failed"`
}

// handleSearchPlugins busca en Hangar y SpigotMC a la vez y junta los
// resultados, del mas descargado al menos
func (s *Server) handleSearchPlugins(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(0, page)

	var fromHangar, fromSpigot []pluginHit
	var moreHangar, moreSpigot bool
	var hangarErr, spigotErr error
	var searches sync.WaitGroup
	searches.Go(func() { fromHangar, moreHangar, hangarErr = s.searchHangar(text, summary.Meta.MCVersion, page) })
	searches.Go(func() { fromSpigot, moreSpigot, spigotErr = s.searchSpigot(text, summary.Meta.MCVersion, page) })
	searches.Wait()

	results := pluginResults{Hits: []pluginHit{}, More: moreHangar || moreSpigot, Failed: []string{}}
	if hangarErr != nil && spigotErr != nil {
		writeError(w, r, i18n.Wrap(hangarErr, codePluginSearchFailed, i18n.Params{"error": hangarErr}))
		return
	}
	if hangarErr != nil {
		results.Failed = append(results.Failed, sourceHangar)
	}
	if spigotErr != nil {
		results.Failed = append(results.Failed, sourceSpigot)
	}

	inHangar := map[string]bool{}
	for _, hit := range fromHangar {
		inHangar[strings.ToLower(hit.Title)] = true
	}
	// uno que en SpigotMC es solo un enlace sobra si esta en Hangar
	fromSpigot = slices.DeleteFunc(fromSpigot, func(hit pluginHit) bool { return hit.External && inHangar[strings.ToLower(hit.Title)] })

	installed := mods.InstalledPlugins(summary.Dir)
	results.Hits = append(append(results.Hits, fromHangar...), fromSpigot...)
	for i := range results.Hits {
		_, results.Hits[i].Installed = installed[strings.ToLower(results.Hits[i].Title)]
	}
	slices.SortStableFunc(results.Hits, func(a, b pluginHit) int { return cmp.Compare(b.Downloads, a.Downloads) })
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) searchHangar(text, mcVersion string, page int) ([]pluginHit, bool, error) {
	results, err := s.hangar.Search(text, mcVersion, page*hangar.PageSize)
	if err != nil {
		return nil, false, err
	}
	var hits []pluginHit
	for _, project := range results.Projects {
		icon := project.Avatar
		if !strings.HasPrefix(icon, s.hangar.CDN) {
			icon = ""
		}
		hits = append(hits, pluginHit{
			Source: sourceHangar, ID: project.ID, Title: project.Name, Description: project.Description, Author: project.Namespace.Owner,
			Icon: icon, URL: project.Page(), Downloads: project.Stats.Downloads, Compatible: true,
		})
	}
	return hits, (page+1)*hangar.PageSize < results.Pagination.Count, nil
}

func (s *Server) searchSpigot(text, mcVersion string, page int) ([]pluginHit, bool, error) {
	resources, more, err := s.spiget.Search(text, page)
	if err != nil {
		return nil, false, err
	}
	var hits []pluginHit
	for _, resource := range resources {
		hits = append(hits, pluginHit{
			Source: sourceSpigot, ID: resource.ID, Title: resource.Name, Description: resource.Tag, Icon: resource.IconURL(),
			URL: resource.Page(), Downloads: resource.Downloads, Compatible: resource.Supports(mcVersion), External: resource.External,
		})
	}
	return hits, more, nil
}

// handleInstallPlugin baja un plugin y lo que necesita. como al subir uno, se
// puede con el servidor andando: se carga en el proximo reinicio
func (s *Server) handleInstallPlugin(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	install := s.installPlugin
	switch r.PathValue("source") {
	case sourceHangar:
	case sourceSpigot:
		install = s.installSpigotPlugin
	default:
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "source"}))
		return
	}
	project, err := strconv.Atoi(r.PathValue("project"))
	if err != nil || project <= 0 {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "project"}))
		return
	}
	job, err := s.jobs.start(summary.Name, "plugin", languageOf(r), func(report func(JobProgress)) error {
		defer s.sizes.forget(summary.Name)
		err := install(summary.Dir, project, summary.Meta.MCVersion, report)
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

// installPlugin baja un plugin de Hangar con lo que necesite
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
		if err := savePlugin(dir, paths[i], filepath.Base(paths[i])); err != nil {
			return err
		}
	}
	return nil
}

func savePlugin(dir, path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return mods.Save(dir, mods.KindPlugins, name, file)
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// installSpigotPlugin baja un plugin de SpigotMC. ahi no figura que otros
// necesita ni un checksum: se mira el archivo antes de guardarlo
func (s *Server) installSpigotPlugin(dir string, id int, _ string, report func(JobProgress)) error {
	resource, err := s.spiget.Resource(id)
	if err != nil {
		return err
	}
	if resource.External {
		return i18n.NewError(codePluginExternal, i18n.Params{"name": resource.Name})
	}

	temp, err := os.MkdirTemp("", "msm-plugins-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	defer watchDownloads(report, temp)()
	path := filepath.Join(temp, strconv.Itoa(id)+".jar")
	if err := s.spiget.Fetch(id, path); err != nil {
		return err
	}

	name := mods.PluginName(path)
	file := strings.TrimLeft(unsafeFileChars.ReplaceAllString(name, "-"), ".-")
	if file == "" {
		return i18n.NewError(codePluginNotAPlugin, i18n.Params{"name": resource.Name})
	}
	file += ".jar"

	installed := mods.InstalledPlugins(dir)
	jar, found := installed[strings.ToLower(name)]
	if !found && mods.Exists(dir, mods.KindPlugins, file) {
		jar, found = file, true
	}
	if found {
		return i18n.NewError(codePluginInstalled, i18n.Params{"file": jar})
	}
	// no se buscan solas: con solo el nombre se podria bajar otro que se llame
	// igual
	missing := slices.DeleteFunc(mods.PluginDepends(path), func(needed string) bool {
		_, already := installed[strings.ToLower(needed)]
		return already
	})
	if len(missing) > 0 {
		return i18n.NewError(codePluginNeeds, i18n.Params{"name": name, "needed": strings.Join(missing, ", ")})
	}
	return savePlugin(dir, path, file)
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
