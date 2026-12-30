package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestStatusShowsWatchdogAge: anjir2 status prints the board's watchdog line
// with the heartbeat age; a stale heartbeat wins over the lock.
func TestStatusShowsWatchdogAge(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := fullSessionFixture(t)
	if out := runStatus(t, repo); !strings.Contains(out, "\nwatchdog: not running\n") {
		t.Errorf("status without a lock lacks the not-running line:\n%s", out)
	}
	now := time.Now()
	lock := fmt.Sprintf("%d:%d:token", now.Add(time.Hour).Unix(), os.Getpid())
	withLedger(t, repo, func(l *ledger.Ledger) {
		_ = l.SetSetting("watchdog.lock", lock)
		_ = l.SetSetting("watchdog.heartbeat", now.Add(-90*time.Second).UTC().Format(time.RFC3339))
	})
	if out := runStatus(t, repo); !strings.Contains(out, "\nwatchdog: running (heartbeat 1m ago)\n") {
		t.Errorf("status with a fresh heartbeat lacks its age:\n%s", out)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		_ = l.SetSetting("watchdog.heartbeat", now.Add(-2*time.Hour).UTC().Format(time.RFC3339))
	})
	if out := runStatus(t, repo); !strings.Contains(out, "\nwatchdog: stale (heartbeat 2h00m ago) - runs are not watched\n") {
		t.Errorf("status with a stale heartbeat lacks the stale line:\n%s", out)
	}
	withLedger(t, repo, func(l *ledger.Ledger) { _ = l.SetSetting("watchdog.lock", "") })
	if out := runStatus(t, repo); !strings.Contains(out, "\nwatchdog: stale (heartbeat 2h00m ago) - runs are not watched\n") {
		t.Errorf("status with a stale heartbeat and no lock lacks the stale line:\n%s", out)
	}
}
