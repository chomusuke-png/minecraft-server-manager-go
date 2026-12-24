package upnp

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
)

type fakeRouter struct {
	mu       sync.Mutex
	external string
	refuse   int
	// si solo rechaza las aperturas con vencimiento
	permanentOnly bool
	actions       []string
	lastAdd       string
}

const description = `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><serviceList><service><serviceType>urn:otro:service:Layer3Forwarding:1</serviceType><controlURL>/mal</controlURL></service></serviceList><deviceList><device><deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/control</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`

var actionName = regexp.MustCompile(`#(\w+)"`)

func (f *fakeRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		io.WriteString(w, description)
		return
	}
	if r.URL.Path != "/control" {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	action := actionName.FindStringSubmatch(r.Header.Get("SOAPAction"))[1]
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, action)
	refuse := 0
	if action == "AddPortMapping" {
		f.lastAdd = string(body)
		refuse = f.refuse
		if f.permanentOnly && !strings.Contains(f.lastAdd, "<NewLeaseDuration>0<") {
			refuse = onlyPermanent
		}
	}
	if refuse != 0 {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><s:Fault><detail><UPnPError><errorCode>%d</errorCode><errorDescription>No</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, refuse)
		return
	}
	fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:R xmlns:u="y"><NewExternalIPAddress>%s</NewExternalIPAddress></u:R></s:Body></s:Envelope>`, f.external)
}

func connect(t *testing.T, router *fakeRouter) *gateway {
	t.Helper()
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	found, err := describe(t.Context(), server.URL+"/desc.xml", net.ParseIP("127.0.0.1"), net.ParseIP("192.168.1.10"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestOpenAndClose(t *testing.T) {
	router := &fakeRouter{external: "200.1.2.3"}
	mapping, err := connect(t, router).open(25570, "UDP")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"<NewExternalPort>25570<", "<NewProtocol>UDP<", "<NewInternalPort>25570<", "<NewInternalClient>192.168.1.10<", "<NewLeaseDuration>3600<"} {
		if !strings.Contains(router.lastAdd, part) {
			t.Errorf("falta %s en %s", part, router.lastAdd)
		}
	}
	if mapping.Shared {
		t.Error("200.1.2.3 es publica")
	}
	mapping.Close()
	if got := router.actions[len(router.actions)-1]; got != "DeletePortMapping" {
		t.Errorf("got %s", got)
	}
}

func TestOldRouterOnlyAllowsPermanent(t *testing.T) {
	router := &fakeRouter{external: "100.70.1.2", permanentOnly: true}
	mapping, err := connect(t, router).open(25565, "TCP")
	if err != nil {
		t.Fatal(err)
	}
	defer mapping.Close()
	if !mapping.Shared {
		t.Error("100.70.1.2 es de CGNAT")
	}
}

func TestPortTakenByAnotherMachine(t *testing.T) {
	if _, err := connect(t, &fakeRouter{refuse: takenByOther}).open(25565, "TCP"); err == nil || !strings.Contains(err.Error(), "25565") {
		t.Errorf("got %v", err)
	}
}

func TestOnlyTalksToWhoAnswered(t *testing.T) {
	server := httptest.NewServer(&fakeRouter{})
	t.Cleanup(server.Close)
	if _, err := describe(t.Context(), server.URL+"/desc.xml", net.ParseIP("192.168.1.1"), net.ParseIP("192.168.1.10")); err == nil {
		t.Error("acepto una direccion de otro equipo")
	}
}

func TestSearch(t *testing.T) {
	server := httptest.NewServer(&fakeRouter{})
	t.Cleanup(server.Close)
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	previous := searchAddress
	searchAddress = conn.LocalAddr().String()
	t.Cleanup(func() { searchAddress = previous })
	go func() {
		buffer := make([]byte, 2048)
		for {
			_, from, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			conn.WriteTo([]byte("basura"), from)
			conn.WriteTo([]byte("HTTP/1.1 200 OK\r\nLOCATION: "+server.URL+"/desc.xml\r\nST: x\r\n\r\n"), from)
		}
	}()
	found := make(chan *gateway, 1)
	search(t.Context(), net.ParseIP("127.0.0.1"), found)
	select {
	case router := <-found:
		if router.local != "127.0.0.1" || !strings.HasSuffix(router.control, "/control") {
			t.Errorf("got %+v", router)
		}
	default:
		t.Error("no encontro el router")
	}
}
