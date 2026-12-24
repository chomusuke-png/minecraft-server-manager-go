package cloudflare

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"

	"minecraft-manager/internal/cloudflare/cloudflaretest"
	"minecraft-manager/internal/domain"
	"minecraft-manager/internal/i18n"
)

const name = "mc.ejemplo.com"

func fake(t *testing.T) (*cloudflaretest.Server, *Client) {
	t.Helper()
	remote := &cloudflaretest.Server{Zone: "ejemplo.com"}
	server := httptest.NewServer(remote)
	t.Cleanup(server.Close)
	client := New(func() string { return cloudflaretest.Token })
	client.API = server.URL
	return remote, client
}

func inspect(t *testing.T, client *Client, wanted []domain.Record, state State) Plan {
	t.Helper()
	plan, err := client.Inspect(context.Background(), name, "survival", wanted)
	if err != nil {
		t.Fatal(err)
	}
	if plan.State != state {
		t.Fatalf("got %q, want %q", plan.State, state)
	}
	return plan
}

func apply(t *testing.T, client *Client, plan Plan) {
	t.Helper()
	if err := client.Apply(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
}

func own(ip string, port int) []domain.Record {
	return domain.Records(name, port, netip.MustParseAddr(ip))
}

func TestCreateUpdateAndRemove(t *testing.T) {
	remote, client := fake(t)
	remote.Add(map[string]any{"type": "MX", "name": name, "content": "correo"})
	remote.Add(map[string]any{"type": "A", "name": "ejemplo.com", "content": "9.9.9.9"})
	want := func(expected ...string) {
		t.Helper()
		expected = append(expected, "A ejemplo.com 9.9.9.9 <nil>", "MX mc.ejemplo.com correo <nil>")
		slices.Sort(expected)
		if got := remote.List(); !slices.Equal(got, expected) {
			t.Fatalf("got %q, want %q", got, expected)
		}
	}
	const service = "SRV _minecraft._tcp.mc.ejemplo.com "

	apply(t, client, inspect(t, client, own("200.1.2.3", 25570), Missing))
	want("A mc.ejemplo.com 200.1.2.3 Block Machine: survival", service+"mc.ejemplo.com:25570 Block Machine: survival")
	inspect(t, client, own("200.1.2.3", 25570), Current)

	apply(t, client, inspect(t, client, own("200.1.2.4", 25565), Outdated))
	want("A mc.ejemplo.com 200.1.2.4 Block Machine: survival")

	// con un tunel la IP de la casa no tiene que quedar publicada
	tunnel := []domain.Record{domain.Tunnel(name, "0.tcp.ngrok.io", 12345)}
	apply(t, client, inspect(t, client, tunnel, Outdated))
	want(service + "0.tcp.ngrok.io:12345 Block Machine: survival")

	apply(t, client, inspect(t, client, nil, Outdated))
	want()
	inspect(t, client, nil, Current)
}

func TestForeignRecordsAreNotTouchedUnasked(t *testing.T) {
	remote, client := fake(t)
	remote.Add(map[string]any{"type": "CNAME", "name": name, "content": "web.ejemplo.com"})
	remote.Add(map[string]any{"type": "SRV", "name": "_minecraft._tcp." + name, "comment": "Block Machine: creativo", "data": map[string]any{"port": 25570, "target": "otro.com"}})
	before := remote.List()

	plan := inspect(t, client, own("200.1.2.3", 25565), Conflict)
	if len(plan.Found) != 2 || plan.Found[0].Value != "web.ejemplo.com" || plan.Found[1].Value != "otro.com:25570" {
		t.Errorf("got %+v", plan.Found)
	}
	inspect(t, client, nil, Current)
	if got := remote.List(); !slices.Equal(got, before) {
		t.Errorf("got %q", got)
	}

	apply(t, client, plan)
	if got := remote.List(); !slices.Equal(got, []string{"A mc.ejemplo.com 200.1.2.3 Block Machine: survival"}) {
		t.Errorf("got %q", got)
	}
}

func TestATunnelLeavesTheWebsiteAlone(t *testing.T) {
	remote, client := fake(t)
	remote.Add(map[string]any{"type": "A", "name": name, "content": "9.9.9.9", "proxied": true})
	apply(t, client, inspect(t, client, []domain.Record{domain.Tunnel(name, "x.ply.gg", 1234)}, Missing))
	if got := remote.List(); len(got) != 2 || got[0] != "A mc.ejemplo.com 9.9.9.9 <nil>" {
		t.Errorf("got %q", got)
	}
}

func TestProxiedRecordIsTurnedOff(t *testing.T) {
	remote, client := fake(t)
	remote.Add(map[string]any{"type": "A", "name": name, "content": "200.1.2.3", "proxied": true, "comment": "Block Machine: survival"})
	inspect(t, client, own("200.1.2.3", 25565), Outdated)
}

func TestErrors(t *testing.T) {
	remote, client := fake(t)
	code := func(err error) string {
		if known, ok := errors.AsType[*i18n.Error](err); ok {
			return known.Code
		}
		return ""
	}
	ctx := context.Background()
	if _, err := client.WithToken("malo").Zones(ctx); code(err) != CodeBadToken {
		t.Errorf("got %v", err)
	}
	if _, err := client.Inspect(ctx, "mc.otroejemplo.com", "survival", nil); code(err) != CodeZoneMissing {
		t.Errorf("got %v", err)
	}
	remote.Refuse("Record quota exceeded.")
	err := client.Apply(ctx, inspect(t, client, own("200.1.2.3", 25565), Missing))
	if code(err) != CodeFailed || err.(*i18n.Error).Params["error"] != "Record quota exceeded." {
		t.Errorf("got %v", err)
	}
	remote.Zone = ""
	if _, err := client.Zones(ctx); code(err) != CodeNoZones {
		t.Errorf("got %v", err)
	}
}
