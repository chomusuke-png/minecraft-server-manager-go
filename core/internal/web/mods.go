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
	"time"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/modsites"
)

const (
	codeModsUnsupported  = "mod.unsupported"
	codeModSearchFailed  = "mod.search_failed"
	codeModNoVersion     = "mod.no_version"
	codeModInstalled     = "mod.already_installed"
	codeModExternal      = "mod.external"
	codeModDependency    = "mod.dependency_unavailable"
	codeModInstallFailed = "mod.install_failed"
	codeModStopFirst     = "mod.stop_first"
	codeModClientOnly    = "mod.client_only"
	codeModTooMany       = "mod.too_many"
)

const (
	siteModrinth   = sourceModrinth
	siteCurseForge = "curseforge"
)

// por que no se puede buscar en CurseForge
const (
	curseNoKey  = "no_key"
	curseBadKey = "bad_key"
)

// un mod grande puede traer varias bibliotecas, pero mas que esto es un error
// de quien lo publico
const maxModDownloads = 40

// modTarget dice que mods carga la instancia. ok es falso si no carga ninguno o
// no se sabe su version de Minecraft
func modTarget(meta *instance.InstanceMeta) (target modsites.Target, ok bool) {
	if meta == nil || meta.MCVersion == "" {
		return modsites.Target{}, false
	}
	loader := meta.LoaderType
	if loader == "arclight" {
		// corre sobre otro loader, y los mods son los de ese
		loader = downloader.ArclightBase(meta.LoaderVersion)
	}
	target.MCVersion = meta.MCVersion
	switch loader {
	case "fabric", "forge":
		target.Loaders = []string{loader}
	case "quilt":
		target.Loaders = []string{"quilt", "fabric"}
	case "neoforge":
		target.Loaders = []string{"neoforge"}
		if meta.MCVersion == "1.20.1" {
			// esa version todavia cargaba los de Forge
			target.Loaders = append(target.Loaders, "forge")
		}
	default:
		return modsites.Target{}, false
	}
	return target, true
}

func modInstance(r *http.Request) (instance.Summary, modsites.Target, error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		return summary, modsites.Target{}, err
	}
	target, ok := modTarget(summary.Meta)
	if !ok {
		return summary, target, i18n.NewError(codeModsUnsupported, nil)
	}
	return summary, target, nil
}

func (s *Server) curseForgeKey() string {
	return s.store.Get().CurseForgeAPIKey
}

type modHit struct {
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
	// los dos sitios filtran por version y loader: siempre es verdadero
	Compatible bool `json:"compatible"`
	// solo se baja con el navegador
	External bool `json:"external"`
}

type modResults struct {
	Hits []modHit `json:"hits"`
	More bool     `json:"more"`
	// que le falta a la clave de CurseForge, si por eso no se pudo buscar
	CurseForge string `json:"curseforge,omitempty"`
}

// handleSearchMods busca en uno de los sitios, el de ?source=
func (s *Server) handleSearchMods(w http.ResponseWriter, r *http.Request) {
	summary, target, err := modInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	query := r.URL.Query()
	source := query.Get("source")
	site, known := s.modSites[source]
	if !known {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "source"}))
		return
	}
	if source == siteCurseForge && s.curseForgeKey() == "" {
		writeJSON(w, http.StatusOK, modResults{Hits: []modHit{}, CurseForge: curseNoKey})
		return
	}
	text := strings.TrimSpace(query.Get("q"))
	page, _ := strconv.Atoi(query.Get("page"))
	projects, more, err := site.Search(text, target, max(0, page))
	if errors.Is(err, modsites.ErrCurseForgeKey) {
		writeJSON(w, http.StatusOK, modResults{Hits: []modHit{}, CurseForge: curseBadKey})
		return
	}
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeModSearchFailed, i18n.Params{"error": err}))
		return
	}

	installed := newInstalledMods(summary.Dir)
	results := modResults{Hits: []modHit{}, More: more}
	for _, project := range projects {
		mod, already := installed.find(source, project)
		results.Hits = append(results.Hits, modHit{
			Source: source, ID: project.ID, Title: project.Title, Description: project.Description, Author: project.Author,
			Icon: project.Icon, URL: project.Page, Downloads: project.Downloads, Installed: already, InstalledVersion: mod.Version,
			Compatible: true, External: project.External,
		})
	}
	// primero los que llevan en el nombre lo que se busca, contando lo que va
	// entre parentesis, que suele ser la sigla
	signless := func(name string) string { return nameSigns.ReplaceAllString(strings.ToLower(name), "") }
	wanted := signless(text)
	named := func(hit modHit) int {
		if strings.Contains(signless(hit.Title), wanted) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(results.Hits, func(a, b modHit) int {
		return cmp.Or(cmp.Compare(named(a), named(b)), cmp.Compare(b.Downloads, a.Downloads))
	})
	writeJSON(w, http.StatusOK, results)
}

