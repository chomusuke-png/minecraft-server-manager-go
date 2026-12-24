package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/supervisor"
)

const codeDomainFailed = "domain.failed"

func domainInstance(r *http.Request) (instance.Summary, error) {
	summary, err := instance.Get(r.PathValue("name"))
	if err == nil && summary.OwnDomain() == "" {
		err = i18n.NewError("settings.domain_missing", nil)
	}
	if err == nil && summary.Port == 0 {
		summary.Port = properties.DefaultPort
	}
	return summary, err
}

func (s *Server) handleDomainRecords(w http.ResponseWriter, r *http.Request) {
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.writeDomainRecords(w, r, summary)
}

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
	publicIP, err := s.domains.PublicIP()
	if err != nil {
		writeError(w, r, domainError(err))
		return
	}
	writeJSON(w, http.StatusOK, domainView{Port: port, Records: domain.Records(name, port, publicIP), Automatic: s.cloudflare.Configured()})
}

func (s *Server) handleCheckNewDomain(w http.ResponseWriter, r *http.Request) {
	name, port, err := newDomain(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.writeDomainCheck(w, r, name, port, false)
}

type domainView struct {
	Port int `json:"port"`
	// vacia con ngrok hasta que arranca, porque la direccion cambia cada vez
	Records []domain.Record `json:"records"`
	// si el panel los puede crear, solo antes de que exista el servidor
	Automatic  bool            `json:"automatic,omitempty"`
	Cloudflare *cloudflareView `json:"cloudflare,omitempty"`
}

func domainError(err error) error {
	if _, translated := errors.AsType[*i18n.Error](err); translated {
		return err
	}
	return i18n.Wrap(err, codeDomainFailed, i18n.Params{"error": err})
}

func (s *Server) writeDomainRecords(w http.ResponseWriter, r *http.Request, summary instance.Summary) {
	ctx, cancel := context.WithTimeout(r.Context(), dnsTimeout)
	defer cancel()
	records, err := s.wantedRecords(ctx, summary, s.servers.Status(summary.Name))
	if known, ok := errors.AsType[*i18n.Error](err); ok && known.Code == codeDomainNotReady {
		records, err = []domain.Record{}, nil
	}
	if err != nil {
		writeError(w, r, domainError(err))
		return
	}
	view := domainView{Port: summary.Port, Records: records, Cloudflare: s.cloudflareView(ctx, summary, records, languageOf(r))}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleCheckDomain(w http.ResponseWriter, r *http.Request) {
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	status := s.servers.Status(summary.Name)
	running := status.State == supervisor.StateRunning
	if summary.Tunnel() != instance.DomainTunnel {
		records, err := s.wantedRecords(r.Context(), summary, status)
		if err != nil {
			writeError(w, r, domainError(err))
			return
		}
		writeJSON(w, http.StatusOK, s.domains.CheckTunnel(summary.Meta.Domain, records[0], running))
		return
	}
	s.writeDomainCheck(w, r, summary.Meta.Domain, summary.Port, running)
}

func (s *Server) writeDomainCheck(w http.ResponseWriter, r *http.Request, name string, port int, running bool) {
	result, err := s.domains.Check(name, port, running)
	if err != nil {
		writeError(w, r, domainError(err))
		return
	}
	writeJSON(w, http.StatusOK, result)
}
