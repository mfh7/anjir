package ledger

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// schemaV3Frozen is the schema at v3 (diffstat and actor, no resume columns),
// copied by hand. It must not follow schemaV1: this test proves that a
// database written by the previous release still opens and migrates.
const schemaV3Frozen = `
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
INSERT INTO tasks (id, title, tier, status, branch, created_at, diffstat) VALUES ('T-1', 'Old task', 'one-shot', 'working', 't/1-old', '2026-11-08T10:00:00Z', '1 file changed');
INSERT INTO runs (task, role, harness, model, pane, status, started_at, actor) VALUES ('T-1', 'code-writer', 'pi', 'glm', 'p1', 'running', '2026-11-08T10:00:00Z', 'Sule');
PRAGMA user_version=3;
`

// writeV3 creates a database at path with the v3 schema and one task.
func writeV3(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(schemaV3Frozen); err != nil {
		t.Fatalf("create v3 database: %v", err)
	}
}

// TestMigrateFromV3Database opens a database written at v3: the old rows
// survive, the three resume columns read as not set, the version moves to the
// latest, and a second open (the migration run twice) is harmless.
func TestMigrateFromV3Database(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.db")
	writeV3(t, path)

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v3 database: %v", err)
	}

	task, err := l.Task("T-1")
	if err != nil {
		t.Fatalf("Task after migration: %v", err)
	}
	if task.Title != "Old task" || task.Diffstat != "1 file changed" {
		t.Fatalf("migrated task = %+v", task)
	}
	if request, worktree, ok, err := l.TaskRequest("T-1"); err != nil || ok || request != "" || worktree != "" {
		t.Fatalf("TaskRequest on a v3 row = %q, %q, %v, %v; want not set", request, worktree, ok, err)
	}
	if pid, ok, err := l.ClientPID("T-1"); err != nil || ok || pid != 0 {
		t.Fatalf("ClientPID on a v3 row = %d, %v, %v; want not set", pid, ok, err)
	}

	if err := l.SetTaskRequest("T-1", `{"Title":"Old task"}`, "/wt/T-1"); err != nil {
		t.Fatalf("SetTaskRequest after migration: %v", err)
	}
	if err := l.SetClientPID("T-1", 4242); err != nil {
		t.Fatalf("SetClientPID after migration: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// The migration runs again on the same file: it must change nothing.
	l, err = Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer l.Close()
	if request, worktree, ok, err := l.TaskRequest("T-1"); err != nil || !ok || request != `{"Title":"Old task"}` || worktree != "/wt/T-1" {
		t.Fatalf("TaskRequest after second open = %q, %q, %v, %v", request, worktree, ok, err)
	}
	if pid, ok, err := l.ClientPID("T-1"); err != nil || !ok || pid != 4242 {
		t.Fatalf("ClientPID after second open = %d, %v, %v", pid, ok, err)
	}

	var version int
	if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) {
		t.Fatalf("user_version = %d, want %d", version, len(steps))
	}
	for _, column := range []string{"request", "worktree", "client_pid"} {
		var n int
		if err := l.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = ?", column).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("tasks.%s columns = %d, want 1", column, n)
		}
	}
}

// TestTaskRequestRoundTrip pins the stored request: not set for a new task,
// set and read back, and replaced by a later write.
func TestTaskRequestRoundTrip(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Resume", "one-shot", "t/1-resume")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := l.TaskRequest(id); err != nil || ok {
		t.Fatalf("new task request = %v, %v; want not set", ok, err)
	}

	if err := l.SetTaskRequest(id, `{"Title":"Resume"}`, "/wt/T-1"); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	request, worktree, ok, err := l.TaskRequest(id)
	if err != nil || !ok || request != `{"Title":"Resume"}` || worktree != "/wt/T-1" {
		t.Fatalf("TaskRequest = %q, %q, %v, %v", request, worktree, ok, err)
	}

	if err := l.SetTaskRequest(id, `{"Title":"Replaced"}`, "/wt/T-2"); err != nil {
		t.Fatalf("SetTaskRequest again: %v", err)
	}
	request, worktree, ok, err = l.TaskRequest(id)
	if err != nil || !ok || request != `{"Title":"Replaced"}` || worktree != "/wt/T-2" {
		t.Fatalf("replaced TaskRequest = %q, %q, %v, %v", request, worktree, ok, err)
	}
}