var (
	nameNotes = regexp.MustCompile(`[(\[][^)\]]*[)\]]`)
	nameSigns = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// plainName deja un nombre para comparar: "Just Enough Items (JEI)" es el mismo
// que "just-enough-items"
func plainName(name string) string {
	return nameSigns.ReplaceAllString(strings.ToLower(nameNotes.ReplaceAllString(name, "")), "")
}

// installedMods es lo que ya tiene la instancia, para no repetirlo
type installedMods struct {
	mods    []mods.Mod
	origins map[string]mods.ModOrigin
}

func newInstalledMods(dir string) installedMods {
	return installedMods{mods.InstalledMods(dir), mods.ModOrigins(dir)}
}

// find busca un proyecto entre los instalados: el que se bajo de ahi o, si se
// subio a mano o vino del otro sitio, el que se llama igual
func (i installedMods) find(source string, project modsites.Project) (mods.Mod, bool) {
	for _, mod := range i.mods {
		if origin := i.origins[strings.ToLower(mod.Jar)]; origin.Source == source && origin.ID == project.ID {
			return mod, true
		}
	}
	title, slug := plainName(project.Title), plainName(project.Slug)
	for _, mod := range i.mods {
		if i.origins[strings.ToLower(mod.Jar)].Source == source {
			// salio de otro proyecto del mismo sitio
			continue
		}
		if title != "" && plainName(mod.Name) == title || slug != "" && slices.ContainsFunc(mod.IDs, func(id string) bool { return plainName(id) == slug }) {
			return mod, true
		}
	}
	return mods.Mod{}, false
}

// sharing busca el que trae alguno de los mismos mods: el loader no acepta dos
func (i installedMods) sharing(other mods.Mod) (mods.Mod, bool) {
	for _, mod := range i.mods {
		if slices.ContainsFunc(mod.IDs, func(id string) bool { return slices.Contains(other.IDs, id) }) {
			return mod, true
		}
	}
	return mods.Mod{}, false
}

// modProject lee de la ruta de que mod se habla
func (s *Server) modProject(r *http.Request) (source string, site modsites.Site, project string, err error) {
	source, project = r.PathValue("source"), r.PathValue("project")
	site, known := s.modSites[source]
	if !known {
		return "", nil, "", i18n.NewError(codeBadRequest, i18n.Params{"error": "source"})
	}
	if !site.ValidID(project) {
		return "", nil, "", i18n.NewError(codeBadRequest, i18n.Params{"error": "project"})
	}
	return source, site, project, nil
}

type modVersion struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Date time.Time `json:"date"`
	// "Beta" o "Alpha". vacio en las estables
	Channel    string `json:"channel,omitempty"`
	Compatible bool   `json:"compatible"`
	Installed  bool   `json:"installed"`
	// donde bajarla con el navegador, si el panel no puede
	URL string `json:"url,omitempty"`
}

