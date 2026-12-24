package voice

import (
	"strings"
	"testing"
)

const plasmoToml = "server_id = \"x\"\r\n[host]\r\n# IP\r\nip = \"0.0.0.0\"\r\n# UDP\r\nport = 0\r\n\r\n#[host.public]\r\n#ip = \"127.0.0.1\"\r\n#port = 0\r\n\r\n[voice]\r\nclient_mod_required = false\r\n\r\n[voice.proximity]\r\ndistances = [\r\n  8,\r\n  16,\r\n]\r\ndefault_distance = 16\r\n\r\n[voice.opus]\r\nmode = \"VOIP\"\r\n"

func TestSetTOMLKeepsTheRest(t *testing.T) {
	content := plasmoToml
	for _, change := range [][3]string{
		{"host", "port", "25999"}, {"host.public", "ip", `"voz.ejemplo.com"`}, {"host.public", "port", "40000"},
		{"voice", "client_mod_required", "true"}, {"voice.proximity", "distances", "[8, 32]"}, {"voice.proximity", "default_distance", "32"},
	} {
		content = SetTOML(content, change[0], change[1], change[2])
	}
	config, err := ReadPlasmo(content)
	if err != nil {
		t.Fatalf("%v\n%s", err, content)
	}
	if config.Host.Port != 25999 || config.Host.Public.IP != "voz.ejemplo.com" || config.Host.Public.Port != 40000 ||
		!config.Voice.Required || len(config.Voice.Proximity.Distances) != 2 || config.Voice.Proximity.Default != 32 {
		t.Errorf("got %+v\n%s", config, content)
	}
	for _, kept := range []string{"# UDP\r\n", "server_id = \"x\"", "#[host.public]", "mode = \"VOIP\""} {
		if !strings.Contains(content, kept) {
			t.Errorf("se perdio %q", kept)
		}
	}
	if again := SetTOML(content, "host.public", "port", "40000"); again != content {
		t.Errorf("cambio sin cambios:\n%s", again)
	}
}

func TestPorts(t *testing.T) {
	for config, want := range map[string]int{"": 24454, "# x\r\nport=24460\r\n": 24460, "port=-1": 0, "port=nada": 24454} {
		if got := simplePort(config); got != want {
			t.Errorf("%q: got %d", config, got)
		}
	}
	if got := plasmoPort(plasmoToml); got != 0 {
		t.Errorf("got %d", got)
	}
}

func TestSetProperty(t *testing.T) {
	content := "# The port\r\nport=24454\r\nvoice_host=\r\n"
	content = SetProperty(SetProperty(content, "port", "24460"), "voice_host", "a.b:1")
	if content != "# The port\r\nport=24460\r\nvoice_host=a.b:1\r\n" {
		t.Errorf("got %q", content)
	}
	if got := SetProperty("a=1\n", "b", "2"); got != "a=1\nb=2\n" {
		t.Errorf("got %q", got)
	}
}

func TestSplitAddress(t *testing.T) {
	for address, want := range map[string]bool{
		"147.185.221.1:25732": true, "Voz.Ejemplo.com": true, "algo.at.ply.gg:1": true,
		"": false, "x": false, "a b.com": false, "a.com:0": false, "a.com:70000": false, "[::1]:5": false, "a.com\nport=1": false,
	} {
		if _, _, ok := SplitAddress(address); ok != want {
			t.Errorf("%q: got %v", address, ok)
		}
	}
	if host, port, _ := SplitAddress("Voz.Ejemplo.com:40000"); host != "voz.ejemplo.com" || port != 40000 {
		t.Errorf("got %s %d", host, port)
	}
}
