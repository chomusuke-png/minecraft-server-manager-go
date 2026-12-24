// Package upnp le pide al router que abra un puerto, con el protocolo IGD
package upnp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
)

const (
	searchTime = 3 * time.Second
	callTime   = 8 * time.Second
	closeTime  = 4 * time.Second
	// si el programa se cierra de golpe, el router cierra el puerto solo
	lease = time.Hour
	// el router no acepta aperturas con vencimiento
	onlyPermanent = 725
	takenByOther  = 718
)

var searchAddress = "239.255.255.250:1900"

var searchTargets = []string{
	"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
	"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
	"urn:schemas-upnp-org:service:WANIPConnection:1",
}

type Mapping struct {
	// la IP que ve el router no es publica: hay otro router antes de internet
	Shared bool

	gateway  *gateway
	port     int
	protocol string
	stop     context.CancelFunc
	renewed  sync.WaitGroup
}

type gateway struct {
	control string
	service string
	local   string
	http    *http.Client
}

// protocol es TCP o UDP
func Open(port int, protocol string) (*Mapping, error) {
	found, err := find()
	if err != nil {
		return nil, err
	}
	return found.open(port, protocol)
}

func (g *gateway) open(port int, protocol string) (*Mapping, error) {
	ctx, cancel := context.WithCancel(context.Background())
	duration := lease
	err := g.add(ctx, port, protocol, duration)
	var refused *soapError
	if errors.As(err, &refused) && refused.code == onlyPermanent {
		duration = 0
		err = g.add(ctx, port, protocol, duration)
	}
	if err != nil {
		cancel()
		if errors.As(err, &refused) && refused.code == takenByOther {
			return nil, i18n.Errorf("el router ya usa el puerto %d para otro equipo", port)
		}
		return nil, err
	}

	mapping := &Mapping{gateway: g, port: port, protocol: protocol, stop: cancel}
	if ip, err := g.externalIP(ctx); err == nil {
		mapping.Shared = !isPublic(ip)
	}
	if duration > 0 {
		mapping.renewed.Go(func() {
			ticker := time.NewTicker(lease / 3)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					_ = g.add(ctx, port, protocol, duration)
				}
			}
		})
	}
	return mapping, nil
}

func (m *Mapping) Close() {
	m.stop()
	m.renewed.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), closeTime)
	defer cancel()
	_, _ = m.gateway.call(ctx, "DeletePortMapping", [][2]string{
		{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(m.port)}, {"NewProtocol", m.protocol},
	})
}

// la que reparten los proveedores con CGNAT no la cubre IsPrivate
var carrier = netip.MustParsePrefix("100.64.0.0/10")

func isPublic(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !carrier.Contains(ip)
}

func (g *gateway) add(ctx context.Context, port int, protocol string, duration time.Duration) error {
	number := strconv.Itoa(port)
	_, err := g.call(ctx, "AddPortMapping", [][2]string{
		{"NewRemoteHost", ""}, {"NewExternalPort", number}, {"NewProtocol", protocol},
		{"NewInternalPort", number}, {"NewInternalClient", g.local}, {"NewEnabled", "1"},
		{"NewPortMappingDescription", "Block Machine"}, {"NewLeaseDuration", strconv.Itoa(int(duration.Seconds()))},
	})
	return err
}

func (g *gateway) externalIP(ctx context.Context) (netip.Addr, error) {
	body, err := g.call(ctx, "GetExternalIPAddress", nil)
	if err != nil {
		return netip.Addr{}, err
	}
	return netip.ParseAddr(strings.TrimSpace(elementText(body, "NewExternalIPAddress")))
}

type soapError struct {
	code int
	text string
}

func (e *soapError) Error() string {
	return i18n.Errorf("el router respondió con el error %d %s", e.code, e.text).Error()
}

