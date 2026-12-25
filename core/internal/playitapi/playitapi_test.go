package playitapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/playitapi/playitapitest"
)

func fake(t *testing.T) (*playitapitest.Server, *Client) {
	t.Helper()
	remote := &playitapitest.Server{}
	server := httptest.NewServer(remote)
	t.Cleanup(server.Close)
	client := New(func() string { return playitapitest.Key })
	client.API = server.URL
	return remote, client
}

func codeOf(err error) string {
	var known *i18n.Error
	if errors.As(err, &known) {
		return known.Code
	}
	return ""
}

func TestCreate(t *testing.T) {
	remote, client := fake(t)
	if _, err := client.CreateJava(t.Context(), "ñu", 25570); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateUDP(t.Context(), "mia-voice", "Simple Voice Chat", 24454); err != nil {
		t.Fatal(err)
	}
	remote.Add(playitapitest.Tunnel{ID: "ajeno", Type: "minecraft-java", PortType: "tcp", Agent: "otra-pc", Port: 25570, Enabled: true})
	// con lo que siempre puede ver el agente tiene que alcanzar
	for _, webOnly := range []bool{false, true} {
		remote.WebOnly = webOnly
		agent, err := client.Agent(t.Context())
		if err != nil || len(agent.Tunnels) != 2 || agent.WebOnly != webOnly {
			t.Fatalf("got %+v (%v)", agent, err)
		}
		tunnels := agent.Tunnels
		java, udp := tunnels[0], tunnels[1]
		if !java.Java || java.LocalPort != 25570 || java.State != Ready || java.Address != "tunel-1.gl.joinmc.link" || java.Name != "server-u" {
			t.Errorf("got %+v", java)
		}
		if !udp.UDP || udp.LocalPort != 24454 || udp.State != Ready || udp.Address != "tunel-2.gl.at.ply.gg:41203" {
			t.Errorf("got %+v", udp)
		}
	}
	if _, err := client.CreateJava(t.Context(), "mia", 1); codeOf(err) != CodeWebOnly {
		t.Errorf("got %v", err)
	}
	remote.Tunnels[0].Enabled, remote.Tunnels[1].Reasons = false, []string{"AgentOverLimit"}
	if agent, err := client.Agent(t.Context()); err != nil || agent.Tunnels[0].State != Disabled || agent.Tunnels[1].State != Limit {
		t.Errorf("got %+v (%v)", agent, err)
	}
}

func TestSetPortKeepsTheRest(t *testing.T) {
	remote, client := fake(t)
	remote.Add(playitapitest.Tunnel{ID: "x", Agent: playitapitest.Agent, Type: "minecraft-java", PortType: "tcp", Port: 25565, Extra: map[string]string{"proxy_protocol": "proxy-protocol-v2"}})
	agent, err := client.Agent(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	tunnels := agent.Tunnels
	if tunnels[0].State != Disabled {
		t.Errorf("got %+v", tunnels[0])
	}
	if err := errors.Join(client.SetPort(t.Context(), tunnels[0], 25570), client.Enable(t.Context(), "x")); err != nil {
		t.Fatal(err)
	}
	if got := remote.List()[0]; got.Port != 25570 || !got.Enabled || got.Extra["proxy_protocol"] == "" {
		t.Errorf("got %+v", got)
	}
}

func TestErrors(t *testing.T) {
	remote, client := fake(t)
	for reason, want := range map[string]string{
		"AccountTunnelLimitReached": CodeLimit, "RequiresPlayitPremium": CodePremium, "RequiresVerifiedAccount": CodeUnverified,
		"AgentVersionTooOld": CodeAgentTooOld, "AgentNotFound": CodeUnlinked, "EndpointNotAllowedForLinkedAgent": CodeWebOnly, "AlgoNuevo": CodeFailed,
	} {
		remote.Refuse = reason
		if _, err := client.CreateJava(t.Context(), "mia", 1); codeOf(err) != want {
			t.Errorf("%s: got %v", reason, err)
		}
	}
	client.key = func() string { return "borrada" }
	if _, err := client.Agent(t.Context()); codeOf(err) != CodeUnlinked {
		t.Errorf("got %v", err)
	}

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "<html>", http.StatusBadGateway) }))
	defer page.Close()
	client.API = page.URL
	if _, err := client.Agent(t.Context()); codeOf(err) != CodeFailed {
		t.Errorf("got %v", err)
	}
}

func TestStates(t *testing.T) {
	for text, want := range map[string]State{
		`{"user_enabled":true,"connect_addresses":[{"type":"auto","value":{"address":"a.b"}}]}`: Ready,
		`{"user_enabled":true}`:  Pending,
		`{"user_enabled":false}`: Disabled,
		`{"user_enabled":true,"offline_reasons":["TunnelDisabled"]}`:                                                                            Disabled,
		`{"user_enabled":true,"offline_reasons":["AgentOverLimit"]}`:                                                                            Limit,
		`{"user_enabled":true,"offline_reasons":["SubscriptionEnded"]}`:                                                                         Problem,
		`{"user_enabled":true,"port_allocation_requests":[{"status":"AccountPortLimitReached"}],"offline_reasons":["PublicAllocationPending"]}`: Limit,
	} {
		var listed listedTunnel
		if err := json.Unmarshal([]byte(text), &listed); err != nil {
			t.Fatal(err)
		}
		if got := listed.tunnel().State; got != want {
			t.Errorf("%s: got %s", text, got)
		}
	}
}
