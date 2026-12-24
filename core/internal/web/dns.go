package web

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/cloudflare"
	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/supervisor"
)

const (
	codeDomainConflict     = "domain.conflict"
	codeDomainNotReady     = "domain.not_ready"
	codeDomainUpdated      = "domain.updated"
	codeDomainUpdateFailed = "domain.update_failed"
	codeCloudflareMissing  = "cloudflare.token_missing"
)

const (
	dnsTick = 3 * time.Second
	// cada cuanto se mira si cambio la IP
	dnsEvery   = 5 * time.Minute
	dnsRetry   = time.Minute
	dnsTimeout = 30 * time.Second
)

type dnsState struct {
	basis   string
	records []domain.Record
	// si el dominio ya lleva a este servidor
	ready  bool
	failed string
	next   time.Time
}

// dnsKeeper mantiene en Cloudflare los registros de los servidores encendidos
type dnsKeeper struct {
	s *Server
	// uno a la vez: el boton y la revision podrian crear dos veces lo mismo
	changing sync.Mutex

	mu     sync.Mutex
	states map[string]dnsState
}

func (s *Server) cloudflareToken() string {
	return s.store.Get().CloudflareToken
}

func (s *Server) RunDNS(ctx context.Context) {
	ticker := time.NewTicker(dnsTick)
	defer ticker.Stop()
	for {
		s.dns.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (k *dnsKeeper) ready(name string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.states[name].ready
}

func (k *dnsKeeper) state(name string) dnsState {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.states[name]
}

func (k *dnsKeeper) save(name string, state dnsState) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.states[name] = state
}

func (k *dnsKeeper) tick(ctx context.Context, now time.Time) {
	on := map[string]supervisor.Status{}
	if k.s.cloudflare.Configured() {
		for _, status := range k.s.servers.Statuses() {
			if isActive(status.State) && status.State != supervisor.StateStopping {
				on[status.Name] = status
			}
		}
	}
	k.mu.Lock()
	maps.DeleteFunc(k.states, func(name string, _ dnsState) bool { _, active := on[name]; return !active })
	k.mu.Unlock()

	for name, status := range on {
		if ctx.Err() != nil {
			return
		}
		summary, err := instance.Get(name)
		if err != nil || summary.OwnDomain() == "" {
			continue
		}
		if summary.Tunnel() == "ngrok" && status.Tunnel.Address == "" {
			continue
		}
		k.refresh(ctx, summary, status, now)
	}
}

func (k *dnsKeeper) refresh(ctx context.Context, summary instance.Summary, status supervisor.Status, now time.Time) {
	last := k.state(summary.Name)
	basis := strings.Join([]string{summary.Tunnel(), summary.Meta.Domain, summary.Meta.TunnelAddress, status.Tunnel.Address, k.s.cloudflareToken()}, "|")
	if last.basis == basis && now.Before(last.next) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()

	next := dnsState{basis: basis, next: now.Add(dnsEvery)}
	fail := func(err error) {
		next.failed, next.next = err.Error(), now.Add(dnsRetry)
		// el error se repite en cada intento: se anota una vez
		if last.failed != next.failed {
			k.s.servers.Note(summary.Name, codeDomainUpdateFailed, i18n.Params{"domain": summary.Meta.Domain, "error": err})
		}
		k.save(summary.Name, next)
	}

	records, err := k.s.wantedRecords(ctx, summary, status)
	if err != nil {
		fail(err)
		return
	}
	if last.ready && last.basis == basis && slices.Equal(last.records, records) {
		last.next = next.next
		k.save(summary.Name, last)
		return
	}

	k.changing.Lock()
	defer k.changing.Unlock()
	plan, err := k.s.cloudflare.Inspect(ctx, summary.Meta.Domain, summary.Name, records)
	if err != nil {
		fail(err)
		return
	}
	if summary.Tunnel() == instance.DomainTunnel && !plan.Owned && plan.State != cloudflare.Current {
		// quien los creo a mano los sigue llevando a mano
		k.save(summary.Name, next)
		return
	}
	if plan.State == cloudflare.Conflict {
		fail(i18n.NewError(codeDomainConflict, i18n.Params{"domain": summary.Meta.Domain}))
		return
	}
	if plan.State != cloudflare.Current {
		if err := k.s.cloudflare.Apply(ctx, plan); err != nil {
			fail(err)
			return
		}
		k.s.servers.Note(summary.Name, codeDomainUpdated, i18n.Params{"domain": summary.Meta.Domain})
	}
	next.ready, next.records = true, records
	k.save(summary.Name, next)
}

func (s *Server) wantedRecords(ctx context.Context, summary instance.Summary, status supervisor.Status) ([]domain.Record, error) {
	name := summary.Meta.Domain
	if summary.Tunnel() == instance.DomainTunnel {
		publicIP, err := s.domains.PublicIP()
		if err != nil {
			return nil, err
		}
		port := summary.Port
		if port == 0 {
			port = properties.DefaultPort
		}
		return domain.Records(name, port, publicIP), nil
	}
	address := summary.Meta.TunnelAddress
	if summary.Tunnel() == "ngrok" {
		if address = strings.TrimPrefix(status.Tunnel.Address, "tcp://"); address == "" {
			return nil, i18n.NewError(codeDomainNotReady, nil)
		}
	}
	host, port, err := s.domains.Endpoint(ctx, address)
	if err != nil {
		return nil, err
	}
	return []domain.Record{domain.Tunnel(name, host, port)}, nil
}

// forget quita los registros de un servidor que deja de usar ese dominio. si no
// se puede, quedan de mas: no es motivo para frenar el cambio
func (k *dnsKeeper) forget(summary instance.Summary) {
	if summary.Meta == nil || summary.OwnDomain() == "" || !k.s.cloudflare.Configured() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dnsTimeout)
	defer cancel()
	k.changing.Lock()
	defer k.changing.Unlock()
	plan, err := k.s.cloudflare.Inspect(ctx, summary.Meta.Domain, summary.Name, nil)
	if err == nil {
		err = k.s.cloudflare.Apply(ctx, plan)
	}
	if err != nil {
		logx.Warn("No se pudieron quitar los registros DNS de %s: %v", summary.Meta.Domain, err)
	}
}

