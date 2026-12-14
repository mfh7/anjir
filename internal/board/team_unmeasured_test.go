package board

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestLoadRefreshUnmeasured: the refresher's refresh.<role>.unmeasured setting,
// read from a real ledger, is the model of the manager or architect row, the
// refresher's (none) for an empty model included; the worker rows carry none.
func TestLoadRefreshUnmeasured(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"manager.pane":                 "m1",
		"architect.pane":               "a1",
		"refresh.manager.unmeasured":   "glm-5-3-flash",
		"refresh.architect.unmeasured": "(none)",
	} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	snap, err := LoadWith(repo, Options{Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Team) != 4 || snap.Team[0].Unmeasured != "glm-5-3-flash" || snap.Team[1].Role != RoleArchitect || snap.Team[1].Unmeasured != "(none)" {
		t.Fatalf("team = %+v, want the manager unmeasured with glm-5-3-flash and the architect with (none)", snap.Team)
	}
	for _, m := range snap.Team[2:] {
		if m.Unmeasured != "" {
			t.Errorf("%s row Unmeasured = %q, want empty", m.Seat, m.Unmeasured)
		}
	}
}
