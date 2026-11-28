package ledger

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// TestTaskIndexesServeTaskReads: a ledger at v12 gains the two task indexes when
// it is opened, and the per-task reads of Events and Runs (their own select
// lists, ledger.go:331 and :358) search them instead of scanning the table.
func TestTaskIndexesServeTaskReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`DROP INDEX IF EXISTS events_task; DROP INDEX IF EXISTS runs_task; PRAGMA user_version=12`); err != nil {
		raw.Close()
		t.Fatalf("make a v12 ledger: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err = Open(path)
	if err != nil {
		t.Fatalf("Open the v12 ledger: %v", err)
	}
	defer l.Close()
	for _, tc := range []struct{ query, index string }{
		{"SELECT id, task, time, kind, line FROM events WHERE task = ? ORDER BY id", "events_task"},
		{"SELECT " + l.runSelect() + " FROM runs WHERE task = ? ORDER BY id", "runs_task"},
	} {
		rows, err := l.db.Query("EXPLAIN QUERY PLAN "+tc.query, "T-1")
		if err != nil {
			t.Fatalf("explain %q: %v", tc.query, err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		if got := strings.Join(plan, "; "); !strings.HasPrefix(got, "SEARCH ") || !strings.Contains(got, "INDEX "+tc.index+" (task=?)") {
			t.Errorf("plan of %q = %q, want a SEARCH with INDEX %s (task=?)", tc.query, got, tc.index)
		}
	}
}
