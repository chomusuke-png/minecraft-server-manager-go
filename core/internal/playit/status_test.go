package playit

import (
	"strings"
	"testing"
)

func TestScanLogClaimPendingUntilApproved(t *testing.T) {
	pending := strings.Join([]string{
		"2026-12-18T10:00:00Z INFO playit_agent: starting",
		"2026-12-18T10:00:01Z INFO playit_agent: Visit link to setup https://playit.gg/claim/abc123",
		"2026-12-18T10:00:05Z INFO playit_agent: Visit link to setup https://playit.gg/claim/abc123",
	}, "\n")
	claim, approved, tunnels := scanLog(strings.NewReader(pending))
	if claim != "https://playit.gg/claim/abc123" || approved || tunnels != -1 {
		t.Errorf("got %q %v %d", claim, approved, tunnels)
	}

	done := pending + "\n" + strings.Join([]string{
		"2026-12-18T10:01:00Z INFO playit_agent: program approved :)",
		"2026-12-18T10:01:02Z INFO playit_agent: \x1b[32m2 tunnels registered\x1b[0m",
	}, "\n")
	claim, approved, tunnels = scanLog(strings.NewReader(done))
	if claim != "" || !approved || tunnels != 2 {
		t.Errorf("despues de aprobar no deberia quedar link pendiente: %q %v %d", claim, approved, tunnels)
	}
}

func TestScanLogNewClaimAfterOldApproval(t *testing.T) {
	log := strings.Join([]string{
		"x INFO a: program approved",
		"x INFO a: Visit https://playit.gg/claim/nuevo",
	}, "\n")
	claim, approved, _ := scanLog(strings.NewReader(log))
	if claim != "https://playit.gg/claim/nuevo" || approved {
		t.Errorf("un link nuevo despues de una aprobacion vieja deberia quedar pendiente: %q %v", claim, approved)
	}
}
