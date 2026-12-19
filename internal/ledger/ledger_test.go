package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// openTestLedger opens a fresh ledger in a temporary directory that is closed
// automatically when the test ends.
func openTestLedger(t *testing.T) *Ledger {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func TestOpen(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	// Verify file exists
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Database file not created: %v", err)
	}
}

func TestOpenCreatesDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "subdir", "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	// Verify directory and file exist
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Database file not created: %v", err)
	}
}

func TestNewTask(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	// Create first task
	id1, err := l.NewTask("First task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if id1 != "T-1" {
		t.Errorf("Expected T-1, got %s", id1)
	}

	// Create second task
	id2, err := l.NewTask("Second task", "reviewed", "rig/T-2")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if id2 != "T-2" {
		t.Errorf("Expected T-2, got %s", id2)
	}
}

func TestSetStatus(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	id, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Test valid status transitions
	for _, status := range []string{"working", "review", "open", "ready"} {
		if err := l.SetStatus(id, status); err != nil {
			t.Errorf("SetStatus(%q) failed: %v", status, err)
		}
	}

	// Test done status sets finished_at
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus(done) failed: %v", err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if !task.FinishedAt.Valid {
		t.Error("finished_at not set for done status")
	}

	// Test invalid status
	if err := l.SetStatus(id, "invalid"); err == nil {
		t.Error("SetStatus(invalid) should fail")
	}
}

// TestSetStatusFinishedAtBoundaries pins which statuses set finished_at: only
// done and stopped do; the open states, ready included, keep it unset.
func TestSetStatusFinishedAtBoundaries(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Finished-at boundaries", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	for _, status := range []string{"working", "review", "open", "ready"} {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus(%q) failed: %v", status, err)
		}
		task, err := l.Task(id)
		if err != nil {
			t.Fatalf("Task failed: %v", err)
		}
		if task.FinishedAt.Valid {
			t.Errorf("finished_at set for status %q; want unset", status)
		}
	}

	for _, status := range []string{"done", "stopped"} {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus(%q) failed: %v", status, err)
		}
		task, err := l.Task(id)
		if err != nil {
			t.Fatalf("Task failed: %v", err)
		}
		if !task.FinishedAt.Valid {
			t.Errorf("finished_at not set for status %q", status)
		}
	}
}

// TestMigrationsNotReappliedAtCurrentVersion pins that Open does not re-run the
// schema when user_version is already current: a table dropped behind the ledger's
// back stays missing after a reopen.
func TestMigrationsNotReappliedAtCurrentVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	id, err := l.NewTask("Migrated task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Damage one table while user_version stays at the current version.
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("raw open failed: %v", err)
	}
	if _, err := raw.Exec("DROP TABLE settings"); err != nil {
		raw.Close()
		t.Fatalf("drop table failed: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("raw close failed: %v", err)
	}

	l2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer l2.Close()

	// The untouched tables still work.
	if _, err := l2.Task(id); err != nil {
		t.Fatalf("Task after reopen failed: %v", err)
	}
	// The dropped table was not silently recreated by a re-run of migrations.
	if _, _, err := l2.Setting("any"); err == nil {
		t.Error("settings table was recreated on reopen at the current user_version; migrations ran again")
	}
}

