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

// schemaV4Frozen is the schema at v4 (before the decisions table), copied by
// hand. It must not follow steps: this test proves that a database written by
// the previous release still opens, keeps its rows and gets the table.
const schemaV4Frozen = `
CREATE TABLE tasks (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	tier TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	branch TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT,
	diffstat TEXT,
	request TEXT,
	worktree TEXT,
	client_pid INTEGER
);
CREATE TABLE runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task TEXT NOT NULL,
	role TEXT NOT NULL,
	harness TEXT NOT NULL,
	model TEXT NOT NULL,
	pane TEXT NOT NULL,
	status TEXT NOT NULL,
	started_at TEXT NOT NULL,
	ended_at TEXT,
	reason TEXT,
	actor TEXT,
	FOREIGN KEY (task) REFERENCES tasks(id)
);
CREATE TABLE events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task TEXT NOT NULL,
	time TEXT NOT NULL,
	kind TEXT NOT NULL,
	line TEXT NOT NULL,
	FOREIGN KEY (task) REFERENCES tasks(id)
);
CREATE TABLE settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
INSERT INTO tasks (id, title, tier, status, branch, created_at) VALUES ('T-1', 'Old task', 'one-shot', 'done', 't/1-old', '2026-11-10T10:00:00Z');
INSERT INTO settings (key, value) VALUES ('seat.code-writer.harness', 'claude');
PRAGMA user_version=4;
`

// writeV4Ledger writes a database at schema v4 with one task and one setting,
// closes it, and returns its path.
func writeV4Ledger(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "v4.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV4Frozen); err != nil {
		raw.Close()
		t.Fatalf("create v4 database: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// tableExists reports whether the ledger file at path has a table called name.
func tableExists(t *testing.T, path, name string) bool {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var n int
	if err := raw.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// TestMigrateFromV4Database: a v4 database gets the decisions table, keeps its
// rows, and moves to the latest version. A second open changes nothing.
func TestMigrateFromV4Database(t *testing.T) {
	path := writeV4Ledger(t)

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v4 database: %v", err)
	}
	task, err := l.Task("T-1")
	if err != nil || task.Title != "Old task" {
		t.Fatalf("Task after migration = %+v, %v", task, err)
	}
	if v, ok, err := l.Setting("seat.code-writer.harness"); err != nil || !ok || v != "claude" {
		t.Fatalf("Setting after migration = %q, %v, %v", v, ok, err)
	}
	decisions, err := l.Decisions()
	if err != nil || len(decisions) != 0 {
		t.Fatalf("Decisions on a new table = %v, %v; want none", decisions, err)
	}
	var version int
	if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) || version != 14 {
		t.Fatalf("user_version = %d, want %d", version, len(steps))
	}
	if _, err := l.AddDecision("Q?", "A", "user", ""); err != nil {
		t.Fatalf("AddDecision after migration: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer again.Close()
	decisions, err = again.Decisions()
	if err != nil || len(decisions) != 1 || decisions[0].Question != "Q?" {
		t.Fatalf("Decisions after second open = %+v, %v; want the one row kept", decisions, err)
	}
}

// TestDecisionsRoundTrip: decisions come back oldest first with their fields,
// and their times are UTC and never decrease.
func TestDecisionsRoundTrip(t *testing.T) {
	l := openTestLedger(t)
	before := time.Now().UTC().Add(-time.Second)

	firstID, err := l.AddDecision("Which tier for docs?", "one-shot", "user", "cheapest")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	secondID, err := l.AddDecision("Is the watchdog allowed to override?", "yes, recorded", "architect", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if secondID <= firstID {
		t.Fatalf("ids = %d, %d; want the second larger", firstID, secondID)
	}

	got, err := l.Decisions()
	if err != nil {
		t.Fatalf("Decisions: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Decisions = %d rows, want 2", len(got))
	}
	want := []Decision{
		{ID: firstID, Question: "Which tier for docs?", Answer: "one-shot", DecidedBy: "user", Why: "cheapest"},
		{ID: secondID, Question: "Is the watchdog allowed to override?", Answer: "yes, recorded", DecidedBy: "architect", Why: ""},
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.ID || g.Question != w.Question || g.Answer != w.Answer || g.DecidedBy != w.DecidedBy || g.Why != w.Why {
			t.Errorf("decision %d = %+v, want fields of %+v", i, g, w)
		}
		if g.Time.Location() != time.UTC {
			t.Errorf("decision %d time zone = %v, want UTC", i, g.Time.Location())
		}
		if g.Time.Before(before) || g.Time.After(time.Now().UTC().Add(time.Second)) {
			t.Errorf("decision %d time = %v, not near now", i, g.Time)
		}
	}
	if got[1].Time.Before(got[0].Time) {
		t.Errorf("times out of order: %v after %v", got[1].Time, got[0].Time)
	}
}

// TestDecisionsEmpty: a new ledger has no decisions and no error.
func TestDecisionsEmpty(t *testing.T) {
	l := openTestLedger(t)
	got, err := l.Decisions()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Decisions on empty ledger = %v (nil %v), %v", got, got == nil, err)
	}
}

// TestAddDecisionValidation: each rule refuses the text and writes no row.
// The limits are in runes, so 2000 runes of a two-byte letter still fit.
func TestAddDecisionValidation(t *testing.T) {
	l := openTestLedger(t)
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name                      string
		question, answer, by, why string
		wantErr                   bool
	}{
		{"decided by manager", "Q", "A", "manager", "", true},
		{"decided by empty", "Q", "A", "", "", true},
		{"blank question", "   ", "A", "user", "", true},
		{"empty question", "", "A", "user", "", true},
		{"blank answer", "Q", "\t\n", "user", "", true},
		{"question of 2001 runes", long(2001), "A", "user", "", true},
		{"answer of 2001 runes", "Q", long(2001), "user", "", true},
		{"why of 1001 runes", "Q", "A", "user", long(1001), true},
		{"question of 2000 runes", long(2000), "A", "user", "", false},
		{"answer of 2000 runes", "Q", long(2000), "user", "", false},
		{"why of 1000 runes", "Q", "A", "architect", long(1000), false},
		{"2000 two-byte runes", strings.Repeat("é", 2000), "A", "user", "", false},
	}
	var accepted int
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := l.AddDecision(tt.question, tt.answer, tt.by, tt.why)
			if tt.wantErr {
				if err == nil {
					t.Fatal("AddDecision: no error, want one")
				}
				return
			}
			if err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
			accepted++
		})
	}
	got, err := l.Decisions()
	if err != nil || len(got) != accepted {
		t.Fatalf("rows = %d, %v; want %d accepted and no refused row", len(got), err, accepted)
	}
}

