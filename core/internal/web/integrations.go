package web

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/integration/bluemap"
	"minecraft-manager/internal/integration/chunky"
	"minecraft-manager/internal/integration/luckperms"
	"minecraft-manager/internal/integration/plasmovoice"
	"minecraft-manager/internal/integration/spark"
	"minecraft-manager/internal/integration/voicechat"
	"minecraft-manager/internal/supervisor"
)

const (
	codeIntegrationNotFound = "integration.not_found"
	codeIntegrationMissing  = "integration.missing"
	codeIntegrationOff      = "integration.off"
)

func newIntegrations() []integration.Integration {
	return []integration.Integration{chunky.New(), luckperms.New(), spark.New(), bluemap.New(), voicechat.New(), plasmovoice.New()}
}

var integrationErrors = func() map[string]int {
	all := map[string]int{}
	for _, item := range newIntegrations() {
		maps.Copy(all, item.Errors())
	}
	return all
}()

func (s *Server) integrationOn(id string) bool {
	return !slices.Contains(s.store.Get().DisabledIntegrations, id)
}

// ExtraPorts son los que piden las integraciones, para abrirlos en el router con
// el de Minecraft
func (s *Server) ExtraPorts(instanceDir string) []supervisor.Port {
	ports := []supervisor.Port{}
	for _, item := range s.activeIntegrations() {
		if found, ok := item.(integration.Ports); ok && integration.Available(item, instanceDir) {
			ports = append(ports, found.Ports(instanceDir)...)
		}
	}
	return ports
}

func (s *Server) activeIntegrations() []integration.Integration {
	var active []integration.Integration
	for _, item := range s.integrations {
		if s.integrationOn(item.ID()) {
			active = append(active, item)
		}
	}
	return active
}

type integrationSetting struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

func (s *Server) integrationSettings() []integrationSetting {
	settings := make([]integrationSetting, len(s.integrations))
	for i, item := range s.integrations {
		settings[i] = integrationSetting{ID: item.ID(), Enabled: s.integrationOn(item.ID())}
	}
	return settings
}

func (s *Server) checkIntegrations(ids []string) error {
	for _, id := range ids {
		if !slices.ContainsFunc(s.integrations, func(item integration.Integration) bool { return item.ID() == id }) {
			return i18n.NewError(codeIntegrationNotFound, nil)
		}
	}
	return nil
}

func (s *Server) findIntegration(id string) (integration.Integration, error) {
	for _, found := range s.integrations {
		if found.ID() != id {
			continue
		}
		if !s.integrationOn(id) {
			return nil, i18n.NewError(codeIntegrationOff, nil)
		}
		return found, nil
	}
	return nil, i18n.NewError(codeIntegrationNotFound, nil)
}

func (s *Server) integrationJars(dir string) map[string]string {
	jars := map[string]string{}
	for _, item := range s.activeIntegrations() {
		if jar := item.Jar(dir); jar != "" {
			jars[jar] = item.ID()
		}
	}
	return jars
}

// va aparte de los complementos porque pide otro permiso
func (s *Server) handleListIntegrations(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	ids := []string{}
	for _, item := range s.activeIntegrations() {
		if integration.Available(item, summary.Dir) {
			ids = append(ids, item.ID())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"integrations": ids})
}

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

func (s *Server) watchLine(name, line string) *integration.Alert {
	for _, item := range s.activeIntegrations() {
		if alert := item.Watch(instance.Dir(name), line); alert != nil {
			return alert
		}
	}
	return nil
}