func TestTaskAndTasks(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	// Create tasks
	_, err = l.NewTask("Task 1", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	_, err = l.NewTask("Task 2", "reviewed", "rig/T-2")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Test Task
	task, err := l.Task("T-1")
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task.Title != "Task 1" {
		t.Errorf("Expected Task 1, got %s", task.Title)
	}
	if task.Tier != "one-shot" {
		t.Errorf("Expected one-shot, got %s", task.Tier)
	}

	// Test Tasks
	tasks, err := l.Tasks()
	if err != nil {
		t.Fatalf("Tasks failed: %v", err)
	}
	if len(tasks) != 2 {
		t.Errorf("Expected 2 tasks, got %d", len(tasks))
	}
}

func TestRuns(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	taskID, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Start runs
	runID1, err := l.StartRun(taskID, "worker", "pi", "qwen3-5-397b", "pane-1", "")
	if err != nil {
		t.Fatalf("StartRun failed: %v", err)
	}

	runID2, err := l.StartRun(taskID, "manager", "claude", "sonnet", "pane-2", "")
	if err != nil {
		t.Fatalf("StartRun failed: %v", err)
	}
	_ = runID2

	// End first run
	if err := l.EndRun(runID1, "success", "completed"); err != nil {
		t.Fatalf("EndRun failed: %v", err)
	}

	// Test Runs
	runs, err := l.Runs(taskID)
	if err != nil {
		t.Fatalf("Runs failed: %v", err)
	}
	if len(runs) != 2 {
		t.Errorf("Expected 2 runs, got %d", len(runs))
	}

	// Verify first run is ended
	if runs[0].Status != "success" {
		t.Errorf("Expected status success, got %s", runs[0].Status)
	}
	if !runs[0].EndedAt.Valid {
		t.Error("ended_at not set")
	}
	if !runs[0].Reason.Valid || runs[0].Reason.String != "completed" {
		t.Errorf("Expected reason completed, got %v", runs[0].Reason)
	}

	// Verify second run is still running
	if runs[1].Status != "running" {
		t.Errorf("Expected status running, got %s", runs[1].Status)
	}
}

func TestEvents(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	taskID, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Add events
	events := []struct {
		kind string
		line string
	}{
		{"tier", "one-shot: fast implementation"},
		{"dispatch", "Dispatched worker to pane-1"},
		{"report", "Worker completed implementation"},
		{"test", "go test ./... passed"},
		{"verdict", "OK: ready to merge"},
	}

	for _, e := range events {
		if err := l.AddEvent(taskID, e.kind, e.line); err != nil {
			t.Fatalf("AddEvent(%q) failed: %v", e.kind, err)
		}
	}

	// A report over 1000 runes is kept whole (GitHub #39)
	longLine := strings.Repeat("a", 1500)
	if err := l.AddEvent(taskID, "report", longLine); err != nil {
		t.Fatalf("AddEvent long line failed: %v", err)
	}

	// Test Events
	taskEvents, err := l.Events(taskID)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	if len(taskEvents) != 6 {
		t.Errorf("Expected 6 events, got %d", len(taskEvents))
	}

	lastEvent := taskEvents[len(taskEvents)-1]
	if lastEvent.Line != longLine {
		t.Errorf("Expected the 1500-rune report whole, got %d runes", len([]rune(lastEvent.Line)))
	}

	// Test invalid kind
	if err := l.AddEvent(taskID, "invalid", "test"); err == nil {
		t.Error("AddEvent with invalid kind should fail")
	}
}

func TestLastEvent(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	taskID, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Test LastEvent on non-existent kind
	_, found, err := l.LastEvent(taskID, "escalate")
	if err != nil {
		t.Fatalf("LastEvent failed: %v", err)
	}
	if found {
		t.Error("LastEvent should not find non-existent event")
	}

	// Add escalate events
	escalateLines := []string{
		"T-1 pane-1: agent idle without report",
		"T-1 pane-1: agent idle after nudge",
		"T-1 pane-1: final escalation",
	}
	for _, line := range escalateLines {
		if err := l.AddEvent(taskID, "escalate", line); err != nil {
			t.Fatalf("AddEvent(escalate) failed: %v", err)
		}
	}

	// Add a watchdog event in between
	if err := l.AddEvent(taskID, "watchdog", "nudge pane-1: continue"); err != nil {
		t.Fatalf("AddEvent(watchdog) failed: %v", err)
	}

	// Test LastEvent returns the last escalate event
	last, found, err := l.LastEvent(taskID, "escalate")
	if err != nil {
		t.Fatalf("LastEvent failed: %v", err)
	}
	if !found {
		t.Error("LastEvent should find escalate event")
	}
	if last != "T-1 pane-1: final escalation" {
		t.Errorf("LastEvent returned %q, want %q", last, "T-1 pane-1: final escalation")
	}

	// Test LastEvent for watchdog kind
	last, found, err = l.LastEvent(taskID, "watchdog")
	if err != nil {
		t.Fatalf("LastEvent failed: %v", err)
	}
	if !found {
		t.Error("LastEvent should find watchdog event")
	}
	if last != "nudge pane-1: continue" {
		t.Errorf("LastEvent(watchdog) returned %q, want %q", last, "nudge pane-1: continue")
	}

	// Test with a second task
	taskID2, err := l.NewTask("Another task", "reviewed", "rig/T-2")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Add different escalate event to second task
	if err := l.AddEvent(taskID2, "escalate", "T-2 pane-2: different escalation"); err != nil {
		t.Fatalf("AddEvent failed: %v", err)
	}

	// LastEvent for task1 should still return task1's event
	last1, _, err := l.LastEvent(taskID, "escalate")
	if err != nil {
		t.Fatalf("LastEvent failed: %v", err)
	}
	if last1 != "T-1 pane-1: final escalation" {
		t.Errorf("LastEvent(task1) returned %q, want %q", last1, "T-1 pane-1: final escalation")
	}

	// LastEvent for task2 should return task2's event
	last2, _, err := l.LastEvent(taskID2, "escalate")
	if err != nil {
		t.Fatalf("LastEvent failed: %v", err)
	}
	if last2 != "T-2 pane-2: different escalation" {
		t.Errorf("LastEvent(task2) returned %q, want %q", last2, "T-2 pane-2: different escalation")
	}
}

func TestSettings(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	// Test Setting on non-existent key
	_, found, err := l.Setting("test_key")
	if err != nil {
		t.Fatalf("Setting failed: %v", err)
	}
	if found {
		t.Error("Setting should not exist")
	}

	// Test SetSetting
	if err := l.SetSetting("test_key", "test_value"); err != nil {
		t.Fatalf("SetSetting failed: %v", err)
	}

	// Test Setting on existing key
	value, found, err := l.Setting("test_key")
	if err != nil {
		t.Fatalf("Setting failed: %v", err)
	}
	if !found {
		t.Error("Setting should exist")
	}
	if value != "test_value" {
		t.Errorf("Expected test_value, got %s", value)
	}

	// Test SetSetting update
	if err := l.SetSetting("test_key", "new_value"); err != nil {
		t.Fatalf("SetSetting update failed: %v", err)
	}

	value, found, err = l.Setting("test_key")
	if err != nil {
		t.Fatalf("Setting failed: %v", err)
	}
	if value != "new_value" {
		t.Errorf("Expected new_value, got %s", value)
	}

	// Test DeleteSetting removes the row.
	if err := l.DeleteSetting("test_key"); err != nil {
		t.Fatalf("DeleteSetting failed: %v", err)
	}
	if _, found, err := l.Setting("test_key"); err != nil || found {
		t.Errorf("Setting after DeleteSetting = %v, %v; want gone", found, err)
	}
	// Deleting a missing key is not an error, and an empty key is refused.
	if err := l.DeleteSetting("test_key"); err != nil {
		t.Errorf("DeleteSetting of a missing key = %v, want nil", err)
	}
	if err := l.DeleteSetting(""); err == nil {
		t.Error("DeleteSetting of the empty key = nil, want a refusal")
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	// Open and close multiple times
	for i := 0; i < 3; i++ {
		l, err := Open(path)
		if err != nil {
			t.Fatalf("Open iteration %d failed: %v", i, err)
		}
		l.Close()
	}

	// Verify database still works
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Final Open failed: %v", err)
	}
	defer l.Close()

	_, err = l.NewTask("Test after reopen", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask after reopen failed: %v", err)
	}
}

func TestReopenPersists(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	// Create task and set status
	l1, err := Open(path)
	if err != nil {
		t.Fatalf("First Open failed: %v", err)
	}

	taskID, err := l1.NewTask("Persistent task", "reviewed", "rig/T-1")
	if err != nil {
		l1.Close()
		t.Fatalf("NewTask failed: %v", err)
	}

	if err := l1.SetStatus(taskID, "working"); err != nil {
		l1.Close()
		t.Fatalf("SetStatus failed: %v", err)
	}

	l1.Close()

	// Reopen and verify
	l2, err := Open(path)
	if err != nil {
		t.Fatalf("Second Open failed: %v", err)
	}
	defer l2.Close()

	task, err := l2.Task(taskID)
	if err != nil {
		t.Fatalf("Task after reopen failed: %v", err)
	}

	if task.Status != "working" {
		t.Errorf("Expected status working, got %s", task.Status)
	}
}

func TestSetBranch(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.db")

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	taskID, err := l.NewTask("Branched task", "one-shot", "")
	if err != nil {
		l.Close()
		t.Fatalf("NewTask failed: %v", err)
	}

	// NewTask leaves the branch as given; SetBranch fills it in later, as
	// flow does once the branch name is derived.
	task, err := l.Task(taskID)
	if err != nil {
		l.Close()
		t.Fatalf("Task failed: %v", err)
	}
	if task.Branch != "" {
		l.Close()
		t.Errorf("Expected empty branch before SetBranch, got %q", task.Branch)
	}

	if err := l.SetBranch(taskID, "t/1-branched-task"); err != nil {
		l.Close()
		t.Fatalf("SetBranch failed: %v", err)
	}

	task, err = l.Task(taskID)
	if err != nil {
		l.Close()
		t.Fatalf("Task after SetBranch failed: %v", err)
	}
	if task.Branch != "t/1-branched-task" {
		l.Close()
		t.Errorf("Expected branch t/1-branched-task, got %q", task.Branch)
	}
	l.Close()

	// The branch survives a reopen.
	l2, err := Open(path)
	if err != nil {
		t.Fatalf("Reopen failed: %v", err)
	}
	defer l2.Close()

	task, err = l2.Task(taskID)
	if err != nil {
		t.Fatalf("Task after reopen failed: %v", err)
	}
	if task.Branch != "t/1-branched-task" {
		t.Errorf("Branch lost after reopen: got %q", task.Branch)
	}
}

// Several processes (here: several handles on one file) creating tasks at the
// same moment must each get their own id. The old read-max-then-insert code
// gave two of them the same id and one failed with a UNIQUE constraint error.
func TestNewTaskConcurrentHandlesGetDistinctIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	const handles, each = 24, 20
	var wg sync.WaitGroup
	ids := make(chan string, handles*each)
	errs := make(chan error, handles*each)
	for range handles {
		l, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				id, err := l.NewTask("t", "one-shot", "")
				if err != nil {
					errs <- err
					return
				}
				ids <- id
			}
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("NewTask: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("task id %s handed out twice", id)
		}
		seen[id] = true
	}
	if len(seen) != handles*each {
		t.Errorf("got %d distinct ids, want %d", len(seen), handles*each)
	}
	for i := 1; i <= handles*each; i++ {
		if !seen[fmt.Sprintf("T-%d", i)] {
			t.Errorf("T-%d missing: ids must be contiguous", i)
		}
	}
}

