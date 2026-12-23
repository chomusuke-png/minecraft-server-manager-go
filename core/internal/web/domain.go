package web

import (
	"net/http"

	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/supervisor"
)

const codeDomainFailed = "domain.failed"

// domainInstance es la instancia, si usa un dominio propio
func domainInstance(r *http.Request) (instance.Summary, error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err == nil && (summary.Tunnel() != instance.DomainTunnel || summary.Meta.Domain == "") {
		err = i18n.NewError("settings.domain_missing", nil)
	}
	if err == nil && summary.Port == 0 {
		summary.Port = properties.DefaultPort
	}
	return summary, err
}

// handleDomainRecords dice que registros hay que crear en el DNS del dominio
func (s *Server) handleDomainRecords(w http.ResponseWriter, r *http.Request) {
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	publicIP, err := s.domains.PublicIP()
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeDomainFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"port": summary.Port, "records": domain.Records(summary.Meta.Domain, summary.Port, publicIP)})
}

// handleCheckDomain revisa los registros y prueba entrar desde afuera
func (s *Server) handleCheckDomain(w http.ResponseWriter, r *http.Request) {
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	running := s.servers.Status(summary.Name).State == supervisor.StateRunning
	result, err := s.domains.Check(summary.Meta.Domain, summary.Port, running)
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeDomainFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, result)
}