// TestDecisionsOlderReadOnlyLedger: a read-only ledger at v4 has no decisions
// table. Decisions answers none without error, AddDecision fails, and the file
// stays byte-identical with no table created.
func TestDecisionsOlderReadOnlyLedger(t *testing.T) {
	path := writeV4Ledger(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v4: %v", err)
	}
	got, err := l.Decisions()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Decisions on v4 = %v, %v; want an empty slice and no error", got, err)
	}
	if _, err := l.AddDecision("Q", "A", "user", ""); err == nil {
		t.Error("AddDecision through a read-only ledger: no error")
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
	if tableExists(t, path, "decisions") {
		t.Fatal("a read-only open created the decisions table")
	}
}

// TestAddDecisionDelegate: a decision recorded by a delegate keeps that
// decider, and an unknown decider is refused with the three-value text.
func TestAddDecisionDelegate(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.AddDecision("Q", "A", "delegate", "")
	if err != nil {
		t.Fatalf("AddDecision by delegate: %v", err)
	}
	got, err := l.Decisions()
	if err != nil || len(got) != 1 || got[0].ID != id || got[0].DecidedBy != "delegate" {
		t.Fatalf("decisions = %+v, %v; want one row by delegate", got, err)
	}
	if _, err := l.AddDecision("Q2", "A2", "pm", ""); err == nil || !strings.Contains(err.Error(), "decided-by must be user, architect or delegate") {
		t.Fatalf("AddDecision by pm error = %v, want the decided-by message", err)
	}
}

// TestQuestionTooLongNamesWhy pins the refusal's advice, and that following it
// works (GitHub issue #48).
func TestQuestionTooLongNamesWhy(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	const want = "question is 2912 characters; the limit is 2000: put the rest in --why (up to 1000)"
	const wantOpen = "question is 2912 characters; the limit is 2000: put the rest in --details (up to 8000)"
	text := strings.Repeat("q", 2912)
	if _, err := l.AddDecision(text, "A", "user", ""); err == nil || err.Error() != want {
		t.Errorf("AddDecision = %v, want %q", err, want)
	}
	if _, err := l.AddOpenDecision(text, ""); err == nil || err.Error() != wantOpen {
		t.Errorf("AddOpenDecision = %v, want %q", err, wantOpen)
	}
	if _, err := l.AddOpenDecision(text[:2000], text[2000:]); err != nil {
		t.Errorf("AddOpenDecision with the rest in why: %v", err)
	}
}
