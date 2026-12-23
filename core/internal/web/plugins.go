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
	"time"

	"minecraft-manager/internal/hangar"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/lock"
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
	codePluginStopFirst     = "plugin.stop_first"
	codePluginOldVersion    = "plugin.old_version"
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
	// la version instalada, si la declara
	InstalledVersion string `json:"installedVersion,omitempty"`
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
	// filtros: de que sitio, y si declara la version del servidor
	source, onlyCompatible := r.URL.Query().Get("source"), r.URL.Query().Get("compatible") == "1"
	noExternal := r.URL.Query().Get("external") == "0"

	var fromHangar, fromSpigot []pluginHit
	var moreHangar, moreSpigot bool
	var hangarErr, spigotErr error
	var searches sync.WaitGroup
	if source != sourceSpigot {
		searches.Go(func() { fromHangar, moreHangar, hangarErr = s.searchHangar(text, summary.Meta.MCVersion, page) })
	}
	if source != sourceHangar {
		searches.Go(func() { fromSpigot, moreSpigot, spigotErr = s.searchSpigot(text, summary.Meta.MCVersion, page) })
	}
	searches.Wait()

	results := pluginResults{Hits: []pluginHit{}, More: moreHangar || moreSpigot, Failed: []string{}}
	if firstErr := cmp.Or(hangarErr, spigotErr); firstErr != nil && (source != "" || hangarErr != nil && spigotErr != nil) {
		writeError(w, r, i18n.Wrap(firstErr, codePluginSearchFailed, i18n.Params{"error": firstErr}))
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
	results.Hits = slices.DeleteFunc(results.Hits, func(hit pluginHit) bool {
		return onlyCompatible && !hit.Compatible || noExternal && hit.External
	})
	for i := range results.Hits {
		plugin, already := installed[strings.ToLower(results.Hits[i].Title)]
		results.Hits[i].Installed, results.Hits[i].InstalledVersion = already, plugin.Version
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

// pluginProject lee de la ruta de que plugin se habla
func pluginProject(r *http.Request) (source string, id int, err error) {
	source = r.PathValue("source")
	if source != sourceHangar && source != sourceSpigot {
		return "", 0, i18n.NewError(codeBadRequest, i18n.Params{"error": "source"})
	}
	id, err = strconv.Atoi(r.PathValue("project"))
	if err != nil || id <= 0 {
		return "", 0, i18n.NewError(codeBadRequest, i18n.Params{"error": "project"})
	}
	return source, id, nil
}

type pluginVersion struct {
	ID   int       `json:"id"`
	Name string    `json:"name"`
	Date time.Time `json:"date"`
	// "Beta", "Snapshot". vacio en las estables
	Channel string `json:"channel,omitempty"`
	// SpigotMC no dice que declara cada version, solo el plugin entero
	Compatible bool `json:"compatible"`
	// donde bajarla con el navegador, si el panel no puede
	URL string `json:"url,omitempty"`
}

// handlePluginVersions lista las versiones de un plugin para elegir una. con
// all=1 van tambien las que no declaran la version de Minecraft del servidor
func (s *Server) handlePluginVersions(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	source, project, err := pluginProject(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	list := s.spigotVersions
	if source == sourceHangar {
		list = s.hangarVersions
	}
	versions, more, err := list(project, summary.Meta.MCVersion, r.URL.Query().Get("all") == "1", max(0, page))
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codePluginSearchFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions, "more": more})
}

func (s *Server) hangarVersions(project int, mcVersion string, all bool, page int) ([]pluginVersion, bool, error) {
	filter := mcVersion
	if all {
		filter = ""
	}
	found, more, err := s.hangar.Versions(project, filter, page)
	if err != nil {
		return nil, false, err
	}
	versions := make([]pluginVersion, 0, len(found))
	for _, version := range found {
		channel := version.Channel.Name
		if strings.EqualFold(channel, "Release") {
			channel = ""
		}
		download := version.Download()
		versions = append(versions, pluginVersion{
			ID: version.ID, Name: version.Name, Date: version.Created, Channel: channel,
			Compatible: version.Supports(mcVersion), URL: download.External,
		})
	}
	return versions, more, nil
}

func (s *Server) spigotVersions(project int, _ string, _ bool, page int) ([]pluginVersion, bool, error) {
	resource, err := s.spiget.Resource(project)
	if err != nil {
		return nil, false, err
	}
	found, more, err := s.spiget.Versions(project, page)
	if err != nil {
		return nil, false, err
	}
	versions := make([]pluginVersion, 0, len(found))
	for _, version := range found {
		item := pluginVersion{ID: version.ID, Name: version.Name, Date: time.Unix(version.Released, 0), Compatible: true}
		if resource.External || version.ID != resource.Version.ID {
			item.URL = resource.VersionURL(version.ID)
		}
		versions = append(versions, item)
	}
	return versions, more, nil
}

// pluginRequest es lo que se pidio instalar
type pluginRequest struct {
	summary instance.Summary
	project int
	// 0 es la mas nueva que sirva. si se elige una, reemplaza a la instalada
	version int
}

// handleInstallPlugin baja un plugin y lo que necesita. como al subir uno, se
// puede con el servidor andando: se carga en el proximo reinicio. cambiar la
// version de uno instalado pide detenerlo
func (s *Server) handleInstallPlugin(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	source, project, err := pluginProject(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	request := pluginRequest{summary: summary, project: project}
	if chosen := r.URL.Query().Get("version"); chosen != "" {
		if request.version, err = strconv.Atoi(chosen); err != nil || request.version <= 0 {
			writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "version"}))
			return
		}
	}
	install := s.installSpigotPlugin
	if source == sourceHangar {
		install = s.installPlugin
	}
	job, err := s.jobs.start(summary.Name, "plugin", languageOf(r), func(report func(JobProgress)) error {
		defer s.sizes.forget(summary.Name)
		err := install(request, report)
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

// placePlugin guarda el plugin pedido. si ya estaba, solo lo cambia cuando se
// eligio una version
func (s *Server) placePlugin(request pluginRequest, installed map[string]mods.Plugin, plugin mods.Plugin, path, name string) error {
	dir := request.summary.Dir
	old, found := installed[strings.ToLower(plugin.Name)]
	if !found || !strings.EqualFold(old.Jar, name) {
		if mods.Exists(dir, mods.KindPlugins, name) {
			return i18n.NewError(codePluginInstalled, i18n.Params{"file": name})
		}
	}
	if !found {
		return savePlugin(dir, path, name)
	}
	if request.version == 0 {
		return i18n.NewError(codePluginInstalled, i18n.Params{"file": old.Jar})
	}
	// en Windows el archivo esta en uso, y en los demas quedaria a medias
	if _, held := lock.HeldBy(dir); held || isActive(s.servers.Status(request.summary.Name).State) {
		return i18n.NewError(codePluginStopFirst, i18n.Params{"name": plugin.Name})
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return mods.ReplacePlugin(dir, old, name, file)
}

// installPlugin baja un plugin de Hangar con lo que necesite
func (s *Server) installPlugin(request pluginRequest, report func(JobProgress)) error {
	dir := request.summary.Dir
	installed := mods.InstalledPlugins(dir)
	chosen, err := s.resolvePlugins(request, installed)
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

	paths := make([]string, len(chosen))
	for i, item := range chosen {
		download := item.version.Download()
		if download.File.Size > mods.MaxUploadBytes {
			return i18n.NewError("addon.too_large", i18n.Params{"maxMB": mods.MaxUploadBytes >> 20})
		}
		folder := filepath.Join(temp, strconv.Itoa(i))
		if err := os.Mkdir(folder, 0755); err != nil {
			return err
		}
		paths[i] = filepath.Join(folder, filepath.Base(download.File.Name))
		if err := s.hangar.Fetch(download, paths[i]); err != nil {
			return err
		}
	}

	origins := map[string]mods.Origin{}
	// primero las dependencias
	for i := len(chosen) - 1; i >= 0; i-- {
		name, plugin := filepath.Base(paths[i]), mods.ReadPlugin(paths[i])
		if i > 0 {
			// el nombre que declara puede no ser el de su pagina
			if _, already := installed[strings.ToLower(plugin.Name)]; already || mods.Exists(dir, mods.KindPlugins, name) {
				continue
			}
			if err := savePlugin(dir, paths[i], name); err != nil {
				return err
			}
		} else if err := s.placePlugin(request, installed, plugin, paths[i], name); err != nil {
			return err
		}
		if plugin.Name != "" {
			origins[plugin.Name] = mods.Origin{
				Source: sourceHangar, ID: chosen[i].project,
				Version: chosen[i].version.ID, SHA256: chosen[i].version.Download().File.SHA256,
			}
		}
	}
	return mods.RememberOrigins(dir, origins)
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
func (s *Server) installSpigotPlugin(request pluginRequest, report func(JobProgress)) error {
	dir, id := request.summary.Dir, request.project
	resource, err := s.spiget.Resource(id)
	if err != nil {
		return err
	}
	if resource.External {
		return i18n.NewError(codePluginExternal, i18n.Params{"name": resource.Name})
	}
	if request.version != 0 && request.version != resource.Version.ID {
		return i18n.NewError(codePluginOldVersion, nil)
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

	plugin := mods.ReadPlugin(path)
	file := strings.TrimLeft(unsafeFileChars.ReplaceAllString(plugin.Name, "-"), ".-")
	if file == "" {
		return i18n.NewError(codePluginNotAPlugin, i18n.Params{"name": resource.Name})
	}

	installed := mods.InstalledPlugins(dir)
	// no se buscan solas: con solo el nombre se podria bajar otro que se llame
	// igual
	missing := slices.DeleteFunc(mods.PluginDepends(path), func(needed string) bool {
		_, already := installed[strings.ToLower(needed)]
		return already
	})
	if len(missing) > 0 {
		return i18n.NewError(codePluginNeeds, i18n.Params{"name": plugin.Name, "needed": strings.Join(missing, ", ")})
	}
	if err := s.placePlugin(request, installed, plugin, path, file+".jar"); err != nil {
		return err
	}
	return mods.RememberOrigins(dir, map[string]mods.Origin{plugin.Name: {Source: sourceSpigot, ID: id}})
}

// chosenPlugin es un plugin de Hangar con la version que se va a instalar
type chosenPlugin struct {
	project int
	version hangar.Version
}

// resolvePlugins elige la version del plugin y las de todo lo que necesita y no
// esta instalado. el pedido va primero
func (s *Server) resolvePlugins(request pluginRequest, installed map[string]mods.Plugin) ([]chosenPlugin, error) {
	project, mcVersion := request.project, request.summary.Meta.MCVersion
	root, err := s.hangar.Project(project)
	if err != nil {
		return nil, err
	}
	type wanted struct {
		id           int
		name, parent string
	}
	var versions []chosenPlugin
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
		var version hangar.Version
		ok := true
		if current.id == project && request.version != 0 {
			version, err = s.hangar.Version(project, request.version)
		} else {
			version, ok, err = s.hangar.Latest(current.id, mcVersion)
		}
		if err != nil {
			return nil, err
		}
		file := version.Download()
		switch {
		case ok && file.URL != "" && file.File.Name != "":
			versions = append(versions, chosenPlugin{current.id, version})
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
