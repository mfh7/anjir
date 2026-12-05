package dashboard

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestCarryName: the kept lines of an account whose new read failed take the
// failed line's display name and plan when it has them, and keep their own
// when it has none.
func TestCarryName(t *testing.T) {
	last := []quota.Line{
		{Lane: "claude", Account: "claude:a", Window: "5h", UsedPct: 8, HasUsedPct: true, State: "ok"},
		{Lane: "claude", Account: "claude:a", Window: "1wk", UsedPct: 30, HasUsedPct: true, State: "ok"},
	}
	failed := quota.FailedLine("claude", "claude:a", "HTTP 429")
	failed.Name, failed.Plan = "Team 1", "Max 5x"
	got := carry(last, []quota.Line{failed})
	if len(got) != 2 {
		t.Fatalf("carry = %+v, want the two kept lines", got)
	}
	for _, l := range got {
		if l.Name != "Team 1" || l.Plan != "Max 5x" || l.State != "stale" {
			t.Errorf("%s: Name %q Plan %q State %q, want Team 1, Max 5x, stale", l.Window, l.Name, l.Plan, l.State)
		}
	}

	got = carry(got, []quota.Line{quota.FailedLine("claude", "claude:a", "HTTP 429")})
	for _, l := range got {
		if l.Name != "Team 1" || l.Plan != "Max 5x" {
			t.Errorf("unnamed failure: %s Name %q Plan %q, want Team 1 and Max 5x kept", l.Window, l.Name, l.Plan)
		}
	}
}
