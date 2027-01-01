package ledger

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// seedLedger creates a ledger with one task, a run, an event and a setting,
// then closes it so the file holds everything (no open WAL writer).
func seedLedger(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	id, err := l.NewTask("add a page", "one-shot", "t/1-add")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	run, err := l.StartRun(id, "code-writer", "claude", "sonnet", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.EndRun(run, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := l.AddEvent(id, "tier", "one-shot: clear"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.SetSetting("seat.code-writer.harness", "claude"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return path
}

// TestOpenReadOnlyLeavesFileIdentical: reads through a read-only ledger give
// the right rows, and the ledger file is byte-identical before and after.
func TestOpenReadOnlyLeavesFileIdentical(t *testing.T) {
	path := seedLedger(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	tasks, err := l.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Title != "add a page" {
		t.Fatalf("Tasks = %v, %v; want the seeded task", tasks, err)
	}
	runs, err := l.Runs("T-1")
	if err != nil || len(runs) != 1 || runs[0].Role != "code-writer" {
		t.Fatalf("Runs = %v, %v", runs, err)
	}
	events, err := l.Events("T-1")
	if err != nil || len(events) != 1 || events[0].Kind != "tier" {
		t.Fatalf("Events = %v, %v", events, err)
	}
	if v, ok, err := l.Setting("seat.code-writer.harness"); err != nil || !ok || v != "claude" {
		t.Fatalf("Setting = %q, %v, %v", v, ok, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the ledger file changed after a read-only open")
	}
}

// TestOpenReadOnlyWritesFail: every write method returns an error through a
// read-only ledger, and the file stays byte-identical.
func TestOpenReadOnlyWritesFail(t *testing.T) {
	path := seedLedger(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer l.Close()
	writes := map[string]func() error{
		"NewTask":     func() error { _, err := l.NewTask("x", "one-shot", "b"); return err },
		"SetStatus":   func() error { return l.SetStatus("T-1", "done") },
		"SetBranch":   func() error { return l.SetBranch("T-1", "b") },
		"SetDiffstat": func() error { return l.SetDiffstat("T-1", "1 file") },
		"StartRun":    func() error { _, err := l.StartRun("T-1", "r", "h", "m", "p", ""); return err },
		"EndRun":      func() error { return l.EndRun(1, "done", "") },
		"AddEvent":    func() error { return l.AddEvent("T-1", "tier", "x") },
		"SetSetting":  func() error { return l.SetSetting("k", "v") },
	}
	for name, write := range writes {
		if err := write(); err == nil {
			t.Errorf("%s through a read-only ledger: no error", name)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a failed write changed the ledger file")
	}
}

// TestOpenReadOnlyMissingFile: a missing ledger is an error and no file is
// created.
func TestOpenReadOnlyMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent", "ledger.db")
	if _, err := OpenReadOnly(path); err == nil {
		t.Fatal("OpenReadOnly on a missing file: no error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("OpenReadOnly created the missing file")
	}
}

// TestOpenReadOnlyOlderSchema: a ledger at schema v1 (no diffstat column) reads
// its tasks, runs and events without error; the diffstat reads as empty.
func TestOpenReadOnlyOlderSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schemaV1); err != nil {
		t.Fatalf("create v1 schema: %v", err)
	}
	if _, err := db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tasks (id, title, tier, status, branch, created_at) VALUES ('T-1', 'old task', 'one-shot', 'done', 'b', '2026-11-01T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v1: %v", err)
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Diffstat != "" {
		t.Fatalf("Tasks on v1 = %v, %v; want one task with empty diffstat", tasks, err)
	}
	if task, err := l.Task("T-1"); err != nil || task.Title != "old task" {
		t.Fatalf("Task on v1 = %v, %v", task, err)
	}
}

// TestOpenReadOnlyV2RunsWithoutActor: a ledger at schema v2 (diffstat, no
// actor column) reads its runs without error and without migrating the file;
// the actor reads as empty.
func TestOpenReadOnlyV2RunsWithoutActor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schemaV2Frozen); err != nil {
		t.Fatalf("create v2 schema: %v", err)
	}
	db.Close()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v2: %v", err)
	}
	runs, err := l.Runs("T-1")
	if err != nil {
		t.Fatalf("Runs on v2: %v", err)
	}
	if len(runs) != 1 || runs[0].Role != "code-writer" || runs[0].Harness != "pi" {
		t.Fatalf("Runs on v2 = %+v, want the seeded run", runs)
	}
	if runs[0].Actor.Valid {
		t.Errorf("run actor = %v, want empty on a v2 ledger", runs[0].Actor)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("OpenReadOnly changed the v2 ledger file")
	}
}

// TestLedgerURI: the file: URI keeps the mode, escapes the path and puts a
// slash before a Windows drive letter. It runs the same on every system.
func TestLedgerURI(t *testing.T) {
	tests := []struct {
		mode string
		path string
		want string
	}{
		{"ro", "/tmp/a b/ledger.db", "file:///tmp/a%20b/ledger.db?mode=ro&_busy_timeout=5000"},
		{"ro", "/tmp/a?b#c%d/ledger.db", "file:///tmp/a%3Fb%23c%25d/ledger.db?mode=ro&_busy_timeout=5000"},
		{"ro", "C:/Users/a b/ledger.db", "file:///C:/Users/a%20b/ledger.db?mode=ro&_busy_timeout=5000"},
		{"ro", "//server/share/ledger.db", "file:////server/share/ledger.db?mode=ro&_busy_timeout=5000"},
		{"rw", "/tmp/a b/ledger.db", "file:///tmp/a%20b/ledger.db?mode=rw&_busy_timeout=5000"},
		{"rw", "C:/Users/a b/ledger.db", "file:///C:/Users/a%20b/ledger.db?mode=rw&_busy_timeout=5000"},
	}
	for _, tc := range tests {
		if got := ledgerURI(tc.path, tc.mode); got != tc.want {
			t.Errorf("ledgerURI(%q, %q) = %q, want %q", tc.path, tc.mode, got, tc.want)
		}
	}
}

// TestMaxEventID: 0 when there are no events, and the highest id otherwise.
func TestMaxEventID(t *testing.T) {
	l := openTestLedger(t)

	// No events yet
	max, err := l.MaxEventID()
	if err != nil {
		t.Fatalf("MaxEventID on empty: %v", err)
	}
	if max != 0 {
		t.Errorf("MaxEventID = %d, want 0 on empty ledger", max)
	}

	// Add some events across multiple tasks
	id1, _ := l.NewTask("task 1", "one-shot", "")
	id2, _ := l.NewTask("task 2", "one-shot", "")
	_ = l.AddEvent(id1, "report", "first")
	_ = l.AddEvent(id2, "report", "second")
	_ = l.AddEvent(id1, "test", "pass")
	_ = l.AddEvent(id2, "merge", "merged")

	max, err = l.MaxEventID()
	if err != nil {
		t.Fatalf("MaxEventID: %v", err)
	}
	if max != 4 {
		t.Errorf("MaxEventID = %d, want 4", max)
	}
}

// TestEventsSince: returns events with id > afterID in ascending order, limited.
func TestEventsSince(t *testing.T) {
	l := openTestLedger(t)

	// Empty ledger
	evts, err := l.EventsSince(0, 10)
	if err != nil {
		t.Fatalf("EventsSince on empty: %v", err)
	}
	if len(evts) != 0 {
		t.Errorf("EventsSince = %d events, want 0", len(evts))
	}

	// Add events across two tasks
	id1, _ := l.NewTask("task 1", "one-shot", "")
	id2, _ := l.NewTask("task 2", "one-shot", "")
	_ = l.AddEvent(id1, "report", "e1")
	_ = l.AddEvent(id2, "report", "e2")
	_ = l.AddEvent(id1, "test", "e3")
	_ = l.AddEvent(id2, "merge", "e4")
	_ = l.AddEvent(id1, "escalate", "e5")

	// Get all events from the beginning
	evts, err = l.EventsSince(0, 10)
	if err != nil {
		t.Fatalf("EventsSince(0, 10): %v", err)
	}
	if len(evts) != 5 {
		t.Fatalf("EventsSince = %d events, want 5", len(evts))
	}
	for i, e := range evts {
		if e.ID != int64(i+1) {
			t.Errorf("event %d has id %d, want %d", i, e.ID, i+1)
		}
	}

	// Get events after id 2
	evts, err = l.EventsSince(2, 10)
	if err != nil {
		t.Fatalf("EventsSince(2, 10): %v", err)
	}
	if len(evts) != 3 {
		t.Fatalf("EventsSince = %d events, want 3", len(evts))
	}
	if evts[0].ID != 3 || evts[1].ID != 4 || evts[2].ID != 5 {
		t.Errorf("events = %v, want ids 3, 4, 5", []int64{evts[0].ID, evts[1].ID, evts[2].ID})
	}

	// Limit to 2 events
	evts, err = l.EventsSince(0, 2)
	if err != nil {
		t.Fatalf("EventsSince(0, 2): %v", err)
	}
	if len(evts) != 2 {
		t.Fatalf("EventsSince = %d events, want 2", len(evts))
	}
	if evts[0].ID != 1 || evts[1].ID != 2 {
		t.Errorf("events = %v, want ids 1, 2", []int64{evts[0].ID, evts[1].ID})
	}

	// Limit <= 0 means 100
	evts, err = l.EventsSince(0, 0)
	if err != nil {
		t.Fatalf("EventsSince(0, 0): %v", err)
	}
	if len(evts) != 5 {
		t.Fatalf("EventsSince(0, 0) = %d events, want 5", len(evts))
	}
	evts, err = l.EventsSince(0, -1)
	if err != nil {
		t.Fatalf("EventsSince(0, -1): %v", err)
	}
	if len(evts) != 5 {
		t.Fatalf("EventsSince(0, -1) = %d events, want 5", len(evts))
	}
}

// TestOpenReadOnlyRunsWithoutOrigin: a ledger written before schema v11 has no
// runs.origin column; a read-only open still reads its runs, with origin flow.
func TestOpenReadOnlyRunsWithoutOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-origin.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schemaV1Frozen); err != nil {
		t.Fatalf("create old schema: %v", err)
	}
	db.Close()

	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer l.Close()
	runs, err := l.Runs("T-1")
	if err != nil || len(runs) != 1 {
		t.Fatalf("Runs = %v, %v; want one", runs, err)
	}
	if runs[0].Origin != OriginFlow {
		t.Fatalf("origin = %q, want %q", runs[0].Origin, OriginFlow)
	}
}
