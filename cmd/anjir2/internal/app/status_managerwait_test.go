package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestStatusShowsManagerWait: anjir2 status shows the manager line while the
// setting is set and none when it is empty.
func TestStatusShowsManagerWait(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := fullSessionFixture(t)
	const line = "idle, no recorded reason"
	if strings.Contains(runStatus(t, repo), line) {
		t.Fatal("line shown with no setting")
	}
	withLedger(t, repo, func(l *ledger.Ledger) { _ = l.SetSetting("watchdog.manager-wait", line) })
	if out := runStatus(t, repo); !strings.Contains(out, line+"\n") {
		t.Errorf("status lacks the line:\n%s", out)
	}
	withLedger(t, repo, func(l *ledger.Ledger) { _ = l.SetSetting("watchdog.manager-wait", "") })
	if strings.Contains(runStatus(t, repo), line) {
		t.Error("line shown after it was cleared")
	}
}
