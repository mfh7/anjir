package board

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// queueRepo makes a temp repository whose ledger has the two seat panes set.
func queueRepo(t *testing.T) (string, *ledger.Ledger) {
	t.Helper()
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	l.SetSetting("manager.pane", "p-m")
	l.SetSetting("architect.pane", "p-a")
	return repo, l
}

func waitsOf(s Snapshot) []Line { return s.Groups[0].Waits }

func TestLoadPendingMessageAddsNeedsYouRow(t *testing.T) {
	repo, l := queueRepo(t)
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	l.EnqueuePaneMessage("p-a", "architect", "hello", now)
	s, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []Line{{Kind: "escalate", Text: "architect waits for the user (dialog open)"}}
	if got := waitsOf(s); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("waits = %+v, want %+v", got, want)
	}
	if s.Empty {
		t.Error("Empty is true with a waiting seat")
	}
	// Both seats: the manager first.
	l.EnqueuePaneMessage("p-m", "manager", "hi", now)
	s, _ = Load(repo)
	if got := waitsOf(s); len(got) != 2 || got[0].Text != "manager waits for the user (dialog open)" || got[1].Text != "architect waits for the user (dialog open)" {
		t.Errorf("waits = %+v", got)
	}
}

func TestLoadNoPendingMessageAddsNothing(t *testing.T) {
	repo, l := queueRepo(t)
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	s, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(waitsOf(s)) != 0 || !s.Empty {
		t.Errorf("empty queue: waits %+v, Empty %v", waitsOf(s), s.Empty)
	}
	l.EnqueuePaneMessage("p-m", "manager", "hi", now)
	msgs, _ := l.PendingPaneMessages("p-m")
	l.MarkPaneMessageDelivered(msgs[0].ID, now)
	s, _ = Load(repo)
	if len(waitsOf(s)) != 0 {
		t.Errorf("delivered queue still shows a row: %+v", waitsOf(s))
	}
	// A pending message of a pane that is no seat shows nothing.
	l.EnqueuePaneMessage("p-other", "manager", "x", now)
	if s, _ = Load(repo); len(waitsOf(s)) != 0 {
		t.Errorf("foreign pane shows a row: %+v", waitsOf(s))
	}
}

// TestLoadPendingDoesNotWrite: the read changes neither the ledger file nor,
// without a ledger, the directory.
func TestLoadPendingDoesNotWrite(t *testing.T) {
	repo, l := queueRepo(t)
	l.EnqueuePaneMessage("p-m", "manager", "hi", time.Now())
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	before, _ := os.ReadFile(path)
	if _, err := Load(repo); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(path); string(before) != string(after) {
		t.Error("Load changed the ledger file")
	}
	if p, _ := l.PendingPaneMessages("p-m"); len(p) != 1 {
		t.Errorf("pending = %v", p)
	}
	empty := t.TempDir()
	if _, err := Load(empty); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(empty, ".anjir2")); err == nil {
		t.Error("Load created .anjir2")
	}
}
