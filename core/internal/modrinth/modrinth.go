// Package modrinth busca y descarga plugins de Modrinth
package modrinth

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
)

const (
	defaultAPI = "https://api.modrinth.com/v2"
	defaultCDN = "https://cdn.modrinth.com/data/"
	// PageSize es cuantos resultados trae cada busqueda
	PageSize = 20
)

// los plugins que carga un servidor Paper o Arclight
var pluginLoaders = []string{"paper", "spigot", "bukkit"}

var identifier = regexp.MustCompile(`^[0-9A-Za-z]{1,16}$`)

// ValidID dice si tiene la forma de un ID de proyecto o de version
func ValidID(id string) bool {
	return identifier.MatchString(id)
}

type Client struct {
	API string
	// de donde se aceptan descargas e iconos
	CDN  string
	http *http.Client
}

func New() *Client {
	return &Client{API: defaultAPI, CDN: defaultCDN, http: &http.Client{Timeout: 15 * time.Second}}
}

// Hit es un resultado de la busqueda
type Hit struct {
	ID          string `json:"project_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Icon        string `json:"icon_url"`
	Downloads   int64  `json:"downloads"`
}

// Page es la pagina del plugin para abrir en el navegador
func (h Hit) Page() string {
	return "https://modrinth.com/plugin/" + url.PathEscape(h.Slug)
}

type Results struct {
	Hits  []Hit `json:"hits"`
	Total int   `json:"total_hits"`
}

type Project struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// File es un archivo de una version
type File struct {
	URL     string `json:"url"`
	Name    string `json:"filename"`
	Primary bool   `json:"primary"`
	Size    int64  `json:"size"`
	Hashes  struct {
		SHA512 string `json:"sha512"`
	} `json:"hashes"`
}

// Dependency es algo que usa una version. Project puede venir vacio si no esta
// en Modrinth
type Dependency struct {
	Project string `json:"project_id"`
	File    string `json:"file_name"`
	Type    string `json:"dependency_type"`
}

type Version struct {
	ID      string    `json:"id"`
	Project string    `json:"project_id"`
	Name    string    `json:"version_number"`
	Created time.Time `json:"date_published"`
	// release, beta o alpha
	Channel      string       `json:"version_type"`
	MCVersions   []string     `json:"game_versions"`
	Files        []File       `json:"files"`
	Dependencies []Dependency `json:"dependencies"`
}

// Supports dice si declara funcionar en esa version de Minecraft
func (v Version) Supports(mcVersion string) bool {
	return slices.Contains(v.MCVersions, mcVersion)
}

// Jar es el plugin, sin los archivos de mas que pueda traer la version
func (v Version) Jar() (File, bool) {
	isJar := func(file File) bool { return strings.EqualFold(path.Ext(file.Name), ".jar") }
	index := slices.IndexFunc(v.Files, func(file File) bool { return file.Primary && isJar(file) })
	if index < 0 {
		index = slices.IndexFunc(v.Files, isJar)
	}
	if index < 0 {
		return File{}, false
	}
	return v.Files[index], true
}

func (c *Client) get(path string, query url.Values, target any) error {
	request, err := http.NewRequest(http.MethodGet, c.API+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "minecraft-server-manager")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(response.Body).Decode(target)
	case http.StatusNotFound:
		return httpx.ErrNotFound
	}
	return i18n.Errorf("la API respondió con estado %d", response.StatusCode)
}

func list(values ...string) string {
	data, _ := json.Marshal(values)
	return string(data)
}

// Search busca plugins para una version de Minecraft. sin texto, del mas
// descargado al menos. deja afuera los que solo sirven en el cliente
func (c *Client) Search(text, mcVersion string, offset int) (Results, error) {
	loaders := make([]string, len(pluginLoaders))
	for i, loader := range pluginLoaders {
		loaders[i] = "categories:" + loader
	}
	facets, err := json.Marshal([][]string{{"project_type:plugin"}, loaders, {"versions:" + mcVersion}, {"server_side!=unsupported"}})
	if err != nil {
		return Results{}, err
	}
	query := url.Values{
		"facets": {string(facets)}, "index": {"downloads"},
		"limit": {strconv.Itoa(PageSize)}, "offset": {strconv.Itoa(offset)},
	}
	if text != "" {
		query.Set("query", text)
		query.Set("index", "relevance")
	}
	var results Results
	return results, c.get("/search", query, &results)
}

// Project trae un proyecto por su ID
func (c *Client) Project(id string) (Project, error) {
	var project Project
	return project, c.get("/project/"+url.PathEscape(id), nil, &project)
}

// Projects trae varios de una vez
func (c *Client) Projects(ids []string) ([]Project, error) {
	var projects []Project
	return projects, c.get("/projects", url.Values{"ids": {list(ids...)}}, &projects)
}

// Versions lista todas las versiones que son plugins, de la mas nueva a la mas
// vieja. con mcVersion, solo las que la declaran
func (c *Client) Versions(id, mcVersion string) ([]Version, error) {
	query := url.Values{"loaders": {list(pluginLoaders...)}, "include_changelog": {"false"}}
	if mcVersion != "" {
		query.Set("game_versions", list(mcVersion))
	}
	var versions []Version
	return versions, c.get("/project/"+url.PathEscape(id)+"/version", query, &versions)
}

// Version trae una version por su ID
func (c *Client) Version(id string) (Version, error) {
	var version Version
	return version, c.get("/version/"+url.PathEscape(id), nil, &version)
}

// Latest elige la version para una version de Minecraft: la estable mas nueva,
// o la mas nueva que haya si ninguna es estable. ok es falso si no hay ninguna
func (c *Client) Latest(id, mcVersion string) (version Version, ok bool, err error) {
	versions, err := c.Versions(id, mcVersion)
	if err != nil || len(versions) == 0 {
		return Version{}, false, err
	}
	stable := slices.IndexFunc(versions, func(v Version) bool { return v.Channel == "release" })
	return versions[max(0, stable)], true, nil
}

// Fetch baja un archivo y comprueba que sea el que publico Modrinth
func (c *Client) Fetch(file File, destination string) error {
	if !strings.HasPrefix(file.URL, c.CDN) || file.Hashes.SHA512 == "" {
		return i18n.Errorf("Modrinth devolvió una descarga que no se puede verificar: %s", file.URL)
	}
	return httpx.DownloadVerified(file.URL, destination, "sha512", file.Hashes.SHA512)
}
