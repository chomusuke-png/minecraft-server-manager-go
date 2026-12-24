package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/hangar"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/modrinth"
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
	sourceHangar   = "hangar"
	sourceModrinth = "modrinth"
	sourceSpigot   = "spigot"
)

type pluginHit struct {
	Source      string `json:"source"`
	ID          string `json:"id"`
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
}

// installedPlugins son los plugins de una instancia y de donde salieron
type installedPlugins struct {
	byName  map[string]mods.Plugin
	origins map[string]mods.Origin
}

func readInstalled(dir string) installedPlugins {
	return installedPlugins{mods.InstalledPlugins(dir), mods.Origins(dir)}
}

// find busca el plugin de una pagina. primero por de donde se instalo, porque
// el titulo puede no ser su nombre: Simple Voice Chat se llama voicechat. por el
// titulo solo si no se sabe, o si salio de otro sitio: en uno mismo hay varios
// que se llaman igual
func (p installedPlugins) find(source, id, title string) (mods.Plugin, bool) {
	for name, origin := range p.origins {
		if plugin, ok := p.byName[name]; ok && origin.Source == source && string(origin.ID) == id {
			return plugin, true
		}
	}
	name := strings.ToLower(title)
	plugin, ok := p.byName[name]
	if ok && p.origins[name].Source == source {
		return mods.Plugin{}, false
	}
	return plugin, ok
}

// handleSearchPlugins busca en uno de los sitios, el de ?source=
func (s *Server) handleSearchPlugins(w http.ResponseWriter, r *http.Request) {
	summary, err := pluginInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	query := r.URL.Query()
	source := query.Get("source")
	search := map[string]func(text, mcVersion string, page int) ([]pluginHit, bool, error){
		sourceHangar: s.searchHangar, sourceModrinth: s.searchModrinth, sourceSpigot: s.searchSpigot,
	}[source]
	if search == nil {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "source"}))
		return
	}
	page, _ := strconv.Atoi(query.Get("page"))
	wanted := pluginQuery{source, strings.TrimSpace(query.Get("q")), summary.Meta.MCVersion, max(0, page)}
	hits, more, err := s.searches.get(wanted, func() ([]pluginHit, bool, error) {
		return search(wanted.text, wanted.mcVersion, wanted.page)
	})
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codePluginSearchFailed, i18n.Params{"error": err}))
		return
	}

	installed := readInstalled(summary.Dir)
	results := pluginResults{Hits: append([]pluginHit{}, hits...), More: more}
	for i, hit := range results.Hits {
		plugin, already := installed.find(source, hit.ID, hit.Title)
		results.Hits[i].Installed, results.Hits[i].InstalledVersion = already, plugin.Version
	}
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
			Source: sourceHangar, ID: strconv.Itoa(project.ID), Title: project.Name, Description: project.Description, Author: project.Namespace.Owner,
			Icon: icon, URL: project.Page(), Downloads: project.Stats.Downloads, Compatible: true,
		})
	}
	return hits, (page+1)*hangar.PageSize < results.Pagination.Count, nil
}

func (s *Server) searchModrinth(text, mcVersion string, page int) ([]pluginHit, bool, error) {
	results, err := s.modrinth.Search(text, mcVersion, page*modrinth.PageSize)
	if err != nil {
		return nil, false, err
	}
	var hits []pluginHit
	for _, found := range results.Hits {
		icon := found.Icon
		if !strings.HasPrefix(icon, s.modrinth.CDN) {
			icon = ""
		}
		hits = append(hits, pluginHit{
			Source: sourceModrinth, ID: found.ID, Title: found.Title, Description: found.Description, Author: found.Author,
			Icon: icon, URL: found.Page(), Downloads: found.Downloads, Compatible: true,
		})
	}
	return hits, (page+1)*modrinth.PageSize < results.Total, nil
}

func (s *Server) searchSpigot(text, mcVersion string, page int) ([]pluginHit, bool, error) {
	resources, more, err := s.spiget.Search(text, page)
	if err != nil {
		return nil, false, err
	}
	var hits []pluginHit
	for _, resource := range resources {
		hits = append(hits, pluginHit{
			Source: sourceSpigot, ID: strconv.Itoa(resource.ID), Title: resource.Name, Description: resource.Tag, Icon: resource.IconURL(),
			URL: resource.Page(), Downloads: resource.Downloads, Compatible: resource.Supports(mcVersion), External: resource.External,
		})
	}
	return hits, more, nil
}

