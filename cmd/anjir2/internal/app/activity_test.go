package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestMarkActivity: the seat whose pane runs the process gets the activity and
// its start, and the returned function deletes exactly that mark: an earlier
// mark's end leaves a later mark of the same seat, also one made in the same
// second for the same file. Any other pane, no pane and no ledger record
// nothing, and no mark creates a ledger, not even one removed while it ran.
func TestMarkActivity(t *testing.T) {
	at := time.Date(2026, 11, 28, 14, 40, 0, 0, time.UTC)
	setting := func(t *testing.T, repo, key string) (string, bool) {
		t.Helper()
		var v string
		var ok bool
		withLedger(t, repo, func(l *ledger.Ledger) {
			var err error
			if v, ok, err = l.Setting(key); err != nil {
				t.Fatal(err)
			}
		})
		return v, ok
	}
	t.Run("architect pane records and clears", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		t.Setenv("HERDR_PANE_ID", "arch-pane")
		done := MarkActivity(repo, "brief check X.md", at)
		v, _ := setting(t, repo, "architect.activity")
		if since, text, ok := board.ParseActivity(v); !ok || !since.Equal(at) || text != "brief check X.md" {
			t.Fatalf("architect.activity = %q, want the brief check since %v", v, at)
		}
		if _, ok := setting(t, repo, "manager.activity"); ok {
			t.Error("manager.activity was written for the architect's pane")
		}
		done()
		if v, ok := setting(t, repo, "architect.activity"); ok {
			t.Errorf("architect.activity = %q after the end, want no row", v)
		}
	})
	t.Run("same second same file interleaved", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		t.Setenv("HERDR_PANE_ID", "mgr-pane")
		first := MarkActivity(repo, "brief check X.md", at)
		v1, _ := setting(t, repo, "manager.activity")
		second := MarkActivity(repo, "brief check X.md", at)
		v2, _ := setting(t, repo, "manager.activity")
		if v1 == v2 {
			t.Fatalf("two marks stored the same value %q", v1)
		}
		first()
		if v, _ := setting(t, repo, "manager.activity"); v != v2 {
			t.Errorf("after the first end manager.activity = %q, want the second mark %q kept", v, v2)
		}
		second()
		if v, ok := setting(t, repo, "manager.activity"); ok {
			t.Errorf("after the second end manager.activity = %q, want no row", v)
		}
	})
	for _, pane := range []string{"", "w8:pOTHER"} {
		t.Run("pane "+pane, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			t.Setenv("HERDR_PANE_ID", pane)
			MarkActivity(repo, "brief check X.md", at)()
			for _, key := range []string{"manager.activity", "architect.activity"} {
				if v, ok := setting(t, repo, key); ok {
					t.Errorf("%s = %q, want no row for pane %q", key, v, pane)
				}
			}
		})
	}
	t.Run("no ledger", func(t *testing.T) {
		repo := t.TempDir()
		t.Setenv("HERDR_PANE_ID", "arch-pane")
		MarkActivity(repo, "brief check X.md", at)()
		if _, err := os.Stat(filepath.Join(repo, ".anjir2")); !os.IsNotExist(err) {
			t.Errorf("MarkActivity created .anjir2: %v", err)
		}
	})
	t.Run("ledger removed while marked", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		t.Setenv("HERDR_PANE_ID", "arch-pane")
		done := MarkActivity(repo, "brief check X.md", at)
		db := filepath.Join(repo, ".anjir2", "ledger.db")
		for _, f := range []string{db, db + "-wal", db + "-shm"} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		done()
		if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
			t.Errorf("the end recreated the ledger: %v", err)
		}
	})
}
