package app

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
)

func stoppedAt(t *testing.T, l *ledger.Ledger, id string) time.Time {
	t.Helper()
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task(%s): %v", id, err)
	}
	if !task.FinishedAt.Valid {
		t.Fatalf("task %s has no finished_at", id)
	}
	at, err := time.Parse(time.RFC3339, task.FinishedAt.String)
	if err != nil {
		t.Fatalf("parse finished_at of %s: %v", id, err)
	}
	return at
}

// waitDeletes registers a cleanup that waits for the sweeper's trash delete
// worker to finish, so a failed assertion never ends the test while it runs.
func (e *sweepEnv) waitDeletes(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		deadline := time.Now().Add(5 * time.Second)
		for {
			e.sweep.mu.Lock()
			deleting := e.sweep.deleting
			e.sweep.mu.Unlock()
			e.trash.mu.Lock()
			running := e.trash.running
			e.trash.mu.Unlock()
			if !deleting && running == 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Error("sweeper's trash delete worker did not finish")
				return
			}
			time.Sleep(time.Millisecond)
		}
	})
}

func agedRemovedLine(id string, size uint64, days int) string {
	return fmt.Sprintf("scratch: removed %s (%s), the task was stopped and its folders were unchanged for %d days or more", id, spaceText(size), days)
}

func agedWouldLine(id string, size uint64, days int) string {
	return fmt.Sprintf("scratch: would remove %s (%s), the task was stopped and its folders were unchanged for %d days or more", id, spaceText(size), days)
}

