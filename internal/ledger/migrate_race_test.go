package ledger

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// writeV1 creates a database at path with the schema of v2 (diffstat, no actor)
// and one task, at user_version 2.
func writeV1(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(schemaV2Frozen); err != nil {
		t.Fatalf("create v2 database: %v", err)
	}
}

// assertLatestSchema checks that the database is at the latest version, has
// the diffstat column exactly once, the actor column exactly once, and still
// holds its one task row.
func assertLatestSchema(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var version, diffstatCols, actorCols, requestCols, worktreeCols, pidCols, tasks int
	if err := raw.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := raw.QueryRow("SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = 'diffstat'").Scan(&diffstatCols); err != nil {
		t.Fatal(err)
	}
	if err := raw.QueryRow("SELECT COUNT(*) FROM pragma_table_info('runs') WHERE name = 'actor'").Scan(&actorCols); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		into *int
	}{
		{"request", &requestCols},
		{"worktree", &worktreeCols},
		{"client_pid", &pidCols},
	} {
		if err := raw.QueryRow("SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = ?", c.name).Scan(c.into); err != nil {
			t.Fatal(err)
		}
	}
	if err := raw.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&tasks); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) || diffstatCols != 1 || actorCols != 1 || requestCols != 1 || worktreeCols != 1 || pidCols != 1 || tasks != 1 {
		t.Fatalf("schema: user_version=%d (want %d), diffstat=%d, actor=%d, request=%d, worktree=%d, client_pid=%d (want 1 each), tasks=%d (want 1)",
			version, len(steps), diffstatCols, actorCols, requestCols, worktreeCols, pidCols, tasks)
	}
}

// TestConcurrentOpenMigratesOnce opens the same v1 database from many
// goroutines at once, in several fresh databases. Every Open must succeed and
// each migration must run once: without the write lock taken before the
// version is read, two of them read v1 and both add the diffstat column, or
// one fails with "database is locked".
func TestConcurrentOpenMigratesOnce(t *testing.T) {
	const rounds, n = 5, 16
	for round := range rounds {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("race-%d.db", round))
		writeV1(t, path)

		var wg sync.WaitGroup
		errs := make(chan error, n)
		start := make(chan struct{})
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				l, err := Open(path)
				if err != nil {
					errs <- err
					return
				}
				errs <- l.Close()
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Errorf("round %d: concurrent Open: %v", round, err)
			}
		}
		assertLatestSchema(t, path)
	}
}

// openHelperEnv names the database the helper process opens; openHelperGo is
// a file whose appearance releases every helper at once.
const (
	openHelperEnv = "ANJIR2_LEDGER_OPEN_PATH"
	openHelperGo  = "ANJIR2_LEDGER_OPEN_GO"
)

// TestOpenHelperProcess is run by TestConcurrentOpenAcrossProcesses in child
// processes. Run on its own it is skipped.
func TestOpenHelperProcess(t *testing.T) {
	path := os.Getenv(openHelperEnv)
	if path == "" {
		t.Skip("helper for TestConcurrentOpenAcrossProcesses")
	}
	goFile := os.Getenv(openHelperGo)
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(goFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper never released")
		}
		time.Sleep(time.Millisecond)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open in helper process: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close in helper process: %v", err)
	}
}

// TestConcurrentOpenAcrossProcesses starts several test binaries that open
// the same v1 database at the same moment. Each must succeed, and the schema
// must be at the latest version exactly once.
func TestConcurrentOpenAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "procs.db")
	goFile := filepath.Join(dir, "go")
	writeV1(t, path)

	const procs = 4
	cmds := make([]*exec.Cmd, procs)
	outs := make([]*childOutput, procs)
	for i := range procs {
		outs[i] = &childOutput{}
		cmd := exec.Command(os.Args[0], "-test.run=^TestOpenHelperProcess$")
		cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%s", openHelperEnv, path), fmt.Sprintf("%s=%s", openHelperGo, goFile))
		cmd.Stdout = outs[i]
		cmd.Stderr = outs[i]
		cmds[i] = cmd
	}
	for i, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			t.Fatalf("start helper %d: %v", i, err)
		}
	}
	if err := os.WriteFile(goFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("helper %d: %v\n%s", i, err, outs[i].String())
		}
	}
	assertLatestSchema(t, path)
}

// childOutput collects a child process's output.
type childOutput struct {
	mu  sync.Mutex
	buf []byte
}

func (o *childOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf = append(o.buf, p...)
	return len(p), nil
}

func (o *childOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return string(o.buf)
}

// TestNegativeUserVersionInitialises pins that a version below 1 is treated
// as a new database, as the earlier code did, and does not panic.
func TestNegativeUserVersionInitialises(t *testing.T) {
	path := filepath.Join(t.TempDir(), "neg.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("PRAGMA user_version=-1"); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open with user_version -1: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	var version int
	raw, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if err := raw.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) {
		t.Fatalf("user_version = %d, want %d", version, len(steps))
	}
}

// TestRunBoundariesKeepFraction pins that StartRun and EndRun store run times
// with sub-second precision: a whole-second end would drop a call written in
// the last fraction of the run.
func TestRunBoundariesKeepFraction(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("Fraction", "one-shot", "t/1-fraction")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(id, "worker", "pi", "glm", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v", len(runs), err)
	}
	for name, s := range map[string]string{"started_at": runs[0].StartedAt, "ended_at": runs[0].EndedAt.String} {
		if !strings.Contains(s, ".") {
			t.Errorf("%s = %q, want sub-second precision", name, s)
		}
		if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
			t.Errorf("%s = %q does not parse: %v", name, s, err)
		}
	}
}
