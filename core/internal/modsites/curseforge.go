package modsites

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
)

const (
	curseMinecraft = 432
	curseMods      = 6
	// de cuantas en cuantas se piden las versiones: es lo mas que devuelve
	curseFilesPage     = 50
	curseSortDownloads = 6
	curseRelease       = 1
	curseBeta          = 2
	curseSHA1          = 1
	curseRequired      = 3
)

// los numeros con que CurseForge llama a cada loader, y como los escribe en
// cada archivo
var (
	curseLoaderIDs   = map[string]int{"forge": 1, "fabric": 4, "quilt": 5, "neoforge": 6}
	curseLoaderNames = []string{"forge", "fabric", "quilt", "neoforge"}
)

// ErrCurseForgeKey es que CurseForge no acepto la clave
var ErrCurseForgeKey = i18n.Static("CurseForge no aceptó la clave")

// CurseForge pide una clave, que es de cada uno y no se puede repartir con el
// programa: sale de la configuracion
type CurseForge struct {
	API string
	// de donde se aceptan descargas
	CDN []string
	// y de donde los iconos
	Icons string
	Key   func() string
	http  *http.Client
}

func NewCurseForge(key func() string) *CurseForge {
	return &CurseForge{
		API: "https://api.curseforge.com/v1", CDN: []string{"https://edge.forgecdn.net/", "https://mediafilez.forgecdn.net/"},
		Icons: "https://media.forgecdn.net/", Key: key, http: &http.Client{Timeout: 15 * time.Second},
	}
}

var curseID = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

func (c *CurseForge) ValidID(id string) bool { return curseID.MatchString(id) }

func (c *CurseForge) get(path string, query url.Values, target any) error {
	err := getJSON(c.http, c.API+path, query, http.Header{"X-Api-Key": {c.Key()}}, target)
	if errors.Is(err, errForbidden) {
		return ErrCurseForgeKey
	}
	return err
}

type cursePagination struct {
	Index int `json:"index"`
	Count int `json:"resultCount"`
	Total int `json:"totalCount"`
}

func (p cursePagination) more() bool { return p.Count > 0 && p.Index+p.Count < p.Total }

type curseMod struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Summary string `json:"summary"`
	Links   struct {
		Website string `json:"websiteUrl"`
	} `json:"links"`
	Authors []struct {
		Name string `json:"name"`
	} `json:"authors"`
	Logo struct {
		Thumbnail string `json:"thumbnailUrl"`
	} `json:"logo"`
	Downloads float64 `json:"downloadCount"`
	// nulo es que si
	Distribution *bool `json:"allowModDistribution"`
}

func (c *CurseForge) project(mod curseMod) Project {
	project := Project{
		ID: strconv.Itoa(mod.ID), Slug: mod.Slug, Title: mod.Name, Description: mod.Summary, Page: mod.page(),
		Downloads: int64(mod.Downloads), External: mod.Distribution != nil && !*mod.Distribution,
	}
	if len(mod.Authors) > 0 {
		project.Author = mod.Authors[0].Name
	}
	if fromHosts(mod.Logo.Thumbnail, []string{c.Icons}) {
		project.Icon = mod.Logo.Thumbnail
	}
	return project
}

func (m curseMod) page() string {
	if strings.HasPrefix(m.Links.Website, "https://www.curseforge.com/") {
		return m.Links.Website
	}
	return "https://www.curseforge.com/minecraft/mc-mods/" + url.PathEscape(m.Slug)
}

// curseLoaders es el filtro de loaders: uno solo o una lista
func curseLoaders(query url.Values, loaders []string) {
	ids := make([]string, len(loaders))
	for i, loader := range loaders {
		ids[i] = strconv.Itoa(curseLoaderIDs[loader])
	}
	if len(ids) == 1 {
		query.Set("modLoaderType", ids[0])
	} else {
		query.Set("modLoaderTypes", "["+strings.Join(ids, ",")+"]")
	}
}

func (c *CurseForge) Search(text string, target Target, page int) ([]Project, bool, error) {
	query := url.Values{
		"gameId": {strconv.Itoa(curseMinecraft)}, "classId": {strconv.Itoa(curseMods)}, "gameVersion": {target.MCVersion},
		"sortField": {strconv.Itoa(curseSortDownloads)}, "sortOrder": {"desc"},
		"pageSize": {strconv.Itoa(PageSize)}, "index": {strconv.Itoa(page * PageSize)},
	}
	curseLoaders(query, target.Loaders)
	if text != "" {
		query.Set("searchFilter", text)
	}
	var found struct {
		Data       []curseMod      `json:"data"`
		Pagination cursePagination `json:"pagination"`
	}
	if err := c.get("/mods/search", query, &found); err != nil {
		return nil, false, err
	}
	projects := make([]Project, len(found.Data))
	for i, mod := range found.Data {
		projects[i] = c.project(mod)
	}
	return projects, found.Pagination.more(), nil
}

