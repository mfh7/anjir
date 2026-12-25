package ledger

import (
	"context"
	"database/sql"
	"fmt"
)

// schemaV1 is the first schema: the four tables. It is frozen; later changes
// are migration steps below, so a database created by an earlier anjir2 gets
// exactly the change it lacks.
const schemaV1 = `
CREATE TABLE IF NOT EXISTS tasks (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	tier TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	branch TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT
);

CREATE TABLE IF NOT EXISTS runs (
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

CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task TEXT NOT NULL,
	time TEXT NOT NULL,
	kind TEXT NOT NULL,
	line TEXT NOT NULL,
	FOREIGN KEY (task) REFERENCES tasks(id)
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

// steps[i] upgrades a ledger from PRAGMA user_version i to i+1. A new
// database starts at 0 and runs every step; a database at version n runs
// steps[n:]. Add a step to the end; never edit one that shipped.
var steps = []string{
	schemaV1,
	// v2: the stored diffstat of a task's branch, kept after the branch is gone.
	`ALTER TABLE tasks ADD COLUMN diffstat TEXT`,
	// v3: the actor name who filled a seat in this run.
	`ALTER TABLE runs ADD COLUMN actor TEXT`,
	// v4: what a resume needs: the request that started the task as opaque
	// JSON, the worktree path, and the pid of the client process that ran it.
	`ALTER TABLE tasks ADD COLUMN request TEXT;
	 ALTER TABLE tasks ADD COLUMN worktree TEXT;
	 ALTER TABLE tasks ADD COLUMN client_pid INTEGER`,
	// v5: the project's decisions, kept as knowledge the architect and the
	// user read back after a context refresh. Rows are added, never edited.
	`CREATE TABLE decisions (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 time TEXT NOT NULL,
	 question TEXT NOT NULL,
	 answer TEXT NOT NULL,
	 decided_by TEXT NOT NULL,
	 why TEXT NOT NULL DEFAULT ''
	)`,
	// v6: open questions. An open decision has no answer yet (answer and
	// decided_by are empty); answering it fills them and records when. Rows
	// from before v6 are answered decisions (open = 0).
	`ALTER TABLE decisions ADD COLUMN open INTEGER NOT NULL DEFAULT 0;
	 ALTER TABLE decisions ADD COLUMN answered_at TEXT`,
	// v7: pushes of the base branch to the remote (anjir2 push). A push belongs
	// to no task, so it has its own table. A row is claimed (pending) before
	// the push runs and finished after it; a pending or ok row marks its
	// approval (a decision id) used, and the unique index lets one approval
	// hold such a row once, even across processes.
	`CREATE TABLE pushes (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 time TEXT NOT NULL,
	 approval INTEGER NOT NULL,
	 sha TEXT NOT NULL,
	 remote TEXT NOT NULL,
	 branch TEXT NOT NULL,
	 state TEXT NOT NULL,
	 error TEXT NOT NULL DEFAULT ''
	);
	 CREATE UNIQUE INDEX pushes_approval_claimed ON pushes(approval) WHERE state IN ('pending', 'ok')`,
	// v8: the decision (id) that backed a run's harness, model or effort
	// override. NULL for a task that had no override.
	`ALTER TABLE tasks ADD COLUMN decision INTEGER`,
	// v9: a push needs no approval for a fast-forward (D-40), so approval may
	// be NULL. SQLite cannot drop NOT NULL, so the table is rebuilt; old rows
	// keep their approval. NULLs are distinct in the partial unique index, so
	// pushes without approval never collide with each other.
	`CREATE TABLE pushes_v9 (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 time TEXT NOT NULL,
	 approval INTEGER,
	 sha TEXT NOT NULL,
	 remote TEXT NOT NULL,
	 branch TEXT NOT NULL,
	 state TEXT NOT NULL,
	 error TEXT NOT NULL DEFAULT ''
	);
	 INSERT INTO pushes_v9 (id, time, approval, sha, remote, branch, state, error)
	  SELECT id, time, approval, sha, remote, branch, state, error FROM pushes;
	 DROP TABLE pushes;
	 ALTER TABLE pushes_v9 RENAME TO pushes;
	 CREATE UNIQUE INDEX pushes_approval_claimed ON pushes(approval) WHERE state IN ('pending', 'ok')`,
	// v10: messages a seat pane could not take because its agent was blocked
	// on a dialog; delivered_at stays NULL until delivery.
	`CREATE TABLE pane_queue (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 pane TEXT NOT NULL,
	 seat TEXT NOT NULL,
	 text TEXT NOT NULL,
	 queued_at TEXT NOT NULL,
	 delivered_at TEXT
	)`,
	// v11: where a run came from: a flow run, or a seat opened by hand.
	`ALTER TABLE runs ADD COLUMN origin TEXT NOT NULL DEFAULT 'flow'`,
	// v12: gate runs: the project's gate command against one base tip. A row
	// is running while its process lives; pass and fail are final.
	`CREATE TABLE IF NOT EXISTS gates (
	 id INTEGER PRIMARY KEY,
	 sha TEXT NOT NULL,
	 status TEXT NOT NULL,
	 pid INTEGER NOT NULL,
	 started_at TEXT NOT NULL,
	 ended_at TEXT,
	 detail TEXT
	)`,
	// v13: indexes for the per-task reads. Events and Runs select by task once
	// per task on every board frame; without an index each one scans the whole
	// table (BOARDCPU: about 1 s a frame on a ledger of 846 tasks).
	`CREATE INDEX IF NOT EXISTS events_task ON events(task, id);
	 CREATE INDEX IF NOT EXISTS runs_task ON runs(task, id)`,
	// v14: one locked goal per repository and its checks. The partial unique
	// index keeps at most one active goal; ended goals are unlimited. Every
	// statement uses IF NOT EXISTS because a test may lower user_version on a
	// ledger that already carries these tables.
	`CREATE TABLE IF NOT EXISTS goals (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 set_at TEXT NOT NULL,
	 target TEXT NOT NULL,
	 set_decision INTEGER NOT NULL,
	 evidence TEXT NOT NULL DEFAULT '',
	 accept TEXT NOT NULL DEFAULT '',
	 state TEXT NOT NULL,
	 ended_at TEXT,
	 end_decision INTEGER NOT NULL DEFAULT 0
	);
	 CREATE TABLE IF NOT EXISTS goal_checks (
	 id INTEGER PRIMARY KEY AUTOINCREMENT,
	 goal INTEGER NOT NULL,
	 time TEXT NOT NULL,
	 task TEXT NOT NULL DEFAULT '',
	 sha TEXT NOT NULL,
	 result TEXT NOT NULL,
	 value TEXT NOT NULL,
	 detail TEXT NOT NULL DEFAULT ''
	 );
	 CREATE UNIQUE INDEX IF NOT EXISTS goals_one_active ON goals(state) WHERE state = 'active'`,
}

// stepGates is the version that adds the gates table.
const stepGates = 12

// stepRunOrigin is the version that adds runs.origin. It is applied by
// ensureRunOrigin, which adds the column only when it is missing.
const stepRunOrigin = 11

// migrate brings the ledger up to the latest version in one write transaction.
// A database already at the latest version is left alone without taking the
// write lock. Otherwise the transaction takes the lock first (BEGIN IMMEDIATE)
// and reads the version again, so two processes opening the same old database
// cannot both run the steps: the second one waits for the lock, then finds the
// database already at the latest version.
func migrate(db *sql.DB) error {
	ctx := context.Background()
	if version, err := schemaVersion(ctx, db); err != nil {
		return err
	} else if version >= len(steps) {
		return nil
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("get connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	version, err := schemaVersion(ctx, conn)
	if err != nil {
		return err
	}
	if version >= len(steps) {
		// Another process migrated while this one waited for the lock.
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		committed = true
		return nil
	}
	for v := max(version, 0); v < len(steps); v++ {
		if err := applyStep(ctx, conn, v); err != nil {
			return fmt.Errorf("apply migration to version %d: %w", v+1, err)
		}
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", len(steps))); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	committed = true
	return nil
}

// applyStep runs steps[i]. The origin step adds its column only when it is
// missing: SQLite cannot add a column conditionally, and a test fixture may set
// an older user_version on a database that already carries it.
func applyStep(ctx context.Context, conn *sql.Conn, i int) error {
	if i == stepRunOrigin-1 {
		return ensureRunOrigin(ctx, conn)
	}
	_, err := conn.ExecContext(ctx, steps[i])
	return err
}

// ensureRunOrigin adds runs.origin when it is missing.
func ensureRunOrigin(ctx context.Context, conn *sql.Conn) error {
	var found int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info('runs') WHERE name = 'origin'").Scan(&found); err != nil {
		return fmt.Errorf("read the runs columns: %w", err)
	}
	if found > 0 {
		return nil
	}
	if _, err := conn.ExecContext(ctx, "ALTER TABLE runs ADD COLUMN origin TEXT NOT NULL DEFAULT 'flow'"); err != nil {
		return fmt.Errorf("add runs.origin: %w", err)
	}
	return nil
}

// queryer is what schemaVersion reads from: a pool or one connection.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// schemaVersion reads PRAGMA user_version.
func schemaVersion(ctx context.Context, q queryer) (int, error) {
	var version int
	if err := q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("get user_version: %w", err)
	}
	return version, nil
}
