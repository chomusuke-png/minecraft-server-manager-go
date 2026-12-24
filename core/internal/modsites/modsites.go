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

const PageSize = 20

const maxLatestPages = 5

// Loaders son los que puede cargar: Quilt tambien carga mods de Fabric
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
	External    bool
}

type Version struct {
	ID         string
	Name       string
	Date       time.Time
	Channel    string
	Compatible bool
	File       File
	Requires   []string
}

type File struct {
	Name string
	URL  string
	Page string
	Size int64
	algo string
	hash string
}

type Site interface {
	Search(text string, target Target, page int) (projects []Project, more bool, err error)
	Project(id string) (Project, error)
	Versions(project string, target Target, all bool, page int) (versions []Version, more bool, err error)
	Version(project, id string, target Target) (Version, error)
	Fetch(file File, destination string) error
	ValidID(id string) bool
}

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
