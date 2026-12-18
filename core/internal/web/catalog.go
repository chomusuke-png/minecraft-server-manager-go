package web

import (
	"errors"
	"net/http"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/properties"
)

// loaderSupports es lo que acepta cada loader como clave, para que el panel lo
// traduzca: "plugins", "mods", "fabric_mods", "plugins_mods" o "none"
var loaderSupports = map[string]string{
	"paper":    "plugins",
	"fabric":   "mods",
	"quilt":    "fabric_mods",
	"forge":    "mods",
	"neoforge": "mods",
	"arclight": "plugins_mods",
	"vanilla":  "none",
}

func (s *Server) handleLoaders(w http.ResponseWriter, r *http.Request) {
	type loaderView struct {
		Type     string `json:"type"`
		Label    string `json:"label"`
		Supports string `json:"supports"`
	}
	views := make([]loaderView, 0, len(downloader.Loaders))
	for _, loader := range downloader.Loaders {
		views = append(views, loaderView{Type: loader.Type, Label: loader.Label, Supports: loaderSupports[loader.Type]})
	}
	writeJSON(w, http.StatusOK, views)
}

func knownLoader(loaderType string) error {
	if _, ok := downloader.LoaderLabel(loaderType); !ok {
		return i18n.NewError("loader.unknown", i18n.Params{"loader": loaderType})
	}
	return nil
}

func (s *Server) handleMCVersions(w http.ResponseWriter, r *http.Request) {
	loaderType := r.PathValue("loader")
	if err := knownLoader(loaderType); err != nil {
		writeError(w, r, err)
		return
	}
	list, err := s.ops.mcVersions(loaderType)
	if err != nil {
		label, _ := downloader.LoaderLabel(loaderType)
		writeError(w, r, i18n.Wrap(err, "mc_version.unavailable", i18n.Params{"loader": label, "error": err}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stable": orEmpty(list.Stable), "known": orEmpty(list.Known)})
}

func (s *Server) handleLoaderVersions(w http.ResponseWriter, r *http.Request) {
	loaderType, mcVersion := r.PathValue("loader"), r.PathValue("mc")
	if err := knownLoader(loaderType); err != nil {
		writeError(w, r, err)
		return
	}

	var list downloader.LoaderVersionList
	var err error
	if loaderType == "arclight" {
		list, err = s.ops.arclightVersions(mcVersion, r.URL.Query().Get("base"))
	} else {
		list, err = s.ops.loaderVersions(loaderType, mcVersion)
	}
	if err != nil {
		writeError(w, r, catalogError(err, loaderType, mcVersion))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"latest": list.Latest, "stable": list.Stable, "default": list.Default(), "known": orEmpty(list.Known),
	})
}

func (s *Server) handleArclightBases(w http.ResponseWriter, r *http.Request) {
	mcVersion := r.PathValue("mc")
	bases, err := s.ops.arclightBases(mcVersion)
	if err != nil {
		writeError(w, r, catalogError(err, "arclight", mcVersion))
		return
	}
	type baseView struct {
		Base  string `json:"base"`
		Label string `json:"label"`
	}
	views := make([]baseView, 0, len(bases))
	for _, base := range bases {
		label, _ := downloader.ArclightBaseLabel(base)
		views = append(views, baseView{Base: base, Label: label})
	}
	writeJSON(w, http.StatusOK, views)
}

// catalogError deja pasar los errores que ya son traducibles y envuelve los de
// las APIs de los loaders, que vienen como texto
func catalogError(err error, loaderType, mcVersion string) error {
	var translatable *i18n.Error
	if errors.As(err, &translatable) {
		return err
	}
	label, _ := downloader.LoaderLabel(loaderType)
	return i18n.Wrap(err, "loader_version.unavailable", i18n.Params{"loader": label, "mcVersion": mcVersion, "error": err})
}

func (s *Server) handleWorldTypes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, properties.WorldTypeKeys())
}

func orEmpty(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
