package modsites

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"
)

type Modrinth struct {
	API string
	// de donde se aceptan descargas e iconos
	CDN  string
	http *http.Client
}

func NewModrinth() *Modrinth {
	return &Modrinth{API: "https://api.modrinth.com/v2", CDN: "https://cdn.modrinth.com/data/", http: &http.Client{Timeout: 15 * time.Second}}
}

var modrinthID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (m *Modrinth) ValidID(id string) bool { return modrinthID.MatchString(id) }

func (m *Modrinth) get(path string, query url.Values, target any) error {
	return getJSON(m.http, m.API+path, query, http.Header{}, target)
}

func asJSON(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func modrinthPage(slug string) string {
	return "https://modrinth.com/mod/" + url.PathEscape(slug)
}

func (m *Modrinth) icon(address string) string {
	if !fromHosts(address, []string{m.CDN}) {
		return ""
	}
	return address
}

func (m *Modrinth) Search(text string, target Target, page int) ([]Project, bool, error) {
	loaders := make([]string, len(target.Loaders))
	for i, loader := range target.Loaders {
		loaders[i] = "categories:" + loader
	}
	query := url.Values{
		// los que solo sirven en el cliente no van
		"facets": {asJSON([][]string{{"project_type:mod"}, loaders, {"versions:" + target.MCVersion}, {"server_side!=unsupported"}})},
		"index":  {"downloads"}, "limit": {strconv.Itoa(PageSize)}, "offset": {strconv.Itoa(page * PageSize)},
	}
	if text != "" {
		query.Set("query", text)
		// por descargas saldrian antes los que solo la nombran en la descripcion
		query.Set("index", "relevance")
	}
	var found struct {
		Hits []struct {
			ID          string `json:"project_id"`
			Slug        string `json:"slug"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Author      string `json:"author"`
			Icon        string `json:"icon_url"`
			Downloads   int64  `json:"downloads"`
		} `json:"hits"`
		Total int `json:"total_hits"`
	}
	if err := m.get("/search", query, &found); err != nil {
		return nil, false, err
	}
	projects := make([]Project, len(found.Hits))
	for i, hit := range found.Hits {
		projects[i] = Project{
			ID: hit.ID, Slug: hit.Slug, Title: hit.Title, Description: hit.Description, Author: hit.Author,
			Icon: m.icon(hit.Icon), Page: modrinthPage(hit.Slug), Downloads: hit.Downloads,
		}
	}
	return projects, (page+1)*PageSize < found.Total, nil
}

func (m *Modrinth) Project(id string) (Project, error) {
	var project struct {
		ID    string `json:"id"`
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	if err := m.get("/project/"+url.PathEscape(id), nil, &project); err != nil {
		return Project{}, err
	}
	return Project{ID: project.ID, Slug: project.Slug, Title: project.Title, Page: modrinthPage(project.Slug)}, nil
}

type modrinthFile struct {
	URL     string `json:"url"`
	Name    string `json:"filename"`
	Primary bool   `json:"primary"`
	Size    int64  `json:"size"`
	Hashes  struct {
		SHA512 string `json:"sha512"`
	} `json:"hashes"`
}

type modrinthVersion struct {
	ID           string         `json:"id"`
	Project      string         `json:"project_id"`
	Name         string         `json:"version_number"`
	Type         string         `json:"version_type"`
	Date         time.Time      `json:"date_published"`
	GameVersions []string       `json:"game_versions"`
	Loaders      []string       `json:"loaders"`
	Files        []modrinthFile `json:"files"`
	Dependencies []struct {
		Project string `json:"project_id"`
		Version string `json:"version_id"`
		Type    string `json:"dependency_type"`
	} `json:"dependencies"`
}

func (v modrinthVersion) version(target Target) Version {
	version := Version{
		ID: v.ID, Name: v.Name, Date: v.Date,
		Compatible: slices.Contains(v.GameVersions, target.MCVersion) &&
			slices.ContainsFunc(v.Loaders, func(loader string) bool { return slices.Contains(target.Loaders, loader) }),
	}
	switch v.Type {
	case "beta":
		version.Channel = "Beta"
	case "alpha":
		version.Channel = "Alpha"
	}
	if len(v.Files) > 0 {
		// los demas son fuentes o documentacion
		file := v.Files[max(0, slices.IndexFunc(v.Files, func(file modrinthFile) bool {
			return file.Primary
		}))]
		version.File = File{Name: file.Name, URL: file.URL, Size: file.Size, algo: "sha512", hash: file.Hashes.SHA512}
	}
	for _, dependency := range v.Dependencies {
		if dependency.Type == "required" && dependency.Project != "" {
			version.Requires = append(version.Requires, dependency.Project)
		}
	}
	return version
}

func (m *Modrinth) Versions(project string, target Target, all bool, page int) ([]Version, bool, error) {
	query := url.Values{"loaders": {asJSON(target.Loaders)}, "include_changelog": {"false"}}
	if !all {
		query.Set("game_versions", asJSON([]string{target.MCVersion}))
	}
	// las manda todas de una vez
	var found []modrinthVersion
	if err := m.get("/project/"+url.PathEscape(project)+"/version", query, &found); err != nil {
		return nil, false, err
	}
	first := min(page*PageSize, len(found))
	last := min(first+PageSize, len(found))
	versions := make([]Version, 0, last-first)
	for _, version := range found[first:last] {
		versions = append(versions, version.version(target))
	}
	return versions, last < len(found), nil
}

func (m *Modrinth) Version(project, id string, target Target) (Version, error) {
	var found modrinthVersion
	err := m.get("/project/"+url.PathEscape(project)+"/version/"+url.PathEscape(id), nil, &found)
	return found.version(target), err
}

func (m *Modrinth) Fetch(file File, destination string) error {
	return fetch(file, []string{m.CDN}, destination)
}
