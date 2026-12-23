package web

import (
	"net/http"
	"strconv"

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
	s.writeDomainRecords(w, r, summary.Meta.Domain, summary.Port)
}

// newDomain lee el dominio y el puerto de una instancia que todavia no existe,
// la del asistente
func newDomain(r *http.Request) (name string, port int, err error) {
	if name, err = instance.CleanDomain(r.URL.Query().Get("domain")); err != nil {
		return "", 0, err
	}
	port, err = strconv.Atoi(r.URL.Query().Get("port"))
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, i18n.NewError("properties.port_invalid", i18n.Params{"port": r.URL.Query().Get("port")})
	}
	return name, port, nil
}

func (s *Server) handleNewDomainRecords(w http.ResponseWriter, r *http.Request) {
	name, port, err := newDomain(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.writeDomainRecords(w, r, name, port)
}

func (s *Server) handleCheckNewDomain(w http.ResponseWriter, r *http.Request) {
	name, port, err := newDomain(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.writeDomainCheck(w, r, name, port, false)
}

func (s *Server) writeDomainRecords(w http.ResponseWriter, r *http.Request, name string, port int) {
	publicIP, err := s.domains.PublicIP()
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeDomainFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"port": port, "records": domain.Records(name, port, publicIP)})
}

// handleCheckDomain revisa los registros y prueba entrar desde afuera
func (s *Server) handleCheckDomain(w http.ResponseWriter, r *http.Request) {
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	running := s.servers.Status(summary.Name).State == supervisor.StateRunning
	s.writeDomainCheck(w, r, summary.Meta.Domain, summary.Port, running)
}

func (s *Server) writeDomainCheck(w http.ResponseWriter, r *http.Request, name string, port int, running bool) {
	result, err := s.domains.Check(name, port, running)
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeDomainFailed, i18n.Params{"error": err}))
		return
	}
	writeJSON(w, http.StatusOK, result)
}
