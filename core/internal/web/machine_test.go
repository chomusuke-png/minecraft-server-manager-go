package web

import (
	"net/http"
	"testing"
)

func TestMachine(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	_, body := c.do("GET", "/api/machine", nil)
	for _, key := range []string{"cpuPercent", "memoryPercent"} {
		if value, ok := body[key].(float64); !ok || value < 0 || value > 100 {
			t.Errorf("%s: %v", key, body[key])
		}
	}
	if status, body := c.do("GET", "/api/disk", nil); status != http.StatusOK || body["low"] == nil {
		t.Errorf("got %d %v", status, body)
	}
}

func TestIsLowDisk(t *testing.T) {
	const gb = 1 << 30
	for _, each := range []struct {
		free, total uint64
		want        bool
	}{
		{4 * gb, 500 * gb, true},
		{6 * gb, 500 * gb, false},
		{3 * gb, 20 * gb, false},
		{1 * gb, 20 * gb, true},
		{0, 100 * gb, true},
		// no se sabe
		{0, 0, false},
	} {
		if got := isLowDisk(each.free, each.total); got != each.want {
			t.Errorf("%d de %d: got %v", each.free/gb, each.total/gb, got)
		}
	}
}
