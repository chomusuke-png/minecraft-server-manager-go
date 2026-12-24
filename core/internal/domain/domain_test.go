package domain

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
)

type fakeDNS struct {
	addresses []string
	services  []*net.SRV
	err       error
}

func (f fakeDNS) failure() error {
	if f.err != nil {
		return f.err
	}
	return &net.DNSError{IsNotFound: true}
}

func (f fakeDNS) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	if len(f.addresses) == 0 {
		return nil, f.failure()
	}
	var found []netip.Addr
	for _, address := range f.addresses {
		// asi las devuelve Go a veces
		found = append(found, netip.AddrFrom16(netip.MustParseAddr(address).As16()))
	}
	return found, nil
}

func (f fakeDNS) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	if len(f.services) == 0 {
		return "", nil, f.failure()
	}
	return "", f.services, nil
}

func fakeInternet(t *testing.T, dns fakeDNS, status string) (*Client, *[]string) {
	t.Helper()
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch {
		case r.URL.Path == "/caido":
			w.WriteHeader(http.StatusBadGateway)
		case r.URL.Path == "/ip":
			w.Write([]byte("200.1.2.3\n"))
		case strings.HasPrefix(r.URL.Path, "/status/"):
			w.Write([]byte(status))
		}
	}))
	t.Cleanup(server.Close)
	client := New()
	client.IPServices, client.StatusAPI, client.Resolver = []string{server.URL + "/caido", server.URL + "/ip"}, server.URL+"/status/", dns
	return client, &asked
}

func TestRecords(t *testing.T) {
	ip := netip.MustParseAddr("200.1.2.3")
	if got := Records("mc.ejemplo.com", 25565, ip); len(got) != 1 || got[0] != (Record{Type: "A", Name: "mc.ejemplo.com", Value: "200.1.2.3"}) {
		t.Errorf("got %+v", got)
	}
	got := Records("mc.ejemplo.com", 25570, ip)
	if len(got) != 2 || got[1] != (Record{Type: "SRV", Name: "_minecraft._tcp.mc.ejemplo.com", Value: "mc.ejemplo.com", Weight: 5, Port: 25570}) {
		t.Errorf("got %+v", got)
	}
}

func TestCheck(t *testing.T) {
	service := func(port uint16) []*net.SRV { return []*net.SRV{{Target: "mc.ejemplo.com.", Port: port}} }
	const online, offline = `{"online": true}`, `{"online": false}`
	mine := []string{"200.1.2.3"}
	cases := map[string]struct {
		dns                     fakeDNS
		status                  string
		port                    int
		stopped                 bool
		address, service, reach State
	}{
		"todo bien":                      {fakeDNS{mine, service(25570), nil}, online, 25570, false, OK, OK, OK},
		"el puerto de siempre":           {fakeDNS{mine, nil, nil}, online, 25565, false, OK, OK, OK},
		"un SRV viejo estorba":           {fakeDNS{mine, service(25570), nil}, online, 25565, false, OK, Wrong, OK},
		"falta el SRV":                   {fakeDNS{mine, nil, nil}, online, 25570, false, OK, Missing, OK},
		"no hay registros":               {fakeDNS{}, online, 25570, false, Missing, Missing, Unknown},
		"otra IP":                        {fakeDNS{[]string{"200.9.9.9"}, service(25570), nil}, online, 25570, false, Wrong, OK, Unknown},
		"con el proxy de Cloudflare":     {fakeDNS{[]string{"104.21.5.6"}, service(25570), nil}, online, 25570, false, Proxied, OK, Unknown},
		"el puerto esta cerrado":         {fakeDNS{mine, service(25570), nil}, offline, 25570, false, OK, OK, Wrong},
		"el servidor esta detenido":      {fakeDNS{mine, service(25570), nil}, offline, 25570, true, OK, OK, Stopped},
		"el servicio responde otra cosa": {fakeDNS{mine, service(25570), nil}, `<html>`, 25570, false, OK, OK, Unknown},
		"el DNS no responde":             {fakeDNS{err: errors.New("timeout")}, online, 25565, false, Unknown, Unknown, Unknown},
	}
	for name, each := range cases {
		client, asked := fakeInternet(t, each.dns, each.status)
		got, err := client.Check("mc.ejemplo.com", each.port, !each.stopped)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Address.State != each.address || got.Service.State != each.service || got.Reach.State != each.reach || got.PublicIP != "200.1.2.3" {
			t.Errorf("%s: got %+v", name, got)
		}
		probed := strings.HasPrefix((*asked)[len(*asked)-1], "/status/")
		if want := each.address == OK && !each.stopped; probed != want {
			t.Errorf("%s: solo se prueba si puede andar: %v", name, *asked)
		}
	}
}

func TestPublicIPFails(t *testing.T) {
	client, _ := fakeInternet(t, fakeDNS{}, "")
	client.IPServices = client.IPServices[:1]
	if _, err := client.Check("mc.ejemplo.com", 25565, true); err == nil {
		t.Error("deberia fallar")
	}
}

func TestTunnel(t *testing.T) {
	ctx := context.Background()
	client, asked := fakeInternet(t, fakeDNS{services: []*net.SRV{{Target: "algo.gl.at.ply.gg.", Port: 32230}}}, `{"online": true}`)
	for address, want := range map[string]string{"algo.gl.joinmc.link": "algo.gl.at.ply.gg:32230", "0.tcp.ngrok.io:12345": "0.tcp.ngrok.io:12345"} {
		if host, port, err := client.Endpoint(ctx, address); err != nil || net.JoinHostPort(host, strconv.Itoa(port)) != want {
			t.Errorf("%s: got %s %d %v", address, host, port, err)
		}
	}
	wanted := Tunnel("mc.ejemplo.com", "algo.gl.at.ply.gg", 32230)
	if got := client.CheckTunnel("mc.ejemplo.com", wanted, true); got.Service.State != OK || got.Reach.State != OK {
		t.Errorf("got %+v", got)
	}
	// sin el puerto, para probar tambien que el SRV sirva
	if last := (*asked)[len(*asked)-1]; last != "/status/mc.ejemplo.com" {
		t.Errorf("got %s", last)
	}
	wanted.Value = "otro.ply.gg"
	if got := client.CheckTunnel("mc.ejemplo.com", wanted, true); got.Service.State != Wrong || got.Reach.State != Unknown {
		t.Errorf("got %+v", got)
	}

	client, _ = fakeInternet(t, fakeDNS{}, "")
	if host, port, err := client.Endpoint(ctx, "algo.ejemplo.com"); err != nil || host != "algo.ejemplo.com" || port != defaultPort {
		t.Errorf("got %s %d %v", host, port, err)
	}
	wanted.Port = defaultPort
	if got := client.CheckTunnel("mc.ejemplo.com", wanted, false); got.Service.State != Missing || got.Reach.State != Stopped {
		t.Errorf("got %+v", got)
	}
}