// handleModVersions lista las versiones de un mod para elegir una. con all=1
// van tambien las de otras versiones de Minecraft, siempre del mismo loader
func (s *Server) handleModVersions(w http.ResponseWriter, r *http.Request) {
	summary, target, err := modInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	source, site, project, err := s.modProject(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	found, more, err := site.Versions(project, target, r.URL.Query().Get("all") == "1", max(0, page))
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeModSearchFailed, i18n.Params{"error": err}))
		return
	}
	current := ""
	for _, origin := range mods.ModOrigins(summary.Dir) {
		if origin.Source == source && origin.ID == project {
			current = origin.Version
		}
	}
	versions := make([]modVersion, len(found))
	for i, version := range found {
		versions[i] = modVersion{
			ID: version.ID, Name: version.Name, Date: version.Date, Channel: version.Channel,
			Compatible: version.Compatible, Installed: version.ID == current,
		}
		if version.File.URL == "" {
			versions[i].URL = version.File.Page
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions, "more": more})
}

// modRequest es lo que se pidio instalar
type modRequest struct {
	summary instance.Summary
	target  modsites.Target
	source  string
	project string
	// vacia es la mas nueva que sirva. si se elige una, reemplaza a la instalada
	version string
}

// handleInstallMod baja un mod y lo que necesita. se puede con el servidor
// andando: se carga en el proximo reinicio. cambiar la version de uno instalado
// pide detenerlo
func (s *Server) handleInstallMod(w http.ResponseWriter, r *http.Request) {
	summary, target, err := modInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	source, site, project, err := s.modProject(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	request := modRequest{summary: summary, target: target, source: source, project: project, version: r.URL.Query().Get("version")}
	if request.version != "" && !site.ValidID(request.version) {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "version"}))
		return
	}
	job, err := s.jobs.start(summary.Name, "mod", languageOf(r), func(report func(JobProgress)) error {
		defer s.sizes.forget(summary.Name)
		err := s.installMod(site, request, report)
		var translatable *i18n.Error
		if err != nil && !errors.As(err, &translatable) {
			return i18n.Wrap(err, codeModInstallFailed, i18n.Params{"error": err})
		}
		return err
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// chosenMod es un proyecto con la version que se va a instalar
type chosenMod struct {
	project modsites.Project
	version modsites.Version
	path    string
	mod     mods.Mod
}

func (s *Server) installMod(site modsites.Site, request modRequest, report func(JobProgress)) error {
	dir := request.summary.Dir
	installed := newInstalledMods(dir)
	chosen, needed, err := resolveMods(site, request, installed)
	if err != nil {
		return err
	}

	// se baja todo antes de tocar la carpeta, para no dejar un mod sin lo que
	// necesita
	temp, err := os.MkdirTemp("", "msm-mods-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	defer watchDownloads(report, temp)()
	for i := range chosen {
		file := chosen[i].version.File
		if err := mods.CheckName(file.Name); err != nil {
			return err
		}
		if file.Size > mods.MaxUploadBytes {
			return i18n.NewError("addon.too_large", i18n.Params{"maxMB": mods.MaxUploadBytes >> 20})
		}
		folder := filepath.Join(temp, strconv.Itoa(i))
		if err := os.Mkdir(folder, 0755); err != nil {
			return err
		}
		chosen[i].path = filepath.Join(folder, file.Name)
		if err := site.Fetch(file, chosen[i].path); err != nil {
			return err
		}
		chosen[i].mod = mods.ReadMod(chosen[i].path)
	}

	root := chosen[0]
	if root.mod.ClientOnly {
		return i18n.NewError(codeModClientOnly, i18n.Params{"name": root.project.Title})
	}
	old, found := installed.find(request.source, root.project)
	if !found {
		old, found = installed.sharing(root.mod)
	}
	name := root.version.File.Name
	switch {
	case found && request.version == "":
		return i18n.NewError(codeModInstalled, i18n.Params{"file": old.Jar})
	case (!found || !strings.EqualFold(old.Jar, name)) && mods.Exists(dir, mods.KindMods, name):
		return i18n.NewError(codeModInstalled, i18n.Params{"file": name})
	case found:
		// en Windows el archivo esta en uso, y en los demas quedaria a medias
		if _, held := lock.HeldBy(dir); held || isActive(s.servers.Status(request.summary.Name).State) {
			return i18n.NewError(codeModStopFirst, i18n.Params{"name": root.project.Title})
		}
	}

	origins := map[string]mods.ModOrigin{}
	// primero las dependencias
	for i := len(chosen) - 1; i >= 0; i-- {
		item := chosen[i]
		jar := item.version.File.Name
		if i > 0 {
			// la pagina puede llamarse distinto que el mod
			if other, already := installed.sharing(item.mod); already {
				needed = append(needed, other.Jar)
				continue
			}
			if mods.Exists(dir, mods.KindMods, jar) {
				needed = append(needed, jar)
				continue
			}
		}
		if err := placeMod(dir, item.path, jar, old, found && i == 0); err != nil {
			return err
		}
		if i == 0 && found && strings.EqualFold(old.Jar, jar) {
			jar = old.Jar
		}
		origins[jar] = mods.ModOrigin{Source: request.source, ID: item.project.ID, Version: item.version.ID}
	}
	if !found || old.Enabled {
		if err := mods.EnableNeeded(dir, mods.KindMods, needed); err != nil {
			return err
		}
	}
	return mods.RememberModOrigins(dir, origins)
}

func placeMod(dir, path, jar string, old mods.Mod, replace bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if replace {
		return mods.Replace(dir, mods.KindMods, old.Jar, old.Enabled, jar, file)
	}
	return mods.Save(dir, mods.KindMods, jar, file)
}

// resolveMods elige la version del mod y las de todo lo que necesita y no esta
// instalado. el pedido va primero. needed son los .jar de lo que ya estaba
func resolveMods(site modsites.Site, request modRequest, installed installedMods) (chosen []chosenMod, needed []string, err error) {
	type wanted struct{ id, parent string }
	seen := map[string]bool{request.project: true}
	for pending := []wanted{{id: request.project}}; len(pending) > 0; pending = pending[1:] {
		current := pending[0]
		project, err := site.Project(current.id)
		if err != nil {
			return nil, nil, err
		}
		if current.parent != "" {
			if mod, already := installed.find(request.source, project); already {
				needed = append(needed, mod.Jar)
				continue
			}
		}
		if len(chosen) == maxModDownloads {
			return nil, nil, i18n.NewError(codeModTooMany, nil)
		}

		var version modsites.Version
		ok := true
		if current.parent == "" && request.version != "" {
			version, err = site.Version(request.project, request.version, request.target)
		} else {
			version, ok, err = modsites.Latest(site, project.ID, request.target)
		}
		if err != nil {
			return nil, nil, err
		}
		switch {
		case ok && version.File.URL != "":
			chosen = append(chosen, chosenMod{project: project, version: version})
		case current.parent != "":
			return nil, nil, i18n.NewError(codeModDependency, i18n.Params{"name": current.parent, "dependency": project.Title, "version": request.target.MCVersion})
		case ok:
			return nil, nil, i18n.NewError(codeModExternal, i18n.Params{"name": project.Title})
		default:
			return nil, nil, i18n.NewError(codeModNoVersion, i18n.Params{"name": project.Title, "version": request.target.MCVersion})
		}
		for _, id := range version.Requires {
			if !seen[id] {
				seen[id] = true
				pending = append(pending, wanted{id, project.Title})
			}
		}
	}
	return chosen, needed, nil
}

// modViews suma a cada mod lo que declara y de donde se instalo
func modViews(dir string, list []mods.Addon) []addonView {
	installed := newInstalledMods(dir)
	byJar := map[string]mods.Mod{}
	for _, mod := range installed.mods {
		byJar[mod.Jar] = mod
	}
	views := make([]addonView, len(list))
	for i, addon := range list {
		mod := byJar[addon.Name]
		views[i] = addonView{Addon: addon, Title: mod.Name, Version: mod.Version}
		if origin, known := installed.origins[strings.ToLower(addon.Name)]; known {
			views[i].Origin = origin
		}
	}
	return views
}
