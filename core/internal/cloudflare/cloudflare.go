package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/i18n"
)

const (
	CodeFailed      = "cloudflare.failed"
	CodeBadToken    = "cloudflare.bad_token"
	CodeNoZones     = "cloudflare.no_zones"
	CodeZoneMissing = "cloudflare.zone_missing"
)

const (
	// el minimo que acepta Cloudflare en una cuenta gratis: la direccion puede
	// cambiar en cualquier momento
	recordTTL = 60
	// lo que acepta una cuenta gratis
	maxComment = 100
	pageSize   = 50
	maxPages   = 20
)

// se cambia al compilar para probar contra un servidor propio
var defaultAPI = "https://api.cloudflare.com/client/v4"

type Client struct {
	API   string
	token func() string
	http  *http.Client
}

func New(token func() string) *Client {
	return &Client{API: defaultAPI, token: token, http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) Configured() bool {
	return c.token() != ""
}

func (c *Client) WithToken(token string) *Client {
	other := *c
	other.token = func() string { return token }
	return &other
}

type Zone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type srvData struct {
	Priority int    `json:"priority"`
	Weight   int    `json:"weight"`
	Port     int    `json:"port"`
	Target   string `json:"target"`
}

type record struct {
	ID      string   `json:"id,omitempty"`
	Type    string   `json:"type"`
	Name    string   `json:"name"`
	Content string   `json:"content,omitempty"`
	Data    *srvData `json:"data,omitempty"`
	Proxied bool     `json:"proxied"`
	TTL     int      `json:"ttl"`
	Comment string   `json:"comment"`
}

type batch struct {
	Deletes []record `json:"deletes,omitempty"`
	Puts    []record `json:"puts,omitempty"`
	Posts   []record `json:"posts,omitempty"`
}

type State string

const (
	Current  State = "current"
	Missing  State = "missing"
	Outdated State = "outdated"
	// hay registros que no creo esta instancia: solo se tocan si alguien lo pide
	Conflict State = "conflict"
)

type Found struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Plan struct {
	State State
	// si algun registro ya lo creo esta instancia
	Owned bool
	Found []Found

	zone    string
	changes batch
}

func ownerComment(owner string) string {
	comment := []rune("Block Machine: " + owner)
	return string(comment[:min(len(comment), maxComment)])
}

func (c *Client) Zones(ctx context.Context) ([]Zone, error) {
	var zones []Zone
	for page := 1; page <= maxPages; page++ {
		var found []Zone
		query := url.Values{"per_page": {strconv.Itoa(pageSize)}, "page": {strconv.Itoa(page)}}
		if err := c.call(ctx, http.MethodGet, "/zones?"+query.Encode(), nil, &found); err != nil {
			return nil, err
		}
		zones = append(zones, found...)
		if len(found) < pageSize {
			break
		}
	}
	if len(zones) == 0 {
		return nil, i18n.NewError(CodeNoZones, nil)
	}
	return zones, nil
}

func (c *Client) zoneOf(ctx context.Context, name string) (string, error) {
	zones, err := c.Zones(ctx)
	if err != nil {
		return "", err
	}
	best := Zone{}
	for _, zone := range zones {
		if (name == zone.Name || strings.HasSuffix(name, "."+zone.Name)) && len(zone.Name) > len(best.Name) {
			best = zone
		}
	}
	if best.ID == "" {
		return "", i18n.NewError(CodeZoneMissing, i18n.Params{"domain": name})
	}
	return best.ID, nil
}

// Inspect compara lo que hay con lo que hace falta para entrar por name, sin
// cambiar nada. sin wanted, el plan es borrar lo que creo esta instancia
func (c *Client) Inspect(ctx context.Context, name, owner string, wanted []domain.Record) (Plan, error) {
	zone, err := c.zoneOf(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{State: Current, zone: zone}
	comment := ownerComment(owner)
	service := domain.ServicePrefix + name
	foreign, missing := false, false

	for _, host := range []string{name, service} {
		var existing []record
		query := url.Values{"name": {host}, "per_page": {"100"}}
		if err := c.call(ctx, http.MethodGet, "/zones/"+zone+"/dns_records?"+query.Encode(), nil, &existing); err != nil {
			return Plan{}, err
		}
		kinds := []string{"A", "CNAME"}
		if host == service {
			kinds = []string{"SRV", "CNAME"}
		}
		existing = slices.DeleteFunc(existing, func(r record) bool { return !slices.Contains(kinds, r.Type) })
		isOurs := func(r record) bool { return r.Comment == comment }
		// se reusa uno propio antes que uno ajeno
		slices.SortStableFunc(existing, func(a, b record) int {
			if isOurs(a) == isOurs(b) {
				return 0
			}
			if isOurs(a) {
				return -1
			}
			return 1
		})

		target := slices.IndexFunc(wanted, func(r domain.Record) bool { return r.Name == host })
		// con un tunel el juego solo mira el SRV: lo que haya en el nombre,
		// como una pagina web, no molesta
		blocking := target >= 0 || (host == service && len(wanted) > 0)
		placed := false
		for _, found := range existing {
			ours := isOurs(found)
			if ours {
				plan.Owned = true
			} else if blocking {
				foreign = true
				plan.Found = append(plan.Found, Found{Type: found.Type, Name: found.Name, Value: found.value()})
			} else {
				continue
			}
			if target >= 0 && !placed && found.Type == wanted[target].Type {
				placed = true
				if !ours || !found.matches(wanted[target]) {
					updated := newRecord(wanted[target], comment)
					updated.ID = found.ID
					plan.changes.Puts = append(plan.changes.Puts, updated)
				}
				continue
			}
			plan.changes.Deletes = append(plan.changes.Deletes, record{ID: found.ID})
		}
		if target >= 0 && !placed {
			missing = true
			plan.changes.Posts = append(plan.changes.Posts, newRecord(wanted[target], comment))
		}
	}

	switch {
	case foreign:
		plan.State = Conflict
	case missing && !plan.Owned:
		plan.State = Missing
	case len(plan.changes.Deletes)+len(plan.changes.Puts)+len(plan.changes.Posts) > 0:
		plan.State = Outdated
	}
	return plan, nil
}

// Apply manda todo junto: Cloudflare hace el grupo entero o nada
func (c *Client) Apply(ctx context.Context, plan Plan) error {
	if plan.State == Current {
		return nil
	}
	return c.call(ctx, http.MethodPost, "/zones/"+plan.zone+"/dns_records/batch", plan.changes, nil)
}

func newRecord(wanted domain.Record, comment string) record {
	created := record{Type: wanted.Type, Name: wanted.Name, TTL: recordTTL, Comment: comment}
	if wanted.Type == "SRV" {
		created.Data = &srvData{Priority: wanted.Priority, Weight: wanted.Weight, Port: wanted.Port, Target: wanted.Value}
	} else {
		created.Content = wanted.Value
	}
	return created
}

func (r record) matches(wanted domain.Record) bool {
	if r.Type == "SRV" {
		return r.Data != nil && r.Data.Port == wanted.Port && sameHost(r.Data.Target, wanted.Value)
	}
	return !r.Proxied && r.Content == wanted.Value
}

func (r record) value() string {
	if r.Type == "SRV" && r.Data != nil {
		return strings.TrimSuffix(r.Data.Target, ".") + ":" + strconv.Itoa(r.Data.Port)
	}
	return r.Content
}

func sameHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

func (c *Client) call(ctx context.Context, method, path string, body, result any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.API+path, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.token())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "minecraft-server-manager")
	response, err := c.http.Do(request)
	if err != nil {
		return failed(err)
	}
	defer response.Body.Close()

	var answer struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&answer)
	// un token mal escrito vuelve como 400, con el 6003
	badHeader := len(answer.Errors) > 0 && answer.Errors[0].Code == 6003
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden || badHeader:
		return i18n.NewError(CodeBadToken, nil)
	case decodeErr != nil:
		return failed(i18n.Errorf("la API respondió con estado %d", response.StatusCode))
	case !answer.Success:
		messages := make([]string, len(answer.Errors))
		for i, failure := range answer.Errors {
			messages[i] = failure.Message
		}
		if len(messages) == 0 {
			return failed(i18n.Errorf("la API respondió con estado %d", response.StatusCode))
		}
		return i18n.NewError(CodeFailed, i18n.Params{"error": strings.Join(messages, "; ")})
	case result == nil:
		return nil
	}
	if err := json.Unmarshal(answer.Result, result); err != nil {
		return failed(err)
	}
	return nil
}

func failed(err error) error {
	return i18n.Wrap(err, CodeFailed, i18n.Params{"error": err})
}
