package board

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// lockValue is a lock claim the way the lock stores it.
func lockValue(expiry time.Time, pid int) string {
	return strconv.FormatInt(expiry.Unix(), 10) + ":" + strconv.Itoa(pid) + ":token"
}

// TestLoadReadsTheWatchdogStatus: Load reads the heartbeat, the mode and the
// lock from the ledger, so a real repository's frame shows the running
// watchdog. The lock of this live process is what makes it running: a
// heartbeat alone is not enough.
func TestLoadReadsTheWatchdogStatus(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("watchdog.heartbeat", time.Now().Add(-12*time.Second).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("watchdog.lock", lockValue(time.Now().Add(time.Hour), os.Getpid())); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("watchdog.mode", "dry-run"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !strings.HasPrefix(s.Watchdog.Line, "watchdog: running (heartbeat ") || !strings.HasSuffix(s.Watchdog.Line, " (dry-run)") {
		t.Errorf("status line = %q, want a running dry-run watchdog", s.Watchdog.Line)
	}
}