// TestSetTaskRequestRefusals: an empty id, empty JSON and an unknown task are
// all refused, and nothing is written.
func TestSetTaskRequestRefusals(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Resume", "one-shot", "t/1-resume")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ id, request string }{
		"empty id":    {"", `{"Title":"x"}`},
		"empty JSON":  {id, ""},
		"unknown id":  {"T-99", `{"Title":"x"}`},
		"empty both":  {"", ""},
		"unknown id2": {"T-0", `{}`},
	}
	for name, c := range cases {
		if err := l.SetTaskRequest(c.id, c.request, "/wt"); err == nil {
			t.Errorf("%s: SetTaskRequest: no error", name)
		}
	}
	if _, _, ok, err := l.TaskRequest(id); err != nil || ok {
		t.Fatalf("refused writes left a request: %v, %v", ok, err)
	}
}

// TestTaskRequestRefusals: an empty id and an unknown task are refused.
func TestTaskRequestRefusals(t *testing.T) {
	l := openTestLedger(t)
	if _, _, _, err := l.TaskRequest(""); err == nil {
		t.Error("TaskRequest with an empty id: no error")
	}
	if _, _, _, err := l.TaskRequest("T-99"); err == nil {
		t.Error("TaskRequest of an unknown task: no error")
	}
}

// TestClientPIDRoundTrip pins the stored client pid: not set for a new task,
// set and read back, and replaced by a later write.
func TestClientPIDRoundTrip(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Resume", "one-shot", "t/1-resume")
	if err != nil {
		t.Fatal(err)
	}
	if pid, ok, err := l.ClientPID(id); err != nil || ok || pid != 0 {
		t.Fatalf("new task client pid = %d, %v, %v; want not set", pid, ok, err)
	}
	if err := l.SetClientPID(id, 4242); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if pid, ok, err := l.ClientPID(id); err != nil || !ok || pid != 4242 {
		t.Fatalf("ClientPID = %d, %v, %v", pid, ok, err)
	}
	if err := l.SetClientPID(id, 7); err != nil {
		t.Fatalf("SetClientPID again: %v", err)
	}
	if pid, ok, err := l.ClientPID(id); err != nil || !ok || pid != 7 {
		t.Fatalf("replaced ClientPID = %d, %v, %v", pid, ok, err)
	}
}

// TestSetClientPIDRefusals: an empty id, a pid that is not positive and an
// unknown task are all refused, and nothing is written.
func TestSetClientPIDRefusals(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Resume", "one-shot", "t/1-resume")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		id  string
		pid int
	}{
		"empty id":   {"", 4242},
		"zero pid":   {id, 0},
		"negative":   {id, -1},
		"unknown id": {"T-99", 4242},
	}
	for name, c := range cases {
		if err := l.SetClientPID(c.id, c.pid); err == nil {
			t.Errorf("%s: SetClientPID: no error", name)
		}
	}
	if _, ok, err := l.ClientPID(id); err != nil || ok {
		t.Fatalf("refused writes left a pid: %v, %v", ok, err)
	}
}

// TestClientPIDRefusals: an empty id and an unknown task are refused.
func TestClientPIDRefusals(t *testing.T) {
	l := openTestLedger(t)
	if _, _, err := l.ClientPID(""); err == nil {
		t.Error("ClientPID with an empty id: no error")
	}
	if _, _, err := l.ClientPID("T-99"); err == nil {
		t.Error("ClientPID of an unknown task: no error")
	}
}

// TestLegacyReadOnlyResumeGetters: a read-only ledger at v3 has no resume
// columns, so an existing task reads as not set, but an unknown task and an
// empty id are still refused, exactly as on a current schema.
func TestLegacyReadOnlyResumeGetters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.db")
	writeV3(t, path)
	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v3: %v", err)
	}
	defer l.Close()

	if request, worktree, ok, err := l.TaskRequest("T-1"); err != nil || ok || request != "" || worktree != "" {
		t.Fatalf("TaskRequest on a v3 row = %q, %q, %v, %v; want not set", request, worktree, ok, err)
	}
	if pid, ok, err := l.ClientPID("T-1"); err != nil || ok || pid != 0 {
		t.Fatalf("ClientPID on a v3 row = %d, %v, %v; want not set", pid, ok, err)
	}

	if _, _, _, err := l.TaskRequest("T-999"); err == nil {
		t.Error("TaskRequest of an unknown task on a v3 ledger: no error")
	}
	if _, _, err := l.ClientPID("T-999"); err == nil {
		t.Error("ClientPID of an unknown task on a v3 ledger: no error")
	}
	if _, _, _, err := l.TaskRequest(""); err == nil {
		t.Error("TaskRequest with an empty id on a v3 ledger: no error")
	}
	if _, _, err := l.ClientPID(""); err == nil {
		t.Error("ClientPID with an empty id on a v3 ledger: no error")
	}
}

