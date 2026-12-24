package domain

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
)

const (
	defaultPort = 25565
	ipAge       = 5 * time.Minute
	timeout     = 15 * time.Second
)

type Record struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Priority int    `json:"priority,omitempty"`
	Weight   int    `json:"weight,omitempty"`
	Port     int    `json:"port,omitempty"`
}

const srvWeight = 5

const ServicePrefix = "_minecraft._tcp."

func Records(name string, port int, publicIP netip.Addr) []Record {
	records := []Record{{Type: "A", Name: name, Value: publicIP.String()}}
	if port != defaultPort {
		records = append(records, Record{Type: "SRV", Name: ServicePrefix + name, Value: name, Weight: srvWeight, Port: port})
	}
	return records
}

// Tunnel es el unico registro que hace falta sobre un tunel: la direccion y el
// puerto los pone el servicio
func Tunnel(name, host string, port int) Record {
	return Record{Type: "SRV", Name: ServicePrefix + name, Value: host, Weight: srvWeight, Port: port}
}

type State string

const (
	OK      State = "ok"
	Missing State = "missing"
	Wrong   State = "wrong"
	// apunta a Cloudflare, que no deja pasar Minecraft con su proxy encendido
	Proxied State = "proxied"
	Stopped State = "stopped"
	Unknown State = "unknown"
)

type Step struct {
	State State  `json:"state"`
	Found string `json:"found,omitempty"`
}

type Result struct {
	PublicIP string `json:"publicIP,omitempty"`
	Address  Step   `json:"address,omitzero"`
	Service  Step   `json:"service"`
	Reach    Step   `json:"reach"`
}

type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
}

type Client struct {
	IPServices []string
	StatusAPI  string
	Resolver   Resolver

	http *http.Client
	mu   sync.Mutex
	ip   netip.Addr
	ipAt time.Time
}

func New() *Client {
	return &Client{
		IPServices: []string{"https://api.ipify.org", "https://checkip.amazonaws.com"},
		StatusAPI:  "https://api.mcstatus.io/v2/status/java/",
		Resolver:   publicResolver(),
		http:       &http.Client{Timeout: timeout},
	}
}

// publicResolver pregunta directo a un DNS publico: el del equipo o el router
// pueden tener guardada una respuesta vieja
func publicResolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		var dialer net.Dialer
		for _, server := range []string{"1.1.1.1:53", "8.8.8.8:53"} {
			if conn, err := dialer.DialContext(ctx, network, server); err == nil {
				return conn, nil
			}
		}
		return dialer.DialContext(ctx, network, address)
	}}
}

func (c *Client) get(address string, limit int64) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "minecraft-server-manager")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, i18n.Errorf("la API respondió con estado %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, limit))
}