// pluginProject lee de la ruta de que plugin se habla
func pluginProject(r *http.Request) (source, id string, err error) {
	source, id = r.PathValue("source"), r.PathValue("project")
	if source != sourceHangar && source != sourceModrinth && source != sourceSpigot {
		return "", "", i18n.NewError(codeBadRequest, i18n.Params{"error": "source"})
	}
	if !validPluginID(source, id) {
		return "", "", i18n.NewError(codeBadRequest, i18n.Params{"error": "project"})
	}
	return source, id, nil
}

// validPluginID revisa el ID de un proyecto o de una version de ese sitio
func validPluginID(source, id string) bool {
	if source == sourceModrinth {
		return modrinth.ValidID(id)
	}
	number, err := strconv.Atoi(id)
	return err == nil && number > 0
}

type pluginVersion struct {
	ID   string    `json:"id"`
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
	list := map[string]func(string, string, bool, int) ([]pluginVersion, bool, error){
		sourceHangar: s.hangarVersions, sourceModrinth: s.modrinthVersions, sourceSpigot: s.spigotVersions,
	}[source]
	versions, more, err := list(project, summary.Meta.MCVersion, r.URL.Query().Get("all") == "1", max(0, page))
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codePluginSearchFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions, "more": more})
}

func (s *Server) hangarVersions(project string, mcVersion string, all bool, page int) ([]pluginVersion, bool, error) {
	filter := mcVersion
	if all {
		filter = ""
	}
	found, more, err := s.hangar.Versions(hangarID(project), filter, page)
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
			ID: strconv.Itoa(version.ID), Name: version.Name, Date: version.Created, Channel: channel,
			Compatible: version.Supports(mcVersion), URL: download.External,
		})
	}
	return versions, more, nil
}

func (s *Server) modrinthVersions(project string, mcVersion string, all bool, page int) ([]pluginVersion, bool, error) {
	filter := mcVersion
	if all {
		filter = ""
	}
	// Modrinth las manda todas juntas
	found, err := s.modrinth.Versions(project, filter)
	if err != nil {
		return nil, false, err
	}
	start := min(page*modrinth.PageSize, len(found))
	end := min(start+modrinth.PageSize, len(found))
	versions := make([]pluginVersion, 0, end-start)
	for _, version := range found[start:end] {
		channel := version.Channel
		if channel == "release" {
			channel = ""
		}
		versions = append(versions, pluginVersion{
			ID: version.ID, Name: version.Name, Date: version.Created, Channel: channel, Compatible: version.Supports(mcVersion),
		})
	}
	return versions, end < len(found), nil
}

