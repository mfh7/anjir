package board

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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

// seatProbe is a probe whose manager pane p-m and architect pane p-a have an
// agent with the given herdr status; an empty status leaves the pane unprobed.
func seatProbe(manager, architect string) *fakePaneProbe {
	f := &fakePaneProbe{states: map[string]PaneStatus{}, errs: map[string]error{}}
	for pane, status := range map[string]string{"p-m": manager, "p-a": architect} {
		if status == "" {
			f.errs[pane] = errors.New("not probed")
			continue
		}
		f.states[pane] = PaneStatus{Exists: true, HasAgent: true, Status: status}
	}
	return f
}

// TestSeatWaitOnlyWhileBlocked: a seat is a NEEDS YOU row only while herdr
// reports its pane blocked; a queued message of a busy, idle, unprobed or gone
// pane adds nothing. The row names the pane and, while messages wait, their
// count and the age of the oldest; the manager comes first.
func TestSeatWaitOnlyWhileBlocked(t *testing.T) {
	repo, l := queueRepo(t)
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	load := func(probe PaneProbe) Snapshot {
		t.Helper()
		s, err := LoadWith(repo, Options{Probe: probe, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	l.EnqueuePaneMessage("p-a", "architect", "hello", now.Add(-5*time.Minute))
	for _, tc := range []struct {
		name  string
		probe PaneProbe
	}{
		{"no probe", nil},
		{"working", seatProbe("working", "working")},
		{"idle", seatProbe("idle", "idle")},
		{"unprobed", seatProbe("", "")},
		{"gone", &fakePaneProbe{states: map[string]PaneStatus{"p-a": {}}}},
	} {
		if s := load(tc.probe); len(waitsOf(s)) != 0 || !s.Empty {
			t.Errorf("%s: waits %+v, Empty %v; want none, true", tc.name, waitsOf(s), s.Empty)
		}
	}

	s := load(seatProbe("working", "blocked"))
	want := []Line{{Kind: "escalate", Text: "architect waits for the user: a dialog is open in pane p-a; answer it there · 1 queued message, oldest 5m"}}
	if got := waitsOf(s); !slices.Equal(got, want) {
		t.Errorf("blocked architect: waits %+v, want %+v", got, want)
	}
	if s.Empty {
		t.Error("Empty is true with a waiting seat")
	}

	// Both seats blocked: the manager first; the manager has no queued
	// message, so its row has no queue part.
	l.EnqueuePaneMessage("p-a", "architect", "again", now.Add(-2*time.Minute))
	want = []Line{
		{Kind: "escalate", Text: "manager waits for the user: a dialog is open in pane p-m; answer it there"},
		{Kind: "escalate", Text: "architect waits for the user: a dialog is open in pane p-a; answer it there · 2 queued messages, oldest 5m"},
	}
	if got := waitsOf(load(seatProbe("blocked", "blocked"))); !slices.Equal(got, want) {
		t.Errorf("both blocked: waits %+v, want %+v", got, want)
	}

	// The age is the oldest queue time, not the first id: a row enqueued later
	// with an older time (another process, clock skew) sets it.
	l.EnqueuePaneMessage("p-a", "architect", "late", now.Add(-30*time.Minute))
	want = []Line{{Kind: "escalate", Text: "architect waits for the user: a dialog is open in pane p-a; answer it there · 3 queued messages, oldest 30m"}}
	if got := waitsOf(load(seatProbe("idle", "blocked"))); !slices.Equal(got, want) {
		t.Errorf("out-of-order queue: waits %+v, want %+v", got, want)
	}

	// Delivered messages leave the queue part; the dialog row stays.
	msgs, _ := l.PendingPaneMessages("p-a")
	for _, m := range msgs {
		l.MarkPaneMessageDelivered(m.ID, now)
	}
	want = []Line{{Kind: "escalate", Text: "architect waits for the user: a dialog is open in pane p-a; answer it there"}}
	if got := waitsOf(load(seatProbe("idle", "blocked"))); !slices.Equal(got, want) {
		t.Errorf("delivered queue: waits %+v, want %+v", got, want)
	}
}

// TestQueuedText: whole minutes under an hour, whole hours from there, a
// future time as 0m, and the singular for one message.
func TestQueuedText(t *testing.T) {
	for _, tc := range []struct {
		n    int
		age  time.Duration
		want string
	}{
		{1, 0, "1 queued message, oldest 0m"},
		{1, -time.Minute, "1 queued message, oldest 0m"},
		{2, 59*time.Minute + 59*time.Second, "2 queued messages, oldest 59m"},
		{3, time.Hour, "3 queued messages, oldest 1h"},
		{1, 50 * time.Hour, "1 queued message, oldest 50h"},
	} {
		if got := queuedText(tc.n, tc.age); got != tc.want {
			t.Errorf("queuedText(%d, %v) = %q, want %q", tc.n, tc.age, got, tc.want)
		}
	}
}

// TestLoadPendingDoesNotWrite: the read changes neither the ledger file nor,
// without a ledger, the directory.
func TestLoadPendingDoesNotWrite(t *testing.T) {
	repo, l := queueRepo(t)
	l.EnqueuePaneMessage("p-m", "manager", "hi", time.Now())
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	before, _ := os.ReadFile(path)
	if s, err := LoadWith(repo, Options{Probe: seatProbe("blocked", "")}); err != nil || len(waitsOf(s)) != 1 {
		t.Fatalf("waits %+v, err %v; want the manager's row", waitsOf(s), err)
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
