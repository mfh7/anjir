package ledger

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// schemaV1Frozen is the schema of anjir2 before the diffstat column, copied
// by hand. It must not follow schemaV1: this test proves that a database
// written by the previous release still opens and migrates.
const schemaV1Frozen = `
CREATE TABLE tasks (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	tier TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	branch TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT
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
INSERT INTO tasks (id, title, tier, status, branch, created_at) VALUES ('T-1', 'Old task', 'one-shot', 'done', 't/1-old', '2026-11-08T10:00:00Z');
INSERT INTO runs (task, role, harness, model, pane, status, started_at) VALUES ('T-1', 'worker', 'pi', 'glm', 'p1', 'done', '2026-11-08T10:00:00Z');
PRAGMA user_version=1;
`

// TestMigrateFromV1Database opens a database written by the previous schema:
// the old rows survive, the new column is empty, and the version moves to the
// latest.
func TestMigrateFromV1Database(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV1Frozen); err != nil {
		raw.Close()
		t.Fatalf("create v1 database: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v1 database: %v", err)
	}
	defer l.Close()

	task, err := l.Task("T-1")
	if err != nil {
		t.Fatalf("Task after migration: %v", err)
	}
	if task.Title != "Old task" || task.Branch != "t/1-old" || task.Diffstat != "" {
		t.Fatalf("migrated task = %+v", task)
	}
	runs, err := l.Runs("T-1")
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs after migration = %d, %v", len(runs), err)
	}

	if err := l.SetDiffstat("T-1", " 1 file changed"); err != nil {
		t.Fatalf("SetDiffstat on migrated database: %v", err)
	}
	task, err = l.Task("T-1")
	if err != nil || task.Diffstat != " 1 file changed" {
		t.Fatalf("diffstat after migration = %q, %v", task.Diffstat, err)
	}

	var version int
	if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) {
		t.Fatalf("user_version = %d, want %d", version, len(steps))
	}
}

// schemaV2Frozen is the schema at v2 (with diffstat, without actor).
const schemaV2Frozen = `
CREATE TABLE tasks (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	tier TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	branch TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT,
	diffstat TEXT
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
INSERT INTO tasks (id, title, tier, status, branch, created_at, diffstat) VALUES ('T-1', 'Old task', 'one-shot', 'done', 't/1-old', '2026-11-08T10:00:00Z', '1 file changed');
INSERT INTO runs (task, role, harness, model, pane, status, started_at) VALUES ('T-1', 'code-writer', 'pi', 'glm', 'p1', 'done', '2026-11-08T10:00:00Z');
PRAGMA user_version=2;
`

// TestMigrateFromV2Database opens a database at v2 (diffstat, no actor) and
// checks that the actor column is added and existing rows read as empty.
func TestMigrateFromV2Database(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV2Frozen); err != nil {
		raw.Close()
		t.Fatalf("create v2 database: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v2 database: %v", err)
	}
	defer l.Close()

	task, err := l.Task("T-1")
	if err != nil {
		t.Fatalf("Task after migration: %v", err)
	}
	if task.Diffstat != "1 file changed" {
		t.Fatalf("migrated task diffstat = %q, want %q", task.Diffstat, "1 file changed")
	}
	runs, err := l.Runs("T-1")
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs after migration = %d, %v", len(runs), err)
	}
	if runs[0].Actor.Valid {
		t.Fatalf("migrated run actor = %q, want empty", runs[0].Actor.String)
	}

	// Test that StartRun with actor works after migration
	runID, err := l.StartRun("T-1", "code-reviewer", "claude", "sonnet", "p2", "Sule")
	if err != nil {
		t.Fatalf("StartRun after migration: %v", err)
	}
	runs, err = l.Runs("T-1")
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs after StartRun = %d, %v", len(runs), err)
	}
	if !runs[1].Actor.Valid || runs[1].Actor.String != "Sule" {
		t.Fatalf("new run actor = %q, want Sule", runs[1].Actor.String)
	}
	_ = runID

	var version int
	if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) {
		t.Fatalf("user_version = %d, want %d", version, len(steps))
	}
}

// TestSetDiffstatRoundTrip pins the stored diffstat: empty for a new task,
// set and read back through Task and Tasks, and replaced by a later write.
func TestSetDiffstatRoundTrip(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Diff", "one-shot", "t/1-diff")
	if err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Task(id); task.Diffstat != "" {
		t.Fatalf("new task diffstat = %q, want empty", task.Diffstat)
	}

	const stat = " a.txt | 2 ++\n 1 file changed, 2 insertions(+)"
	if err := l.SetDiffstat(id, stat); err != nil {
		t.Fatalf("SetDiffstat: %v", err)
	}
	task, err := l.Task(id)
	if err != nil || task.Diffstat != stat {
		t.Fatalf("Task diffstat = %q, %v; want %q", task.Diffstat, err, stat)
	}
	tasks, err := l.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Diffstat != stat {
		t.Fatalf("Tasks diffstat = %+v, %v", tasks, err)
	}

	if err := l.SetDiffstat(id, "replaced"); err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Task(id); task.Diffstat != "replaced" {
		t.Fatalf("replaced diffstat = %q", task.Diffstat)
	}
}

// TestMigrateAddsRunOrigin: a runs table from before schema v11 gains the
// origin column, and its existing rows read as flow runs.
func TestMigrateAddsRunOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV1Frozen); err != nil {
		raw.Close()
		t.Fatalf("create old database: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open old database: %v", err)
	}
	defer l.Close()

	runs, err := l.Runs("T-1")
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v; want one", runs, err)
	}
	if runs[0].Origin != OriginFlow {
		t.Fatalf("origin = %q, want %q", runs[0].Origin, OriginFlow)
	}
	id, err := l.StartHandRun("T-1", "code-reviewer", "pi", "m1", "p9", "")
	if err != nil {
		t.Fatalf("StartHandRun after migration: %v", err)
	}
	if id == 0 {
		t.Fatal("StartHandRun returned no id")
	}
}
