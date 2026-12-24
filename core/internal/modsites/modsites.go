// Package modsites busca y descarga mods de Modrinth y CurseForge
package modsites

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
)

// PageSize es cuantos resultados trae cada busqueda, y cuantas versiones cada
// pagina
const PageSize = 20

// hasta donde se busca una version estable
const maxLatestPages = 5

// Target es el servidor para el que se busca. Loaders son los que puede cargar:
// Quilt tambien carga mods de Fabric
type Target struct {
	MCVersion string
	Loaders   []string
}

type Project struct {
	ID          string
	Slug        string
	Title       string
	Description string
	Author      string
	Icon        string
	Page        string
	Downloads   int64
	// el autor no deja que otros programas lo bajen
	External bool
}

type Version struct {
	ID   string
	Name string
	Date time.Time
	// "Beta" o "Alpha". vacio en las estables
	Channel    string
	Compatible bool
	File       File
	// los proyectos sin los que no carga
	Requires []string
}

// File es el .jar de una version. URL esta vacia si solo se puede bajar con el
// navegador, desde Page
type File struct {
	Name string
	URL  string
	Page string
	Size int64
	algo string
	hash string
}

// Site es un sitio de donde sacar mods
type Site interface {
	// Search busca los que funcionan en target. sin texto, del mas descargado al
	// menos
	Search(text string, target Target, page int) (projects []Project, more bool, err error)
	Project(id string) (Project, error)
	// Versions va de la mas nueva a la mas vieja. con all van tambien las de otras
	// versiones de Minecraft
	Versions(project string, target Target, all bool, page int) (versions []Version, more bool, err error)
	Version(project, id string, target Target) (Version, error)
	Fetch(file File, destination string) error
	// ValidID dice si puede ser el ID de un proyecto o de una version
	ValidID(id string) bool
}

// Latest elige la version que conviene: la estable mas nueva, o la mas nueva si
// ninguna es estable. ok es falso si no hay ninguna
func Latest(site Site, project string, target Target) (version Version, ok bool, err error) {
	more := true
	for page := 0; more && page < maxLatestPages; page++ {
		var versions []Version
		if versions, more, err = site.Versions(project, target, false, page); err != nil {
			return Version{}, false, err
		}
		for _, candidate := range versions {
			if candidate.Channel == "" {
				return candidate, true, nil
			}
			if !ok {
				version, ok = candidate, true
			}
		}
	}
	return version, ok, nil
}

// errForbidden es un 403: en CurseForge, que la clave no sirve
var errForbidden = i18n.Static("la API respondió con estado 403")

func getJSON(client *http.Client, address string, query url.Values, header http.Header, target any) error {
	request, err := http.NewRequest(http.MethodGet, address+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	request.Header = header.Clone()
	request.Header.Set("User-Agent", "minecraft-server-manager")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(response.Body).Decode(target)
	case http.StatusNotFound:
		return httpx.ErrNotFound
	case http.StatusForbidden:
		return errForbidden
	}
	return i18n.Errorf("la API respondió con estado %d", response.StatusCode)
}

// fetch baja un archivo solo de los servidores del sitio, y comprueba que sea
// el que publico
func fetch(file File, hosts []string, destination string) error {
	if file.hash == "" || !fromHosts(file.URL, hosts) {
		return i18n.Errorf("el sitio devolvió una descarga que no se puede verificar: %s", file.URL)
	}
	return httpx.DownloadVerified(file.URL, destination, file.algo, file.hash)
}

func fromHosts(address string, hosts []string) bool {
	for _, host := range hosts {
		if strings.HasPrefix(address, host) {
			return true
		}
	}
	return false
}