// TestCloseTaskOnStoppedAndOpen tests that CloseTask works on stopped and open tasks.
func TestCloseTaskOnStoppedAndOpen(t *testing.T) {
	l := openTestLedger(t)

	// Create a task and stop it
	id1, err := l.NewTask("Task to stop", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if err := l.SetStatus(id1, "stopped"); err != nil {
		t.Fatalf("SetStatus stopped failed: %v", err)
	}
	if err := l.CloseTask(id1, "user closed it"); err != nil {
		t.Errorf("CloseTask on stopped task failed: %v", err)
	}
	task, err := l.Task(id1)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task.Status != "closed" {
		t.Errorf("status = %q, want closed", task.Status)
	}
	if !task.FinishedAt.Valid {
		t.Error("finished_at not set")
	}

	// Create another task and close it while open
	id2, err := l.NewTask("Task to close open", "one-shot", "rig/T-2")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if err := l.CloseTask(id2, "no longer needed"); err != nil {
		t.Errorf("CloseTask on open task failed: %v", err)
	}
	task2, err := l.Task(id2)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task2.Status != "closed" {
		t.Errorf("status = %q, want closed", task2.Status)
	}
}

// TestCloseTaskRefusals tests that CloseTask refuses working, review, done, closed, unknown, and empty reason.
func TestCloseTaskRefusals(t *testing.T) {
	l := openTestLedger(t)

	// Create tasks in various statuses
	id, _ := l.NewTask("Test task", "one-shot", "rig/T-1")
	for _, status := range []string{"working", "review", "done"} {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus(%q) failed: %v", status, err)
		}
		if err := l.CloseTask(id, "test"); err == nil {
			t.Errorf("CloseTask on %q task should fail", status)
		} else if !strings.Contains(err.Error(), status) {
			t.Errorf("CloseTask on %q: error %q does not name the status", status, err)
		}
	}

	// Close it once, then try again
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus stopped failed: %v", err)
	}
	if err := l.CloseTask(id, "first close"); err != nil {
		t.Fatalf("First close failed: %v", err)
	}
	if err := l.CloseTask(id, "second close"); err == nil {
		t.Error("CloseTask on already closed task should fail")
	} else if !strings.Contains(err.Error(), "closed") {
		t.Errorf("CloseTask on closed: error %q does not name the status", err)
	}

	// Unknown task
	if err := l.CloseTask("T-999", "test"); err == nil {
		t.Error("CloseTask on unknown task should fail")
	}

	// Empty reason
	id2, _ := l.NewTask("Another task", "one-shot", "rig/T-2")
	if err := l.SetStatus(id2, "stopped"); err != nil {
		t.Fatalf("SetStatus stopped failed: %v", err)
	}
	if err := l.CloseTask(id2, ""); err == nil {
		t.Error("CloseTask with empty reason should fail")
	}
}

