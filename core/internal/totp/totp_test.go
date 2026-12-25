package totp

import (
	"net/url"
	"testing"
	"time"
)

// los del RFC 6238, con los ultimos 6 digitos
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestCodesFromTheRFC(t *testing.T) {
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got, err := Code(rfcSecret, time.Unix(at, 0)); err != nil || got != want {
			t.Errorf("%d: got %s %v, want %s", at, got, err, want)
		}
	}
}

func TestCheck(t *testing.T) {
	now := time.Unix(1111111111, 0)
	code := func(offset time.Duration) string {
		got, _ := Code(rfcSecret, now.Add(offset))
		return got
	}
	for offset, want := range map[time.Duration]bool{0: true, -30 * time.Second: true, 30 * time.Second: true, -90 * time.Second: false, 90 * time.Second: false} {
		if _, ok := Check(rfcSecret, code(offset), now, 0); ok != want {
			t.Errorf("%v: got %v", offset, ok)
		}
	}
	step, _ := Check(rfcSecret, code(0), now, 0)
	if _, ok := Check(rfcSecret, code(0), now, step); ok {
		t.Error("el mismo codigo no deberia servir dos veces")
	}
	if _, ok := Check(rfcSecret, "", now, 0); ok {
		t.Error("vacio no deberia servir")
	}
}

func TestURL(t *testing.T) {
	parsed, err := url.Parse(URL("Block Machine", "ana", "ABC"))
	if err != nil || parsed.Path != "/Block Machine:ana" || parsed.Query().Get("secret") != "ABC" || parsed.Query().Get("issuer") != "Block Machine" {
		t.Errorf("got %v %v", parsed, err)
	}
	if first, second := NewSecret(), NewSecret(); first == second || len(first) != 32 {
		t.Errorf("got %s %s", first, second)
	}
}
