package integration

import "testing"

func TestMessage(t *testing.T) {
	for line, want := range map[string]string{
		"[12:00:00 INFO]: Clients (1/2): Ana":                              "Clients (1/2): Ana",
		"[12:00:00] [Server thread/INFO]: System chat: Clients (1/2): Ana": "Clients (1/2): Ana",
		"[12:00:00 INFO]: <Ana> System chat: hola":                         "<Ana> System chat: hola",
	} {
		if got := Message(line); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
