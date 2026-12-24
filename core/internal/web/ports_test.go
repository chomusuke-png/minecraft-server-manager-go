package web

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
)

func TestPortUse(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	for name, port := range map[string]int{"mia": 25565, "otra": 25570} {
		c.do("POST", "/api/instances", map[string]any{"name": name})
		if err := os.WriteFile(filepath.Join(instance.Dir(name), "server.properties"), fmt.Appendf(nil, "server-port=%d\n", port), 0644); err != nil {
			t.Fatal(err)
		}
	}
	busy := map[int]bool{8080: true}
	panel.ops.portBusy = func(port int) bool { return busy[port] }
	ana := c.user("ana", map[string]any{"mia": c.role("Ajustes", permSettings)})

	check := func(client *client, path, usedBy, by string) {
		t.Helper()
		status, body := client.do("GET", path, nil)
		gotUse, _ := body["usedBy"].(string)
		gotBy, _ := body["instance"].(string)
		if status != http.StatusOK || gotUse != usedBy || gotBy != by {
			t.Errorf("%s: got %d %v", path, status, body)
		}
	}
	const mine = "/api/instances/mia/port?port="
	check(c, mine+"25565", "", "")
	check(c, mine+"25570", "instance", "otra")
	check(c, mine+"8080", "program", "")
	check(c, mine+"25571", "", "")
	// no puede saber que existe
	check(ana, mine+"25570", "instance", "")
	// la del asistente
	check(c, "/api/catalog/port?port=25565", "instance", "mia")
	check(c, "/api/catalog/port?port=25565&instance=mia", "", "")

	// detenida, si algo atiende en su puerto es otro programa. encendida, es ella
	busy[25565] = true
	check(c, mine+"25565", "program", "")
	fake.setState("mia", supervisor.StateRunning)
	check(c, mine+"25565", "", "")

	for _, port := range []string{"0", "65536", "x"} {
		if status, _ := c.do("GET", mine+port, nil); status != http.StatusBadRequest {
			t.Errorf("%s: got %d", port, status)
		}
	}

	tries := 0
	panel.ops.portBusy = func(int) bool { tries++; return tries < 3 }
	status, body := c.do("GET", "/api/instances/mia/port", nil)
	if port, _ := body["port"].(float64); status != http.StatusOK || port < randomPortFrom || port > randomPortTo || tries != 3 {
		t.Errorf("got %d %v en %d intentos", status, body, tries)
	}
}

func TestPortBusy(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if !portBusy(port) {
		t.Error("deberia estar ocupado")
	}
	listener.Close()
	if portBusy(port) {
		t.Error("deberia estar libre")
	}
}