func TestSweepRemovesAStoppedTaskPastTheAge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		days  int
		extra []string
	}{
		{"default", 7, nil},
		{"two days", 2, []string{"stopped_scratch_days = 2\n"}},
	} {
		for _, edge := range []struct {
			name   string
			offset time.Duration
			remove bool
		}{
			{"just under", -time.Second, false},
			{"just over", time.Second, true},
		} {
			t.Run(tc.name+"/"+edge.name, func(t *testing.T) {
				e := newSweepEnv(t, false, false, tc.extra...)
				e.waitDeletes(t)
				id := e.task("stopped")
				dir := e.folder(id, "1234")
				finished := stoppedAt(t, e.l, id)
				ageScratch(t, dir, finished.Add(-time.Hour))
				now := finished.Add(time.Duration(tc.days)*24*time.Hour + edge.offset)
				if err := e.tick(now); err != nil {
					t.Fatalf("Tick: %v", err)
				}
				if got, want := exists(dir), !edge.remove; got != want {
					t.Errorf("folder exists = %v, want %v", got, want)
				}
				if edge.remove {
					want := []string{agedRemovedLine(id, 4, tc.days)}
					if got := e.events(id); !reflect.DeepEqual(got, want) {
						t.Errorf("events = %q, want %q", got, want)
					}
				} else if got := e.events(id); len(got) != 0 {
					t.Errorf("events = %q, want none", got)
				}
			})
		}
	}

	t.Run("a new file deep inside keeps the folder", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		now := finished.Add(8 * 24 * time.Hour)
		ageScratch(t, dir, finished.Add(-30*24*time.Hour))
		deep := filepath.Join(dir, "a", "b", "new.txt")
		if err := os.MkdirAll(filepath.Dir(deep), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(deep, []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		recent := now.Add(-time.Hour)
		if err := os.Chtimes(deep, recent, recent); err != nil {
			t.Fatal(err)
		}
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder with a new file deep inside was removed")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("old files with a recent stop stay", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-30*24*time.Hour))
		if err := e.tick(finished.Add(24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder was removed although the stop is recent")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("a missing stop time keeps the folder and reports an error", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		db, err := sql.Open("sqlite", filepath.Join(e.repo, ".anjir2", "ledger.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("UPDATE tasks SET finished_at = NULL WHERE id = ?", id); err != nil {
			db.Close()
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		err = e.tick(time.Now().Add(8 * 24 * time.Hour))
		if err == nil || !strings.Contains(err.Error(), "finished_at") {
			t.Fatalf("Tick error = %v, want the missing finished_at error", err)
		}
		if !exists(dir) {
			t.Error("folder without a stop time was removed")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("the review folder goes first and the task folder a later tick", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		taskDir := e.folder(id, "old")
		reviewDir := e.folder(id+".review", "old")
		finished := stoppedAt(t, e.l, id)
		now := finished.Add(8 * 24 * time.Hour)
		ageScratch(t, taskDir, finished.Add(-time.Hour))
		ageScratch(t, reviewDir, finished.Add(-2*time.Hour))
		if err := e.tick(now); err != nil {
			t.Fatalf("tick 1: %v", err)
		}
		if exists(reviewDir) || !exists(taskDir) {
			t.Errorf("tick 1: review %v task %v, want review gone and task kept", exists(reviewDir), exists(taskDir))
		}
		wantReview := []string{removedLine(id+".review", 3, "stopped")}
		if got := e.events(id); !reflect.DeepEqual(got, wantReview) {
			t.Errorf("tick 1 events = %q, want %q", got, wantReview)
		}
		if err := e.tick(now); err != nil {
			t.Fatalf("tick 2: %v", err)
		}
		if exists(taskDir) {
			t.Error("tick 2: task folder still there after the review folder went")
		}
		want := append(wantReview, agedRemovedLine(id, 3, 7))
		if got := e.events(id); !reflect.DeepEqual(got, want) {
			t.Errorf("tick 2 events = %q, want %q", got, want)
		}
	})
}

func TestSweepAgeKeepsProtectedFolders(t *testing.T) {
	t.Run("live tasks", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		dirs := map[string]string{}
		for _, status := range []string{"open", "working", "review", "ready"} {
			id := e.task(status)
			dirs[id] = e.folder(id, "live")
		}
		now := time.Now().Add(8 * 24 * time.Hour)
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		for id, dir := range dirs {
			if !exists(dir) {
				t.Errorf("live task %s lost its folder", id)
			}
			if got := e.events(id); len(got) != 0 {
				t.Errorf("live task %s events = %q, want none", id, got)
			}
		}
	})

	t.Run("a folder with no task", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		dir := e.folder("T-99", "unknown")
		if err := e.tick(time.Now().Add(8 * 24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder with no task was removed")
		}
	})

	t.Run("a running run", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		if _, err := e.l.StartRun(id, "worker", "pi", "", "pane-1", ""); err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		if err := e.tick(finished.Add(8 * 24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder with a running run was removed")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("a process target", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		e.reaper.targets = []proc.Proc{{PID: 50, Command: "sleep 100"}}
		if err := e.tick(finished.Add(8 * 24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder with a process target was removed")
		}
		if e.reaper.stops() {
			t.Error("Stop was called")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("keep_panes", func(t *testing.T) {
		e := newSweepEnv(t, true, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		if err := e.tick(finished.Add(8 * 24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder was removed with keep_panes")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("a status change inside the process check", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		e.reaper.hook = func() {
			if err := e.l.SetStatus(id, "working"); err != nil {
				t.Errorf("SetStatus in hook: %v", err)
			}
		}
		if err := e.tick(finished.Add(8 * 24 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder was removed though the status changed before the ledger read")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("a folder that cannot be listed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows ignores permission bits, so the folder stays readable")
		}
		if os.Geteuid() == 0 {
			t.Skip("root can list a folder without read permission")
		}
		e := newSweepEnv(t, false, false)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o700)
		err := e.tick(finished.Add(8 * 24 * time.Hour))
		if err == nil {
			t.Fatal("Tick error = nil, want the read error of the folder")
		}
		if !exists(dir) {
			t.Error("folder that cannot be listed was removed")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})
}

func TestSweepAgeRunsAfterTheList(t *testing.T) {
	e := newSweepEnv(t, false, false)
	e.waitDeletes(t)
	doneID := e.task("done")
	doneDir := e.folder(doneID, "1234")
	stoppedID := e.task("stopped")
	stoppedDir := e.folder(stoppedID, "old")
	finished := stoppedAt(t, e.l, stoppedID)
	ageScratch(t, stoppedDir, finished.Add(-time.Hour))
	base := finished.Add(8 * 24 * time.Hour)

	if err := e.tick(base); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if exists(doneDir) || !exists(stoppedDir) {
		t.Errorf("tick 1: done %v stopped %v, want done gone and stopped kept", exists(doneDir), exists(stoppedDir))
	}
	lateID := e.task("done")
	lateDir := e.folder(lateID, "late")

	if err := e.tick(base.Add(2 * time.Hour)); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if !exists(lateDir) {
		t.Error("tick 2 listed the late task while the age queue still held a task")
	}
	if exists(stoppedDir) {
		t.Error("tick 2: stopped folder still there")
	}
	if err := e.tick(base.Add(2 * time.Hour)); err != nil {
		t.Fatalf("tick 3: %v", err)
	}
	if exists(lateDir) {
		t.Error("tick 3: late folder still there after both queues were empty")
	}
	if got := e.events(doneID); !reflect.DeepEqual(got, []string{removedLine(doneID, 4, "done")}) {
		t.Errorf("done events = %q, want one removed line", got)
	}
	if got := e.events(stoppedID); !reflect.DeepEqual(got, []string{agedRemovedLine(stoppedID, 3, 7)}) {
		t.Errorf("stopped events = %q, want one age removed line", got)
	}
	if got := e.events(lateID); !reflect.DeepEqual(got, []string{removedLine(lateID, 4, "done")}) {
		t.Errorf("late events = %q, want one removed line", got)
	}
}

func TestSweepAgeOffAndDryRun(t *testing.T) {
	t.Run("0 keeps an old task folder while other removals run", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		stoppedID := e.task("stopped")
		taskDir := e.folder(stoppedID, "old")
		reviewDir := e.folder(stoppedID+".review", "old")
		doneID := e.task("done")
		doneDir := e.folder(doneID, "1234")
		finished := stoppedAt(t, e.l, stoppedID)
		now := finished.Add(30 * 24 * time.Hour)
		ageScratch(t, taskDir, finished.Add(-time.Hour))
		ageScratch(t, reviewDir, finished.Add(-2*time.Hour))
		for i, at := range []time.Time{now, now.Add(time.Minute), now.Add(2 * time.Hour)} {
			if err := e.tick(at); err != nil {
				t.Fatalf("tick %d: %v", i+1, err)
			}
		}
		if !exists(taskDir) {
			t.Error("stopped task folder was removed with stopped_scratch_days = 0")
		}
		if exists(reviewDir) || exists(doneDir) {
			t.Errorf("other removals did not run: review %v done %v", exists(reviewDir), exists(doneDir))
		}
		wantStopped := []string{removedLine(stoppedID+".review", 3, "stopped")}
		if got := e.events(stoppedID); !reflect.DeepEqual(got, wantStopped) {
			t.Errorf("stopped events = %q, want %q", got, wantStopped)
		}
		wantDone := []string{removedLine(doneID, 4, "done")}
		if got := e.events(doneID); !reflect.DeepEqual(got, wantDone) {
			t.Errorf("done events = %q, want %q", got, wantDone)
		}
	})

	t.Run("dry run moves nothing and writes one line over two sweeps", func(t *testing.T) {
		e := newSweepEnv(t, false, true)
		e.waitDeletes(t)
		id := e.task("stopped")
		dir := e.folder(id, "old")
		finished := stoppedAt(t, e.l, id)
		ageScratch(t, dir, finished.Add(-time.Hour))
		now := finished.Add(8 * 24 * time.Hour)
		if err := e.tick(now); err != nil {
			t.Fatalf("tick 1: %v", err)
		}
		if err := e.tick(now.Add(2 * time.Hour)); err != nil {
			t.Fatalf("tick 2: %v", err)
		}
		if !exists(dir) {
			t.Error("dry run moved the folder")
		}
		want := []string{agedWouldLine(id, 3, 7)}
		if got := e.events(id); !reflect.DeepEqual(got, want) {
			t.Errorf("dry-run events = %q, want %q", got, want)
		}
		if got := e.trash.count(); got != 0 {
			t.Errorf("delete calls = %d, want none in dry run", got)
		}
	})
}
