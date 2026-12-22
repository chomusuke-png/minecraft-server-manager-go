// Package hangar busca y descarga plugins de Hangar, el repositorio de PaperMC
package hangar

import (
	"encoding/json"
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
	defaultAPI = "https://hangar.papermc.io/api/v1"
	defaultCDN = "https://hangarcdn.papermc.io/"
	platform   = "PAPER"
	// PageSize es cuantos resultados trae cada busqueda
	PageSize = 20
)

type Client struct {
	API string
	// de donde se aceptan descargas e iconos
	CDN  string
	http *http.Client
}

func New() *Client {
	return &Client{API: defaultAPI, CDN: defaultCDN, http: &http.Client{Timeout: 15 * time.Second}}
}

type Project struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Avatar      string `json:"avatarUrl"`
	Namespace   struct {
		Owner string `json:"owner"`
		Slug  string `json:"slug"`
	} `json:"namespace"`
	Stats struct {
		Downloads int64 `json:"downloads"`
	} `json:"stats"`
}

// Page es la pagina del proyecto para abrir en el navegador
func (p Project) Page() string {
	return "https://hangar.papermc.io/" + url.PathEscape(p.Namespace.Owner) + "/" + url.PathEscape(p.Namespace.Slug)
}

type pagination struct {
	Count int `json:"count"`
}

type Results struct {
	Projects   []Project  `json:"result"`
	Pagination pagination `json:"pagination"`
}

// Dependency es otro plugin. ProjectID es 0 si no esta en Hangar
type Dependency struct {
	Name      string `json:"name"`
	ProjectID int    `json:"projectId"`
	Required  bool   `json:"required"`
}

// Download es el archivo de una version. URL esta vacia si se baja desde otro
// sitio
type Download struct {
	File struct {
		Name   string `json:"name"`
		Size   int64  `json:"sizeBytes"`
		SHA256 string `json:"sha256Hash"`
	} `json:"fileInfo"`
	URL string `json:"downloadUrl"`
}

type Version struct {
	Name    string `json:"name"`
	Channel struct {
		Flags []string `json:"flags"`
	} `json:"channel"`
	Downloads          map[string]Download     `json:"downloads"`
	PluginDependencies map[string][]Dependency `json:"pluginDependencies"`
}

func (v Version) Download() Download {
	return v.Downloads[platform]
}

func (v Version) Dependencies() []Dependency {
	return v.PluginDependencies[platform]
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

// Search busca plugins para una version de Minecraft, del mas descargado al
// menos
func (c *Client) Search(text, mcVersion string, offset int) (Results, error) {
	query := url.Values{
		"platform": {platform}, "version": {mcVersion}, "sort": {"-downloads"},
		"limit": {strconv.Itoa(PageSize)}, "offset": {strconv.Itoa(offset)},
	}
	if text != "" {
		query.Set("query", text)
	}
	var results Results
	return results, c.get("/projects", query, &results)
}

// Project trae un proyecto por su ID
func (c *Client) Project(id int) (Project, error) {
	var project Project
	return project, c.get("/projects/"+strconv.Itoa(id), nil, &project)
}

// Latest elige la version de un proyecto para una version de Minecraft: la
// estable mas nueva, o la mas nueva que haya si ninguna es estable. ok es falso
// si no hay ninguna
func (c *Client) Latest(id int, mcVersion string) (version Version, ok bool, err error) {
	// todo proyecto tiene el canal Release. se pide aparte porque algunos
	// publican tantas pruebas que tapan las estables
	for _, channel := range []string{"Release", ""} {
		query := url.Values{"platform": {platform}, "platformVersion": {mcVersion}, "limit": {"25"}}
		if channel != "" {
			query.Set("channel", channel)
		}
		var found struct {
			Versions []Version `json:"result"`
		}
		if err := c.get("/projects/"+strconv.Itoa(id)+"/versions", query, &found); err != nil {
			return Version{}, false, err
		}
		if len(found.Versions) == 0 {
			continue
		}
		stable := slices.IndexFunc(found.Versions, func(v Version) bool { return !slices.Contains(v.Channel.Flags, "UNSTABLE") })
		return found.Versions[max(0, stable)], true, nil
	}
	return Version{}, false, nil
}

// Fetch baja un archivo y comprueba que sea el que publico Hangar
func (c *Client) Fetch(download Download, destination string) error {
	if !strings.HasPrefix(download.URL, c.CDN) || download.File.SHA256 == "" {
		return i18n.Errorf("Hangar devolvió una descarga que no se puede verificar: %s", download.URL)
	}
	return httpx.DownloadVerified(download.URL, destination, "sha256", download.File.SHA256)
}