// TestCloseTaskAcceptsReady pins that a ready task closes like a stopped one:
// the status is closed, finished_at is set, and one close event holds the reason.
func TestCloseTaskAcceptsReady(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Ready task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus ready failed: %v", err)
	}
	if err := l.CloseTask(id, "user closed it"); err != nil {
		t.Fatalf("CloseTask on a ready task failed: %v", err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task.Status != "closed" {
		t.Errorf("status = %q, want closed", task.Status)
	}
	if !task.FinishedAt.Valid {
		t.Error("finished_at not set for closed status")
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	var closes []string
	for _, ev := range events {
		if ev.Kind == "close" {
			closes = append(closes, ev.Line)
		}
	}
	if len(closes) != 1 || closes[0] != "user closed it" {
		t.Fatalf("close events = %q, want one with the reason", closes)
	}
}

// TestCloseTaskTransactionRefusal tests that a refused close changes nothing.
func TestCloseTaskTransactionRefusal(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus failed: %v", err)
	}

	// This should fail and change nothing
	_ = l.CloseTask(id, "test reason")

	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task.Status != "working" {
		t.Errorf("status changed to %q, want working", task.Status)
	}

	// No close event should be recorded
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	for _, e := range events {
		if e.Kind == "close" {
			t.Error("close event recorded after refused close")
		}
	}
}

// TestCloseTaskEventKindAndLine tests that the close event has kind "close" and the reason as its line.
func TestCloseTaskEventKindAndLine(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	reason := "task completed successfully"
	if err := l.CloseTask(id, reason); err != nil {
		t.Fatalf("CloseTask failed: %v", err)
	}

	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Kind != "close" {
		t.Errorf("event kind = %q, want close", events[0].Kind)
	}
	if events[0].Line != reason {
		t.Errorf("event line = %q, want %q", events[0].Line, reason)
	}
}

// TestCloseTaskLongReasonTruncated tests that a long reason is cut to 200 runes.
func TestCloseTaskLongReasonTruncated(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	longReason := strings.Repeat("a", 300)
	if err := l.CloseTask(id, longReason); err != nil {
		t.Fatalf("CloseTask failed: %v", err)
	}

	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if len([]rune(events[0].Line)) != 200 {
		t.Errorf("event line has %d runes, want 200", len([]rune(events[0].Line)))
	}
}

// TestCloseTaskPreservesQuoteCharacters tests that literal quote characters
// in the reason are stored unchanged in the close event.
func TestCloseTaskPreservesQuoteCharacters(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}
	// Reason with literal quote characters (shell would have removed quoting syntax)
	reason := `"quoted reason"`
	if err := l.CloseTask(id, reason); err != nil {
		t.Fatalf("CloseTask failed: %v", err)
	}

	// Verify the task status
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task failed: %v", err)
	}
	if task.Status != "closed" {
		t.Errorf("status = %q, want closed", task.Status)
	}

	// Verify the close event stores the reason unchanged
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Kind != "close" {
		t.Errorf("event kind = %q, want close", events[0].Kind)
	}
	if events[0].Line != reason {
		t.Errorf("event line = %q, want %q", events[0].Line, reason)
	}
}