func (c *Client) PublicIP() (netip.Addr, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ip.IsValid() && time.Since(c.ipAt) < ipAge {
		return c.ip, nil
	}
	var failures []error
	for _, service := range c.IPServices {
		data, err := c.get(service, 64)
		if err == nil {
			var ip netip.Addr
			if ip, err = netip.ParseAddr(strings.TrimSpace(string(data))); err == nil && ip.Is4() {
				c.ip, c.ipAt = ip, time.Now()
				return ip, nil
			}
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return netip.Addr{}, errors.Join(append(failures, i18n.Errorf("no se pudo saber la IP pública"))...)
}

func (c *Client) Check(name string, port int, running bool) (Result, error) {
	publicIP, err := c.PublicIP()
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	result := Result{PublicIP: publicIP.String()}
	var checks sync.WaitGroup
	checks.Go(func() { result.Address = c.checkAddress(ctx, name, publicIP) })
	checks.Go(func() { result.Service = c.checkService(ctx, name, port) })
	checks.Wait()

	switch {
	case !running:
		result.Reach.State = Stopped
	case result.Address.State != OK:
		result.Reach.State = Unknown
	default:
		result.Reach = c.checkReach(name + ":" + strconv.Itoa(port))
	}
	return result, nil
}

// Endpoint dice a donde lleva la direccion de un tunel. la de Playit viene sin
// puerto y es a su vez un SRV: uno no puede apuntar a otro, asi que se copia su
// destino
func (c *Client) Endpoint(ctx context.Context, address string) (host string, port int, err error) {
	if host, text, err := net.SplitHostPort(address); err == nil {
		port, err := strconv.Atoi(text)
		return host, port, err
	}
	_, found, err := c.Resolver.LookupSRV(ctx, "minecraft", "tcp", address)
	if len(found) == 0 {
		if missingOr(err) == Missing {
			return address, defaultPort, nil
		}
		return "", 0, err
	}
	return strings.TrimSuffix(found[0].Target, "."), int(found[0].Port), nil
}

func (c *Client) CheckTunnel(name string, wanted Record, running bool) Result {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	result := Result{Service: c.checkService(ctx, name, wanted.Port)}
	if found := result.Service.Found; result.Service.State == OK && found == "" {
		result.Service.State = Missing
	} else if result.Service.State == OK && !strings.EqualFold(found, wanted.Value+":"+strconv.Itoa(wanted.Port)) {
		result.Service.State = Wrong
	}
	switch {
	case !running:
		result.Reach.State = Stopped
	case result.Service.State != OK:
		result.Reach.State = Unknown
	default:
		result.Reach = c.checkReach(name)
	}
	return result
}

func (c *Client) checkAddress(ctx context.Context, name string, publicIP netip.Addr) Step {
	found, err := c.Resolver.LookupNetIP(ctx, "ip4", name)
	if len(found) == 0 {
		return Step{State: missingOr(err)}
	}
	texts := make([]string, len(found))
	for i, ip := range found {
		found[i] = ip.Unmap()
		texts[i] = found[i].String()
	}
	step := Step{State: Wrong, Found: strings.Join(texts, ", ")}
	switch {
	case slices.Contains(found, publicIP):
		step.State = OK
	case slices.ContainsFunc(found, isCloudflare):
		step.State = Proxied
	}
	return step
}

func (c *Client) checkService(ctx context.Context, name string, port int) Step {
	_, found, err := c.Resolver.LookupSRV(ctx, "minecraft", "tcp", name)
	if len(found) == 0 {
		state := missingOr(err)
		if state == Missing && port == defaultPort {
			state = OK
		}
		return Step{State: state}
	}
	// el juego usa el de menor prioridad, que viene primero. uno viejo manda a
	// otro puerto aunque el servidor use el de siempre
	first := found[0]
	step := Step{State: Wrong, Found: strings.TrimSuffix(first.Target, ".") + ":" + strconv.Itoa(int(first.Port))}
	if int(first.Port) == port {
		step.State = OK
	}
	return step
}

func missingOr(err error) State {
	var dnsErr *net.DNSError
	if err == nil || errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return Missing
	}
	return Unknown
}

func (c *Client) checkReach(address string) Step {
	data, err := c.get(c.StatusAPI+url.PathEscape(address), 1<<20)
	if err != nil {
		return Step{State: Unknown}
	}
	var status struct {
		Online *bool `json:"online"`
	}
	if err := json.Unmarshal(data, &status); err != nil || status.Online == nil {
		return Step{State: Unknown}
	}
	if *status.Online {
		return Step{State: OK}
	}
	return Step{State: Wrong}
}

// las redes que publica Cloudflare en https://www.cloudflare.com/ips-v4
var cloudflare = func() []netip.Prefix {
	var networks []netip.Prefix
	for _, network := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
		"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
		"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	} {
		networks = append(networks, netip.MustParsePrefix(network))
	}
	return networks
}()

func isCloudflare(ip netip.Addr) bool {
	return slices.ContainsFunc(cloudflare, func(network netip.Prefix) bool { return network.Contains(ip) })
}
