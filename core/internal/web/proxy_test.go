package web

import (
	"net/http"
	"testing"
)

func TestClientIPOnlyTrustsTheProxy(t *testing.T) {
	proxies, err := parseProxies("127.0.0.1, 10.0.0.0/8,::1")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, remote, want string
		forwarded          []string
		trusted            bool
	}{
		{"directo", "192.168.1.5:4000", "192.168.1.5", nil, true},
		{"inventado sin pasar por el proxy", "192.168.1.5:4000", "192.168.1.5", []string{"1.1.1.1"}, true},
		{"sin indicar el proxy", "127.0.0.1:4000", "127.0.0.1", []string{"1.1.1.1"}, false},
		{"por el proxy", "127.0.0.1:4000", "8.8.8.8", []string{"8.8.8.8"}, true},
		{"inventado a la izquierda", "127.0.0.1:4000", "8.8.8.8", []string{"1.1.1.1, 8.8.8.8"}, true},
		{"en dos encabezados", "127.0.0.1:4000", "8.8.8.8", []string{"1.1.1.1", "8.8.8.8"}, true},
		{"dos proxies", "127.0.0.1:4000", "8.8.8.8", []string{"8.8.8.8, 10.1.2.3"}, true},
		{"ipv6", "[::1]:4000", "2001:db8::1", []string{"2001:db8::1"}, true},
		{"ilegible", "127.0.0.1:4000", "127.0.0.1", []string{"8.8.8.8, basura"}, true},
		{"proxy que no lo manda", "127.0.0.1:4000", "127.0.0.1", nil, true},
	} {
		a := &auth{}
		if test.trusted {
			a.proxies = proxies
		}
		request := &http.Request{RemoteAddr: test.remote, Header: http.Header{forwardedFor: test.forwarded}}
		if got := a.clientIP(request); got != test.want {
			t.Errorf("%s: got %s, want %s", test.name, got, test.want)
		}
	}
	for _, wrong := range []string{"localhost", "10.0.0.0/99", "127.0.0.1;::1"} {
		if _, err := parseProxies(wrong); err == nil {
			t.Errorf("%s no deberia servir", wrong)
		}
	}
}

func TestStrangerBehindTheProxyDoesNotLockOthersOut(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	panel.auth.proxies, _ = parseProxies("127.0.0.1,::1")

	from := func(ip, password string) int {
		status, _ := c.another().doFrom(ip, "POST", "/api/login", map[string]any{"username": "admin", "password": password})
		return status
	}
	for range maxLoginFailures {
		from("8.8.8.8", "mala-mala")
	}
	if status := from("8.8.8.8", adminPassword); status != http.StatusTooManyRequests {
		t.Errorf("el que fallo: got %d", status)
	}
	if status := from("9.9.9.9", adminPassword); status != http.StatusOK {
		t.Errorf("otro visitante: got %d", status)
	}
}