// TestCloseTaskConcurrent ensures that concurrent closes on the same task
// are serialized by the transaction: only one succeeds, the others fail.
func TestCloseTaskConcurrent(t *testing.T) {
	l := openTestLedger(t)

	id, err := l.NewTask("Concurrent test", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	// Start the task as stopped so it can be closed
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus failed: %v", err)
	}

	const goroutines = 16
	errs := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		go func() {
			errs <- l.CloseTask(id, "concurrent close")
		}()
	}

	var success, failed int
	for i := 0; i < goroutines; i++ {
		err := <-errs
		if err == nil {
			success++
		} else {
			failed++
		}
	}

	if success != 1 {
		t.Errorf("%d successful closes, want exactly 1", success)
	}
	if failed != goroutines-1 {
		t.Errorf("%d failed closes, want %d", failed, goroutines-1)
	}

	// Verify only one close event was recorded
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	closeCount := 0
	for _, e := range events {
		if e.Kind == "close" {
			closeCount++
		}
	}
	if closeCount != 1 {
		t.Errorf("%d close events recorded, want 1", closeCount)
	}
}

// TestClaimExactlyOneWinner runs concurrent claims on one ledger file, each
// through its own connection as separate processes would, and expects exactly
// one winner.
func TestClaimExactlyOneWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	const n = 8
	ledgers := make([]*Ledger, n)
	for i := range ledgers {
		l, err := Open(path)
		if err != nil {
			t.Fatalf("Open %d: %v", i, err)
		}
		t.Cleanup(func() { l.Close() })
		ledgers[i] = l
	}
	start := make(chan struct{})
	results := make(chan bool, n)
	var wg sync.WaitGroup
	for i, l := range ledgers {
		wg.Add(1)
		go func(i int, l *Ledger) {
			defer wg.Done()
			<-start
			won, err := l.Claim("board.opening", fmt.Sprintf("owner-%d", i), time.Minute)
			if err != nil {
				t.Errorf("claim %d: %v", i, err)
			}
			results <- won
		}(i, l)
	}
	close(start)
	wg.Wait()
	close(results)
	wins := 0
	for won := range results {
		if won {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("winners = %d, want exactly 1", wins)
	}
}

