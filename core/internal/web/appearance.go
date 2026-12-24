package web

import (
	"maps"
	"net/http"
	"slices"

	"minecraft-manager/internal/i18n"
)

const codeAppearanceInvalid = "appearance.invalid"

// de sobra para los 20 temas propios que deja tener el panel
const maxAppearanceBytes = 128 << 10

// las mismas claves que usa el navegador. que significa cada una lo sabe solo el
// panel, que las revisa de nuevo al leerlas
var appearanceKeys = []string{
	"msm.theme", "msm.themeFavorites", "msm.themeEvery", "msm.customThemes",
	"msm.backdrop", "msm.backdropShade", "msm.font", "msm.consoleFont",
}

func (a *auth) appearance(username string) map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reload(false)
	if account := a.find(username); account != nil {
		return account.Appearance
	}
	return nil
}

func (a *auth) setAppearance(username string, values map[string]string) error {
	size := 0
	for key, value := range values {
		if !slices.Contains(appearanceKeys, key) {
			return i18n.NewError(codeAppearanceInvalid, nil)
		}
		size += len(value)
	}
	if size > maxAppearanceBytes {
		return i18n.NewError(codeAppearanceInvalid, nil)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if account := a.find(username); account != nil && maps.Equal(account.Appearance, values) {
		return nil
	}
	_, err := a.update(username, func(account *user) error {
		account.Appearance = values
		return nil
	})
	return err
}

// values es null si la cuenta todavia no guardo nada
func (s *Server) handleGetAppearance(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"values": s.auth.appearance(who(r).username)})
}

func (s *Server) handleSetAppearance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Values map[string]string `json:"values"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if body.Values == nil {
		body.Values = map[string]string{}
	}
	if err := s.auth.setAppearance(who(r).username, body.Values); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
