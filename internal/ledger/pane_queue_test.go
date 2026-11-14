package ledger

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hasTable(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestFreshLedgerHasPaneQueue(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !hasTable(t, l.db, "pane_queue") {
		t.Fatal("fresh ledger has no pane_queue table")
	}
}

// v9Ledger makes a ledger at the previous version (9, no pane_queue) with one
// task, and returns its path.
func v9Ledger(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "v9.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.NewTask("old task", "one-shot", "t/1-old"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec("DROP TABLE pane_queue; PRAGMA user_version=9"); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateV9AddsPaneQueueAndKeepsData(t *testing.T) {
	path := v9Ledger(t)
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v9: %v", err)
	}
	defer l.Close()
	if !hasTable(t, l.db, "pane_queue") {
		t.Fatal("upgrade did not create pane_queue")
	}
	if task, err := l.Task("T-1"); err != nil || task.Title != "old task" {
		t.Fatalf("task after upgrade = %+v, %v", task, err)
	}
	if err := l.EnqueuePaneMessage("p1", "manager", "hi", time.Now()); err != nil {
		t.Fatalf("enqueue after upgrade: %v", err)
	}
}

func TestPaneQueueEnqueueListMarkCount(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t0 := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	for i, text := range []string{"one", "two", "three"} {
		if err := l.EnqueuePaneMessage("p1", "manager", text, t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.EnqueuePaneMessage("p2", "architect", "other", t0); err != nil {
		t.Fatal(err)
	}
	msgs, err := l.PendingPaneMessages("p1")
	if err != nil || len(msgs) != 3 {
		t.Fatalf("pending = %v, %v", msgs, err)
	}
	for i, want := range []string{"one", "two", "three"} {
		if msgs[i].Text != want || msgs[i].Pane != "p1" || msgs[i].Seat != "manager" {
			t.Errorf("msg %d = %+v, want text %q", i, msgs[i], want)
		}
	}
	if !msgs[0].QueuedAt.Equal(t0) {
		t.Errorf("queued_at = %v, want %v", msgs[0].QueuedAt, t0)
	}
	if n, err := l.PendingPaneCount("p1"); err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}
	if err := l.MarkPaneMessageDelivered(msgs[0].ID, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// A second call on the same id is an error and keeps the first time.
	if err := l.MarkPaneMessageDelivered(msgs[0].ID, t0.Add(time.Hour)); err == nil {
		t.Error("second mark on the same id returned nil, want an error")
	}
	var at string
	if err := l.db.QueryRow("SELECT delivered_at FROM pane_queue WHERE id = ?", msgs[0].ID).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(at, "2026-11-13T10:01:00") {
		t.Errorf("delivered_at = %q, want the first time (10:01)", at)
	}
	msgs, _ = l.PendingPaneMessages("p1")
	if len(msgs) != 2 || msgs[0].Text != "two" {
		t.Errorf("pending after mark = %+v", msgs)
	}
	if n, _ := l.PendingPaneCount("p1"); n != 2 {
		t.Errorf("count after mark = %d, want 2", n)
	}
	if n, _ := l.PendingPaneCount("p2"); n != 1 {
		t.Errorf("count of p2 = %d, want 1", n)
	}
	if err := l.MarkPaneMessageDelivered(9999, t0); err == nil {
		t.Error("mark of an unknown id returned nil")
	}
}

func TestPaneQueueRejectsEmptyAndCutsLongText(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.EnqueuePaneMessage("", "manager", "x", time.Now()); err == nil {
		t.Error("empty pane accepted")
	}
	if err := l.EnqueuePaneMessage("p1", "manager", "", time.Now()); err == nil {
		t.Error("empty text accepted")
	}
	long := strings.Repeat("é", 4001)
	if err := l.EnqueuePaneMessage("p1", "manager", long, time.Now()); err != nil {
		t.Fatal(err)
	}
	exact := strings.Repeat("é", 4000)
	if err := l.EnqueuePaneMessage("p1", "manager", exact, time.Now()); err != nil {
		t.Fatal(err)
	}
	msgs, _ := l.PendingPaneMessages("p1")
	if len(msgs) != 2 {
		t.Fatalf("got %d messages", len(msgs))
	}
	if want := strings.Repeat("é", 4000) + "…"; msgs[0].Text != want {
		t.Errorf("cut text has %d runes, want %d with an ellipsis", len([]rune(msgs[0].Text)), len([]rune(want)))
	}
	if msgs[1].Text != exact {
		t.Error("a text of exactly 4000 runes was changed")
	}
}

func TestReadOnlyListsPendingMessagesAndCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EnqueuePaneMessage("p1", "architect", "waiting", time.Now()); err != nil {
		t.Fatal(err)
	}
	l.Close()
	before, _ := os.ReadFile(path)

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := ro.PendingPaneMessages("p1")
	if err != nil || len(msgs) != 1 || msgs[0].Text != "waiting" {
		t.Fatalf("read-only pending = %+v, %v", msgs, err)
	}
	if n, err := ro.PendingPaneCount("p1"); err != nil || n != 1 {
		t.Fatalf("read-only count = %d, %v", n, err)
	}
	if err := ro.EnqueuePaneMessage("p1", "architect", "x", time.Now()); err == nil {
		t.Error("read-only enqueue succeeded")
	}
	ro.Close()
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("the read-only open changed the ledger file")
	}

	// A missing file is not created.
	missing := filepath.Join(t.TempDir(), "none.db")
	if _, err := OpenReadOnly(missing); err == nil {
		t.Error("OpenReadOnly of a missing file succeeded")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("OpenReadOnly created the file")
	}
}

func TestReadOnlyOldLedgerListsNone(t *testing.T) {
	path := v9Ledger(t)
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if msgs, err := ro.PendingPaneMessages("p1"); err != nil || len(msgs) != 0 {
		t.Fatalf("old ledger pending = %v, %v", msgs, err)
	}
	if n, err := ro.PendingPaneCount("p1"); err != nil || n != 0 {
		t.Fatalf("old ledger count = %d, %v", n, err)
	}
	if hasTable(t, ro.db, "pane_queue") {
		t.Error("the read-only open created pane_queue")
	}
}