// TestClaimExpiresAndCanBeTaken: a live claim blocks a second one, and a claim
// whose ttl passed can be taken again.
func TestClaimExpiresAndCanBeTaken(t *testing.T) {
	l := openTestLedger(t)
	if won, err := l.Claim("k", "a", -time.Second); err != nil || !won {
		t.Fatalf("seed claim = %v, %v; want the expired key taken", won, err)
	}
	if won, err := l.Claim("k", "b", time.Minute); err != nil || !won {
		t.Fatalf("expired claim = %v, %v; want it taken again", won, err)
	}
	if won, err := l.Claim("k", "c", time.Minute); err != nil || won {
		t.Fatalf("live claim = %v, %v; want the second claimer to lose", won, err)
	}
}

// TestReleaseClaimLetsTheNextCallerIn: releasing a live claim frees it at once.
func TestReleaseClaimLetsTheNextCallerIn(t *testing.T) {
	l := openTestLedger(t)
	if won, err := l.Claim("k", "a", time.Minute); err != nil || !won {
		t.Fatalf("claim = %v, %v", won, err)
	}
	if released, err := l.ReleaseClaim("k", "a"); err != nil || !released {
		t.Fatalf("ReleaseClaim = %v, %v, want the owner's claim released", released, err)
	}
	if won, err := l.Claim("k", "b", time.Minute); err != nil || !won {
		t.Fatalf("claim after release = %v, %v; want it taken", won, err)
	}
	if _, ok, err := l.Setting("k"); err != nil || !ok {
		t.Fatalf("claim setting missing after release and reclaim: %v, %v", ok, err)
	}
}