func (c *CurseForge) mod(id string) (curseMod, error) {
	var found struct {
		Data curseMod `json:"data"`
	}
	return found.Data, c.get("/mods/"+url.PathEscape(id), nil, &found)
}

func (c *CurseForge) Project(id string) (Project, error) {
	mod, err := c.mod(id)
	if err != nil {
		return Project{}, err
	}
	return c.project(mod), nil
}

type curseFile struct {
	ID          int       `json:"id"`
	DisplayName string    `json:"displayName"`
	Name        string    `json:"fileName"`
	Release     int       `json:"releaseType"`
	Date        time.Time `json:"fileDate"`
	Size        int64     `json:"fileLength"`
	// vacia si el autor no deja que otros programas lo bajen
	URL    string `json:"downloadUrl"`
	Hashes []struct {
		Value string `json:"value"`
		Algo  int    `json:"algo"`
	} `json:"hashes"`
	// mezcla versiones de Minecraft, loaders y "Client" o "Server"
	GameVersions []string `json:"gameVersions"`
	Dependencies []struct {
		Mod      int `json:"modId"`
		Relation int `json:"relationType"`
	} `json:"dependencies"`
	ServerPack bool `json:"isServerPack"`
}

// loads dice si alguno de los loaders lo carga. los archivos viejos no dicen de
// cual son: esos eran todos de Forge
func (f curseFile) loads(loaders []string) bool {
	declared := false
	for _, tag := range f.GameVersions {
		tag = strings.ToLower(tag)
		if slices.Contains(loaders, tag) {
			return true
		}
		declared = declared || slices.Contains(curseLoaderNames, tag)
	}
	return !declared && slices.Contains(loaders, "forge")
}

func (f curseFile) version(page string, target Target) Version {
	version := Version{
		ID: strconv.Itoa(f.ID), Name: f.DisplayName, Date: f.Date,
		Compatible: slices.Contains(f.GameVersions, target.MCVersion) && f.loads(target.Loaders),
		File:       File{Name: f.Name, URL: f.URL, Page: page + "/files/" + strconv.Itoa(f.ID), Size: f.Size, algo: "sha1"},
	}
	switch f.Release {
	case curseRelease:
	case curseBeta:
		version.Channel = "Beta"
	default:
		version.Channel = "Alpha"
	}
	for _, hash := range f.Hashes {
		if hash.Algo == curseSHA1 {
			version.File.hash = hash.Value
		}
	}
	for _, dependency := range f.Dependencies {
		if dependency.Relation == curseRequired {
			version.Requires = append(version.Requires, strconv.Itoa(dependency.Mod))
		}
	}
	return version
}

func (c *CurseForge) Versions(project string, target Target, all bool, page int) ([]Version, bool, error) {
	mod, err := c.mod(project)
	if err != nil {
		return nil, false, err
	}
	query := url.Values{"pageSize": {strconv.Itoa(curseFilesPage)}, "index": {strconv.Itoa(page * curseFilesPage)}}
	if !all {
		query.Set("gameVersion", target.MCVersion)
	}
	var found struct {
		Data       []curseFile     `json:"data"`
		Pagination cursePagination `json:"pagination"`
	}
	if err := c.get("/mods/"+url.PathEscape(project)+"/files", query, &found); err != nil {
		return nil, false, err
	}
	versions := []Version{}
	for _, file := range found.Data {
		if !file.ServerPack && file.loads(target.Loaders) {
			versions = append(versions, file.version(mod.page(), target))
		}
	}
	slices.SortStableFunc(versions, func(a, b Version) int { return b.Date.Compare(a.Date) })
	return versions, found.Pagination.more(), nil
}

func (c *CurseForge) Version(project, id string, target Target) (Version, error) {
	mod, err := c.mod(project)
	if err != nil {
		return Version{}, err
	}
	var found struct {
		Data curseFile `json:"data"`
	}
	if err := c.get("/mods/"+url.PathEscape(project)+"/files/"+url.PathEscape(id), nil, &found); err != nil {
		return Version{}, err
	}
	return found.Data.version(mod.page(), target), nil
}

func (c *CurseForge) Fetch(file File, destination string) error {
	return fetch(file, c.CDN, destination)
}
