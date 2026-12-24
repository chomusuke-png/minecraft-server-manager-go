package web

import (
	"encoding/json"
	"maps"
	"net/http"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/integration/bluemap"
	"minecraft-manager/internal/integration/chunky"
	"minecraft-manager/internal/integration/luckperms"
	"minecraft-manager/internal/integration/spark"
)

const (
	codeIntegrationNotFound = "integration.not_found"
	codeIntegrationMissing  = "integration.missing"
)

// newIntegrations son las que trae el programa, en el orden del panel. para
// sumar una basta con agregarla aca: lo demas va en su carpeta
func newIntegrations() []integration.Integration {
	return []integration.Integration{chunky.New(), luckperms.New(), spark.New(), bluemap.New()}
}

// integrationErrors son los codigos de error de todas, como statusFor
var integrationErrors = func() map[string]int {
	all := map[string]int{}
	for _, item := range newIntegrations() {
		maps.Copy(all, item.Errors())
	}
	return all
}()

func (s *Server) findIntegration(id string) (integration.Integration, error) {
	for _, found := range s.integrations {
		if found.ID() == id {
			return found, nil
		}
	}
	return nil, i18n.NewError(codeIntegrationNotFound, nil)
}

// integrationJars dice que integracion usa cada .jar de una instancia
func (s *Server) integrationJars(dir string) map[string]string {
	jars := map[string]string{}
	for _, item := range s.integrations {
		if jar := item.Jar(dir); jar != "" {
			jars[jar] = item.ID()
		}
	}
	return jars
}

// handleListIntegrations dice cuales se pueden usar en una instancia, en el orden
// del panel. va aparte de los complementos porque pide otro permiso
func (s *Server) handleListIntegrations(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	ids := []string{}
	for _, item := range s.integrations {
		if integration.Available(item, summary.Dir) {
			ids = append(ids, item.ID())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"integrations": ids})
}

// integrationTarget busca la integracion y la instancia, y comprueba que se pueda
// usar ahi
func (s *Server) integrationTarget(r *http.Request) (integration.Integration, integration.Target, error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		return nil, integration.Target{}, err
	}
	found, err := s.findIntegration(r.PathValue("integration"))
	if err != nil {
		return nil, integration.Target{}, err
	}
	if !integration.Available(found, summary.Dir) {
		return nil, integration.Target{}, i18n.NewError(codeIntegrationMissing, nil)
	}
	return found, integration.Target{Name: summary.Name, Dir: summary.Dir, Servers: s.servers}, nil
}

func (s *Server) handleIntegrationState(w http.ResponseWriter, r *http.Request) {
	found, target, err := s.integrationTarget(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	state, err := found.State(target)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleIntegrationAction(w http.ResponseWriter, r *http.Request) {
	found, target, err := s.integrationTarget(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var input json.RawMessage
	if err := readOptionalJSON(w, r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	answer, err := found.Run(target, r.PathValue("action"), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// watchLine le pasa a cada integracion lo que escribe un servidor
func (s *Server) watchLine(name, line string) *integration.Alert {
	for _, item := range s.integrations {
		if alert := item.Watch(instance.Dir(name), line); alert != nil {
			return alert
		}
	}
	return nil
}