// TestEventLines checks that EventLines reads rows across every task and also
// rows recorded without a task, and that the prefix filter is exact.
func TestEventLines(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer l.Close()

	taskID, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask failed: %v", err)
	}

	if err := l.AddEvent(taskID, "watchdog", "manager-nudge manager-pane what next?"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	// A manager nudge carries no task id.
	if err := l.AddEvent("", "watchdog", "manager-nudge manager-pane what next? again"); err != nil {
		t.Fatalf("AddEvent empty task: %v", err)
	}
	if err := l.AddEvent(taskID, "watchdog", "nudge pane-1 continue"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.AddEvent(taskID, "escalate", "manager-nudge not watchdog"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}

	lines, err := l.EventLines("watchdog", "manager-nudge")
	if err != nil {
		t.Fatalf("EventLines: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("lines = %v, want the two manager nudges", lines)
	}
	if lines[0] != "manager-nudge manager-pane what next?" || lines[1] != "manager-nudge manager-pane what next? again" {
		t.Fatalf("lines = %v, want oldest first", lines)
	}

	none, err := l.EventLines("watchdog", "resume")
	if err != nil {
		t.Fatalf("EventLines: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("lines = %v, want none", none)
	}
}

// TestEventLinesSince checks that EventLinesSince returns only rows at or
// after since, oldest first, and also rows recorded without a task.
func TestEventLinesSince(t *testing.T) {
	l := openTestLedger(t)
	insert := func(task, kind, line string, at time.Time) {
		t.Helper()
		if _, err := l.db.Exec(
			"INSERT INTO events (task, time, kind, line) VALUES (?, ?, ?, ?)",
			task, at.Format(time.RFC3339), kind, line,
		); err != nil {
			t.Fatalf("insert event: %v", err)
		}
	}

	start := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	insert("T-1", "watchdog", "manager-nudge before", start.Add(-time.Minute))
	insert("T-1", "watchdog", "manager-nudge at start", start)
	insert("", "watchdog", "manager-nudge after", start.Add(time.Minute))
	insert("T-1", "watchdog", "nudge other", start.Add(2*time.Minute))
	insert("T-1", "escalate", "manager-nudge wrong kind", start.Add(3*time.Minute))

	lines, err := l.EventLinesSince("watchdog", "manager-nudge", start)
	if err != nil {
		t.Fatalf("EventLinesSince: %v", err)
	}
	want := []string{"manager-nudge at start", "manager-nudge after"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %v, want %v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines = %v, want %v", lines, want)
		}
	}
}

// TestReleaseClaimIsOwnerConditional: a process whose claim lapsed and was
// taken over cannot delete the successor's claim, and a release of a key that
// is not held reports false.
func TestReleaseClaimIsOwnerConditional(t *testing.T) {
	l := openTestLedger(t)
	if won, err := l.Claim("k", "a", -time.Second); err != nil || !won {
		t.Fatalf("seed claim = %v, %v", won, err)
	}
	if won, err := l.Claim("k", "b", time.Minute); err != nil || !won {
		t.Fatalf("successor claim = %v, %v", won, err)
	}
	if released, err := l.ReleaseClaim("k", "a"); err != nil || released {
		t.Fatalf("foreign ReleaseClaim = %v, %v, want false", released, err)
	}
	if won, err := l.Claim("k", "c", time.Minute); err != nil || won {
		t.Fatalf("claim after the foreign release = %v, %v, want the successor still holding", won, err)
	}
	if released, err := l.ReleaseClaim("k", "b"); err != nil || !released {
		t.Fatalf("owner ReleaseClaim = %v, %v, want true", released, err)
	}
	if released, err := l.ReleaseClaim("k", "b"); err != nil || released {
		t.Fatalf("ReleaseClaim of a free key = %v, %v, want false", released, err)
	}
}

// TestReleaseClaimSettingIsAtomic: the heartbeat delete and the claim release
// happen only while the owner still holds the claim, in one step. A successor
// that took the claim keeps both its heartbeat and its claim; a caller with no
// owner removes nothing.
func TestReleaseClaimSettingIsAtomic(t *testing.T) {
	l := openTestLedger(t)

	// The owner holds the claim: both rows go.
	if won, err := l.Claim("lock", "a", time.Minute); err != nil || !won {
		t.Fatalf("claim = %v, %v", won, err)
	}
	if err := l.SetSetting("heartbeat", "a"); err != nil {
		t.Fatal(err)
	}
	if released, err := l.ReleaseClaimSetting("lock", "a", "heartbeat"); err != nil || !released {
		t.Fatalf("ReleaseClaimSetting = %v, %v, want true", released, err)
	}
	for _, key := range []string{"lock", "heartbeat"} {
		if _, ok, err := l.Setting(key); err != nil || ok {
			t.Errorf("setting %q after the owner's release = %v, %v; want gone", key, ok, err)
		}
	}

	// A successor took the claim: nothing of its is deleted.
	if won, err := l.Claim("lock", "a", -time.Second); err != nil || !won {
		t.Fatalf("seed claim = %v, %v", won, err)
	}
	if won, err := l.Claim("lock", "b", time.Minute); err != nil || !won {
		t.Fatalf("successor claim = %v, %v", won, err)
	}
	if err := l.SetSetting("heartbeat", "b"); err != nil {
		t.Fatal(err)
	}
	if released, err := l.ReleaseClaimSetting("lock", "a", "heartbeat"); err != nil || released {
		t.Fatalf("foreign ReleaseClaimSetting = %v, %v, want false", released, err)
	}
	if value, ok, err := l.Setting("heartbeat"); err != nil || !ok || value != "b" {
		t.Errorf("heartbeat = %q, %v, %v; want the successor's kept", value, ok, err)
	}
	if won, err := l.Claim("lock", "c", time.Minute); err != nil || won {
		t.Errorf("claim after the foreign release = %v, %v; want the successor still holding", won, err)
	}

	// A caller with no identity removes nothing.
	if released, err := l.ReleaseClaimSetting("lock", "", "heartbeat"); err != nil || released {
		t.Fatalf("ReleaseClaimSetting with no owner = %v, %v, want false", released, err)
	}
	if value, ok, err := l.Setting("heartbeat"); err != nil || !ok || value != "b" {
		t.Errorf("heartbeat after the empty release = %q, %v, %v; want kept", value, ok, err)
	}
}

// TestReleaseClaimWithNoOwnerRemovesNothing: a caller that lost its identity
// must not clear a claim that is not its own.
func TestReleaseClaimWithNoOwnerRemovesNothing(t *testing.T) {
	l := openTestLedger(t)
	if won, err := l.Claim("k", "b", time.Minute); err != nil || !won {
		t.Fatalf("claim = %v, %v", won, err)
	}
	if released, err := l.ReleaseClaim("k", ""); err != nil || released {
		t.Fatalf("ReleaseClaim with no owner = %v, %v, want false", released, err)
	}
	if won, err := l.Claim("k", "c", time.Minute); err != nil || won {
		t.Fatalf("claim after the empty release = %v, %v, want the owner still holding", won, err)
	}
}

func TestTaskNotFoundSentinel(t *testing.T) {
	l := openTestLedger(t)
	_, err := l.Task("T-999")
	if !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("Task(unknown) = %v, want ErrTaskNotFound", err)
	}
	if got := err.Error(); got != "task not found: T-999" {
		t.Fatalf("error = %q, want the old message", got)
	}
}
