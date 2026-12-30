package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestStatusShowsIdleHeld: anjir2 status shows the hold line while the setting
// is set, for both causes, and no line when it is empty.
func TestStatusShowsIdleHeld(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := fullSessionFixture(t)
	if strings.Contains(runStatus(t, repo), "all-idle nudge held") {
		t.Fatal("line shown with no hold")
	}
	for _, v := range []string{"manager pane focused (until 15:04)", "D-2 open (waiting for the user)"} {
		withLedger(t, repo, func(l *ledger.Ledger) {
			if err := l.SetSetting("watchdog.idle-held", v); err != nil {
				t.Fatal(err)
			}
		})
		if out := runStatus(t, repo); !strings.Contains(out, "all-idle nudge held: "+v+"\n") {
			t.Errorf("status lacks the line for %q:\n%s", v, out)
		}
	}
	withLedger(t, repo, func(l *ledger.Ledger) { _ = l.SetSetting("watchdog.idle-held", "") })
	if strings.Contains(runStatus(t, repo), "all-idle nudge held") {
		t.Error("line shown after the hold was cleared")
	}
}