func (s *Server) spigotVersions(project string, _ string, _ bool, page int) ([]pluginVersion, bool, error) {
	id, _ := strconv.Atoi(project)
	resource, err := s.spiget.Resource(id)
	if err != nil {
		return nil, false, err
	}
	found, more, err := s.spiget.Versions(id, page)
	if err != nil {
		return nil, false, err
	}
	versions := make([]pluginVersion, 0, len(found))
	for _, version := range found {
		item := pluginVersion{ID: strconv.Itoa(version.ID), Name: version.Name, Date: time.Unix(version.Released, 0), Compatible: true}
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
	source  string
	project string
	// vacia es la mas nueva que sirva. si se elige una, reemplaza a la instalada
	version string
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
	request := pluginRequest{summary: summary, source: source, project: project, version: r.URL.Query().Get("version")}
	if request.version != "" && !validPluginID(source, request.version) {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "version"}))
		return
	}
	install := s.installPlugin
	if source == sourceSpigot {
		install = s.installSpigotPlugin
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
	if request.version == "" {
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

// installPlugin baja un plugin de Hangar o Modrinth con lo que necesite
func (s *Server) installPlugin(request pluginRequest, report func(JobProgress)) error {
	dir, site := request.summary.Dir, s.pluginSource(request.source)
	known := readInstalled(dir)
	installed := known.byName
	chosen, needed, err := resolvePlugins(site, request, known)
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
		if item.release.size > mods.MaxUploadBytes {
			return i18n.NewError("addon.too_large", i18n.Params{"maxMB": mods.MaxUploadBytes >> 20})
		}
		folder := filepath.Join(temp, strconv.Itoa(i))
		if err := os.Mkdir(folder, 0755); err != nil {
			return err
		}
		paths[i] = filepath.Join(folder, filepath.Base(item.release.file))
		if err := site.fetch(item.release, paths[i]); err != nil {
			return err
		}
	}

	origins := map[string]mods.Origin{}
	// si estaba desactivado, lo que necesita se deja como esta
	staysOff := false
	// primero las dependencias
	for i := len(chosen) - 1; i >= 0; i-- {
		name, plugin := filepath.Base(paths[i]), mods.ReadPlugin(paths[i])
		if plugin.Name == "" {
			// en Modrinth un mismo proyecto puede ser mod y plugin
			return i18n.NewError(codePluginNotAPlugin, i18n.Params{"name": name})
		}
		checksum, err := mods.Checksum(paths[i])
		if err != nil {
			return err
		}
		if i > 0 {
			// el nombre que declara puede no ser el de su pagina
			if other, already := installed[strings.ToLower(plugin.Name)]; already {
				needed = append(needed, other.Jar)
				continue
			}
			if mods.Exists(dir, mods.KindPlugins, name) {
				needed = append(needed, name)
				continue
			}
			if err := savePlugin(dir, paths[i], name); err != nil {
				return err
			}
		} else if err := s.placePlugin(request, installed, plugin, paths[i], name); err != nil {
			return err
		} else if old, replaced := installed[strings.ToLower(plugin.Name)]; replaced {
			staysOff = !old.Enabled
		}
		origins[plugin.Name] = mods.Origin{
			Source: request.source, ID: mods.SiteID(chosen[i].project),
			Version: mods.SiteID(chosen[i].release.id), SHA256: checksum,
		}
	}
	if !staysOff {
		if err := mods.EnableNeeded(dir, mods.KindPlugins, needed); err != nil {
			return err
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
	dir := request.summary.Dir
	id, _ := strconv.Atoi(request.project)
	resource, err := s.spiget.Resource(id)
	if err != nil {
		return err
	}
	if resource.External {
		return i18n.NewError(codePluginExternal, i18n.Params{"name": resource.Name})
	}
	if request.version != "" && request.version != strconv.Itoa(resource.Version.ID) {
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
	var needed []string
	missing := slices.DeleteFunc(mods.PluginDepends(path), func(name string) bool {
		found, already := installed[strings.ToLower(name)]
		if already {
			needed = append(needed, found.Jar)
		}
		return already
	})
	if len(missing) > 0 {
		return i18n.NewError(codePluginNeeds, i18n.Params{"name": plugin.Name, "needed": strings.Join(missing, ", ")})
	}
	if err := s.placePlugin(request, installed, plugin, path, file+".jar"); err != nil {
		return err
	}
	if old, replaced := installed[strings.ToLower(plugin.Name)]; !replaced || old.Enabled {
		if err := mods.EnableNeeded(dir, mods.KindPlugins, needed); err != nil {
			return err
		}
	}
	return mods.RememberOrigins(dir, map[string]mods.Origin{plugin.Name: {Source: sourceSpigot, ID: mods.SiteID(request.project)}})
}

// chosenPlugin es un plugin con la version que se va a instalar
type chosenPlugin struct {
	project string
	release pluginRelease
}

// resolvePlugins elige la version del plugin y las de todo lo que necesita y no
// esta instalado. el pedido va primero. needed son los .jar de lo que ya estaba
func resolvePlugins(site pluginSource, request pluginRequest, installed installedPlugins) (chosen []chosenPlugin, needed []string, err error) {
	project, mcVersion := request.project, request.summary.Meta.MCVersion
	title, err := site.title(project)
	if err != nil {
		return nil, nil, err
	}
	type wanted struct {
		pluginNeed
		parent string
	}
	seen := map[string]bool{project: true}
	for pending := []wanted{{pluginNeed: pluginNeed{project, title}}}; len(pending) > 0; pending = pending[1:] {
		if len(chosen) == maxPluginDownloads {
			return nil, nil, i18n.Errorf("el plugin pide demasiadas dependencias")
		}
		current := pending[0]
		missing := i18n.NewError(codePluginDependency, i18n.Params{"name": current.parent, "dependency": current.name, "version": mcVersion})
		if current.project == "" {
			return nil, nil, missing
		}
		var release pluginRelease
		ok := true
		if current.project == project && request.version != "" {
			release, err = site.release(project, request.version)
		} else {
			release, ok, err = site.latest(current.project, mcVersion)
		}
		if err != nil {
			return nil, nil, err
		}
		switch {
		case ok && release.file != "":
			chosen = append(chosen, chosenPlugin{current.project, release})
		case current.parent != "":
			return nil, nil, missing
		case ok:
			// se baja del sitio de su autor, sin nada con que comprobarlo
			return nil, nil, i18n.NewError(codePluginExternal, i18n.Params{"name": current.name})
		default:
			return nil, nil, i18n.NewError(codePluginNoVersion, i18n.Params{"name": current.name, "version": mcVersion})
		}

		for _, need := range release.needs {
			if plugin, already := installed.find(request.source, need.project, need.name); already {
				needed = append(needed, plugin.Jar)
				continue
			}
			if seen[need.project] {
				continue
			}
			if need.project != "" {
				seen[need.project] = true
			}
			pending = append(pending, wanted{need, current.name})
		}
	}
	return chosen, needed, nil
}