func (g *gateway) call(ctx context.Context, action string, args [][2]string) ([]byte, error) {
	var body bytes.Buffer
	fmt.Fprintf(&body, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%s xmlns:u="%s">`, action, g.service)
	for _, arg := range args {
		fmt.Fprintf(&body, "<%s>", arg[0])
		_ = xml.EscapeText(&body, []byte(arg[1]))
		fmt.Fprintf(&body, "</%s>", arg[0])
	}
	fmt.Fprintf(&body, "</u:%s></s:Body></s:Envelope>", action)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, g.control, &body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	request.Header.Set("SOAPAction", fmt.Sprintf(`"%s#%s"`, g.service, action))
	response, err := g.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		code, _ := strconv.Atoi(elementText(data, "errorCode"))
		if code == 0 {
			code = response.StatusCode
		}
		return nil, &soapError{code: code, text: elementText(data, "errorDescription")}
	}
	return data, nil
}

func elementText(data []byte, name string) string {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == name {
			var text string
			_ = decoder.DecodeElement(&text, &start)
			return text
		}
	}
}

func find() (*gateway, error) {
	ctx, cancel := context.WithTimeout(context.Background(), searchTime+callTime)
	defer cancel()

	found := make(chan *gateway, 1)
	var searches sync.WaitGroup
	// con varias placas de red, como las de una maquina virtual, el sistema
	// puede preguntar por la que no tiene router
	for _, local := range localAddresses() {
		searches.Go(func() { search(ctx, local, found) })
	}
	go func() {
		searches.Wait()
		close(found)
	}()
	if router := <-found; router != nil {
		return router, nil
	}
	return nil, i18n.Errorf("ningún router respondió: puede tener UPnP apagado")
}

func localAddresses() []net.IP {
	var found []net.IP
	interfaces, _ := net.Interfaces()
	for _, card := range interfaces {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagLoopback != 0 || card.Flags&net.FlagMulticast == 0 {
			continue
		}
		addresses, _ := card.Addrs()
		for _, address := range addresses {
			if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil && !network.IP.IsLinkLocalUnicast() {
				found = append(found, network.IP.To4())
			}
		}
	}
	return found
}

func search(ctx context.Context, local net.IP, found chan<- *gateway) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: local})
	if err != nil {
		return
	}
	defer conn.Close()
	target, err := net.ResolveUDPAddr("udp4", searchAddress)
	if err != nil {
		return
	}
	// por UDP se puede perder alguno
	for range 2 {
		for _, kind := range searchTargets {
			message := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + kind + "\r\n\r\n"
			_, _ = conn.WriteToUDP([]byte(message), target)
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(searchTime))
	seen := map[string]bool{}
	buffer := make([]byte, 4096)
	for ctx.Err() == nil {
		size, from, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		response, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(buffer[:size])), nil)
		if err != nil {
			continue
		}
		response.Body.Close()
		location := response.Header.Get("Location")
		if seen[location] {
			continue
		}
		seen[location] = true
		if router, err := describe(ctx, location, from.IP, local); err == nil {
			select {
			case found <- router:
			default:
			}
			return
		}
	}
}

type device struct {
	Services []struct {
		Type    string `xml:"serviceType"`
		Control string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []device `xml:"deviceList>device"`
}

func (d device) connection() (service, control string) {
	for _, offered := range d.Services {
		if strings.Contains(offered.Type, ":WANIPConnection:") || strings.Contains(offered.Type, ":WANPPPConnection:") {
			return offered.Type, offered.Control
		}
	}
	for _, inner := range d.Devices {
		if service, control = inner.connection(); service != "" {
			return service, control
		}
	}
	return "", ""
}

func describe(ctx context.Context, location string, router, local net.IP) (*gateway, error) {
	// cualquiera en la red puede contestar: solo se le habla a quien contesto,
	// para que no mande las peticiones a otro lado
	sameRouter := func(address *url.URL) bool {
		ip := net.ParseIP(address.Hostname())
		return address.Scheme == "http" && ip != nil && ip.Equal(router)
	}
	base, err := url.Parse(location)
	if err != nil || !sameRouter(base) {
		return nil, errors.New("location invalida")
	}
	client := &http.Client{
		Timeout: callTime,
		// el proxy del sistema no llega al router
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var description struct {
		Base   string `xml:"URLBase"`
		Device device `xml:"device"`
	}
	if err := xml.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&description); err != nil {
		return nil, err
	}
	service, control := description.Device.connection()
	if service == "" {
		return nil, errors.New("sin conexion WAN")
	}
	if declared, err := url.Parse(strings.TrimSpace(description.Base)); err == nil && description.Base != "" {
		base = declared
	}
	address, err := base.Parse(strings.TrimSpace(control))
	if err != nil || !sameRouter(address) {
		return nil, errors.New("controlURL invalida")
	}
	return &gateway{control: address.String(), service: service, local: local.String(), http: client}, nil
}
