// Package spiget busca y descarga plugins de SpigotMC. ese sitio no deja que
// los programas busquen ni descarguen, asi que se usa Spiget, una copia publica
// que mantiene la comunidad
package spiget

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
)

const (
	defaultAPI = "https://api.spiget.org/v2"
	defaultCDN = "https://cdn.spiget.org/file/spiget-resources/"
	// PageSize es cuantos resultados trae cada busqueda, antes de descartar los
	// que no sirven
	PageSize = 20

	maxIconBytes = 64 << 10
)

// lo que no es un plugin de servidor: proxies, programas aparte, Skript, web y
// data packs
var otherCategories = []int{3, 19, 25, 27, 29}

type Client struct {
	API  string
	CDN  string
	http *http.Client
}

func New() *Client {
	return &Client{API: defaultAPI, CDN: defaultCDN, http: &http.Client{Timeout: 15 * time.Second}}
}

type Resource struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Tag  string `json:"tag"`
	// las versiones de Minecraft que declara el autor
	Tested []string `json:"testedVersions"`
	// se baja del sitio de su autor
	External  bool  `json:"external"`
	Premium   bool  `json:"premium"`
	Downloads int64 `json:"downloads"`
	File      struct {
		Type string `json:"type"`
	} `json:"file"`
	Category struct {
		ID int `json:"id"`
	} `json:"category"`
	Icon struct {
		Data string `json:"data"`
	} `json:"icon"`
	// la ultima
	Version struct {
		ID int `json:"id"`
	} `json:"version"`
}

// Version es una version publicada en SpigotMC
type Version struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Released int64  `json:"releaseDate"`
}

const fields = "id,name,tag,testedVersions,external,premium,downloads,file,category,icon,version"

// Page es la pagina del plugin para abrir en el navegador
func (r Resource) Page() string {
	return "https://www.spigotmc.org/resources/" + strconv.Itoa(r.ID) + "/"
}

// VersionURL baja una version desde el navegador. SpigotMC no deja que lo haga
// un programa, y Spiget solo guarda la ultima
func (r Resource) VersionURL(id int) string {
	return r.Page() + "download?version=" + strconv.Itoa(id)
}

// IconURL es el icono incrustado, o vacio si no tiene
func (r Resource) IconURL() string {
	data, err := base64.StdEncoding.DecodeString(r.Icon.Data)
	if err != nil || len(data) == 0 || len(data) > maxIconBytes {
		return ""
	}
	kind := http.DetectContentType(data)
	if !strings.HasPrefix(kind, "image/") {
		return ""
	}
	return "data:" + kind + ";base64," + r.Icon.Data
}

// Supports dice si declara funcionar en esa version de Minecraft. SpigotMC
// casi siempre anota solo la principal: 1.21 vale por 1.21.1
func (r Resource) Supports(mcVersion string) bool {
	major := mcVersion
	if parts := strings.Split(mcVersion, "."); len(parts) > 2 {
		major = strings.Join(parts[:2], ".")
	}
	return slices.Contains(r.Tested, mcVersion) || slices.Contains(r.Tested, major)
}

func (r Resource) usable() bool {
	return !r.Premium && (r.External || r.File.Type == ".jar") && !slices.Contains(otherCategories, r.Category.ID)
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

// Search busca plugins gratuitos por nombre, del mas descargado al menos. page
// empieza en 0. more dice si hay otra pagina
func (c *Client) Search(text string, page int) (resources []Resource, more bool, err error) {
	path := "/resources/free"
	query := url.Values{
		"size": {strconv.Itoa(PageSize)}, "page": {strconv.Itoa(page + 1)}, "sort": {"-downloads"}, "fields": {fields},
	}
	// una barra en el texto cambiaria la ruta
	if text = strings.TrimSpace(strings.NewReplacer("/", " ", `\`, " ").Replace(text)); text != "" {
		path = "/search/resources/" + url.PathEscape(text)
		query.Set("field", "name")
	}
	var found []Resource
	// sin resultados responde 404
	if err := c.get(path, query, &found); err != nil && err != httpx.ErrNotFound {
		return nil, false, err
	}
	for _, resource := range found {
		if resource.usable() {
			resource.Name, resource.Tag = html.UnescapeString(resource.Name), html.UnescapeString(resource.Tag)
			resources = append(resources, resource)
		}
	}
	return resources, len(found) == PageSize, nil
}

// Resource trae un plugin por su ID
func (c *Client) Resource(id int) (Resource, error) {
	var resource Resource
	err := c.get("/resources/"+strconv.Itoa(id), url.Values{"fields": {fields}}, &resource)
	resource.Name = html.UnescapeString(resource.Name)
	return resource, err
}

// Versions lista las versiones, de la mas nueva a la mas vieja
func (c *Client) Versions(id, page int) (versions []Version, more bool, err error) {
	query := url.Values{
		"size": {strconv.Itoa(PageSize)}, "page": {strconv.Itoa(page + 1)}, "sort": {"-releaseDate"}, "fields": {"id,name,releaseDate"},
	}
	err = c.get("/resources/"+strconv.Itoa(id)+"/versions", query, &versions)
	return versions, len(versions) == PageSize, err
}

// Fetch baja la ultima version. va directo a la copia de Spiget: el enlace de
// la API puede llevar a cualquier otro sitio
func (c *Client) Fetch(id int, destination string) error {
	return httpx.Download(c.CDN+strconv.Itoa(id)+".jar", destination)
}