type cloudflareView struct {
	State cloudflare.State   `json:"state,omitempty"`
	Found []cloudflare.Found `json:"found,omitempty"`
	Error string             `json:"error,omitempty"`
}

func (s *Server) cloudflareView(ctx context.Context, summary instance.Summary, records []domain.Record, language string) *cloudflareView {
	if !s.cloudflare.Configured() {
		return nil
	}
	if len(records) == 0 {
		return &cloudflareView{}
	}
	plan, err := s.cloudflare.Inspect(ctx, summary.Meta.Domain, summary.Name, records)
	if err != nil {
		_, body := toAPIError(err, language)
		return &cloudflareView{Error: body.Message}
	}
	return &cloudflareView{State: plan.State, Found: plan.Found}
}

func (s *Server) handleApplyDomain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Replace bool `json:"replace"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := domainInstance(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if !s.cloudflare.Configured() {
		writeError(w, r, i18n.NewError(codeCloudflareMissing, nil))
		return
	}
	// con el permiso de un servidor no se pisa lo demas que tenga el dominio
	if body.Replace && !who(r).admin {
		writeError(w, r, i18n.NewError(codeForbidden, nil))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dnsTimeout)
	defer cancel()
	records, err := s.wantedRecords(ctx, summary, s.servers.Status(summary.Name))
	if err != nil {
		writeError(w, r, domainError(err))
		return
	}
	if err := s.dns.apply(ctx, summary, records, body.Replace); err != nil {
		writeError(w, r, domainError(err))
		return
	}
	s.writeDomainRecords(w, r, summary)
}

func (k *dnsKeeper) apply(ctx context.Context, summary instance.Summary, records []domain.Record, replace bool) error {
	k.changing.Lock()
	defer k.changing.Unlock()
	plan, err := k.s.cloudflare.Inspect(ctx, summary.Meta.Domain, summary.Name, records)
	if err != nil {
		return err
	}
	if plan.State == cloudflare.Conflict && !replace {
		return i18n.NewError(codeDomainConflict, i18n.Params{"domain": summary.Meta.Domain})
	}
	if err := k.s.cloudflare.Apply(ctx, plan); err != nil {
		return err
	}
	k.mu.Lock()
	delete(k.states, summary.Name)
	k.mu.Unlock()
	return nil
}

func (s *Server) handleCloudflareZones(w http.ResponseWriter, r *http.Request) {
	if !s.cloudflare.Configured() {
		writeError(w, r, i18n.NewError(codeCloudflareMissing, nil))
		return
	}
	zones, err := s.cloudflare.Zones(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	names := make([]string, len(zones))
	for i, zone := range zones {
		names[i] = zone.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{"zones": names})
}