// TestClaimClientPID is the ownership compare-and-swap: the first claim from
// the stored pid wins, a second claim from the same stale pid loses, a claim
// from the pid the winner wrote wins again, and a NULL pid is claimed from 0.
func TestClaimClientPID(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	id, err := l.NewTask("claim", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetClientPID(id, 100); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}

	won, err := l.ClaimClientPID(id, 100, 200)
	if err != nil || !won {
		t.Fatalf("first claim = %v, %v; want true", won, err)
	}
	won, err = l.ClaimClientPID(id, 100, 300)
	if err != nil || won {
		t.Fatalf("stale claim = %v, %v; want false and no error", won, err)
	}
	if pid, _, _ := l.ClientPID(id); pid != 200 {
		t.Fatalf("ClientPID = %d, want the winner's 200", pid)
	}
	won, err = l.ClaimClientPID(id, 200, 300)
	if err != nil || !won {
		t.Fatalf("claim from the winner's pid = %v, %v; want true", won, err)
	}

	// A task that never recorded a pid is claimed from 0, which matches NULL.
	bare, err := l.NewTask("bare", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	won, err = l.ClaimClientPID(bare, 0, 400)
	if err != nil || !won {
		t.Fatalf("claim of a NULL pid = %v, %v; want true", won, err)
	}
	if pid, ok, _ := l.ClientPID(bare); !ok || pid != 400 {
		t.Fatalf("ClientPID = %d, %v; want 400", pid, ok)
	}

	if _, err := l.ClaimClientPID("T-404", 100, 200); err == nil {
		t.Fatal("claim of an unknown task: want an error")
	}
	if _, err := l.ClaimClientPID(id, 300, 0); err == nil {
		t.Fatal("claim to a non-positive pid: want an error")
	}
	if _, err := l.ClaimClientPID("", 300, 200); err == nil {
		t.Fatal("claim of an empty id: want an error")
	}
}

// TestClaimTask: the pid and the status are compared and written together, so
// a stale pid or status loses and a NULL pid is claimed from 0.
func TestClaimTask(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	id, err := l.NewTask("claim", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetClientPID(id, 100); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	won, err := l.ClaimTask(id, 100, 200, "stopped")
	if err != nil || !won {
		t.Fatalf("first claim = %v, %v; want true", won, err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "working" {
		t.Fatalf("status after the claim = %q, want working", task.Status)
	}
	if task.FinishedAt.Valid {
		t.Fatalf("finished_at = %q after the claim, want unset", task.FinishedAt.String)
	}
	if pid, _, _ := l.ClientPID(id); pid != 200 {
		t.Fatalf("ClientPID = %d, want the winner's 200", pid)
	}

	won, err = l.ClaimTask(id, 100, 300, "stopped")
	if err != nil || won {
		t.Fatalf("stale claim = %v, %v; want false and no error", won, err)
	}
	won, err = l.ClaimTask(id, 100, 300, "working")
	if err != nil || won {
		t.Fatalf("claim on the old pid = %v, %v; want false and no error", won, err)
	}
	won, err = l.ClaimTask(id, 200, 300, "stopped")
	if err != nil || won {
		t.Fatalf("claim on the old status = %v, %v; want false and no error", won, err)
	}

	// A task that never recorded a pid is claimed from 0, which matches NULL.
	bare, err := l.NewTask("bare", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(bare, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	won, err = l.ClaimTask(bare, 0, 400, "stopped")
	if err != nil || !won {
		t.Fatalf("claim of a NULL pid = %v, %v; want true", won, err)
	}
	if pid, ok, _ := l.ClientPID(bare); !ok || pid != 400 {
		t.Fatalf("ClientPID = %d, %v; want 400", pid, ok)
	}

	if _, err := l.ClaimTask("T-404", 100, 200, "stopped"); err == nil {
		t.Fatal("claim of an unknown task: want an error")
	}
	if _, err := l.ClaimTask(id, 200, 0, "stopped"); err == nil {
		t.Fatal("claim to a non-positive pid: want an error")
	}
	if _, err := l.ClaimTask("", 200, 300, "stopped"); err == nil {
		t.Fatal("claim of an empty id: want an error")
	}
	if _, err := l.ClaimTask(id, 200, 300, ""); err == nil {
		t.Fatal("claim with an empty status: want an error")
	}
}
