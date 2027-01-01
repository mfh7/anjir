package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

const (
	sizeGiB = int64(1) << 30
	sizeMiB = int64(1) << 20
)

// setFinishedAt rewrites finished_at in the ledger directly, so a test picks
// the stop time the size pass orders candidates by.
func setFinishedAt(t *testing.T, e *sweepEnv, id string, at time.Time) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(e.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE tasks SET finished_at = ? WHERE id = ?", at.UTC().Format(time.RFC3339), id); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// sparseFolder makes a scratch folder with one sparse file of size bytes and
// ages every entry to when.
func sparseFolder(t *testing.T, e *sweepEnv, name string, size int64, when time.Time) string {
	t.Helper()
	dir := filepath.Join(scratch.Root(e.repo), name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "data.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	ageScratch(t, dir, when)
	return dir
}

func sizeRemovedLine(id string, size uint64, gb int) string {
	return fmt.Sprintf("scratch: removed %s (%s), the repository's temporary folders were over max_scratch_gb %d", id, spaceText(size), gb)
}

func sizeWouldLine(id string, size uint64, gb int) string {
	return fmt.Sprintf("scratch: would remove %s (%s), the repository's temporary folders were over max_scratch_gb %d", id, spaceText(size), gb)
}

func sizeOverError(total uint64, gb int) string {
	return fmt.Sprintf("temporary folders hold %s, over max_scratch_gb %d, and no stopped task's folder can be removed", spaceText(total), gb)
}

func TestSweepSizeRemovesOldestUntilTheLimit(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	t.Run("at the limit removes nothing", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		id := e.task("stopped")
		setFinishedAt(t, e, id, base)
		dir := sparseFolder(t, e, id, sizeGiB, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder was removed at exactly the limit")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("one tick takes as many as needed and no more", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		size := int64(700 * sizeMiB)
		var ids, dirs []string
		for i := 0; i < 3; i++ {
			id := e.task("stopped")
			at := base.Add(-time.Duration(3-i) * time.Hour)
			setFinishedAt(t, e, id, at)
			dirs = append(dirs, sparseFolder(t, e, id, size, at))
			ids = append(ids, id)
		}
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if exists(dirs[0]) || exists(dirs[1]) || !exists(dirs[2]) {
			t.Errorf("folders exist = %v %v %v, want T-1 and T-2 gone and T-3 kept", exists(dirs[0]), exists(dirs[1]), exists(dirs[2]))
		}
		for i := 0; i < 2; i++ {
			want := []string{sizeRemovedLine(ids[i], uint64(size), 1)}
			if got := e.events(ids[i]); !reflect.DeepEqual(got, want) {
				t.Errorf("%s events = %q, want %q", ids[i], got, want)
			}
		}
		if got := e.events(ids[2]); len(got) != 0 {
			t.Errorf("%s events = %q, want none", ids[2], got)
		}
	})

	t.Run("enough freed by one takes no further folder", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 2*sizeGiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 512*sizeMiB, base.Add(-time.Hour))
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if exists(firstDir) || !exists(secondDir) {
			t.Errorf("folders exist = %v %v, want first gone and second kept", exists(firstDir), exists(secondDir))
		}
		if got := e.events(second); len(got) != 0 {
			t.Errorf("second events = %q, want none", got)
		}
		want := []string{sizeRemovedLine(first, uint64(2*sizeGiB), 1)}
		if got := e.events(first); !reflect.DeepEqual(got, want) {
			t.Errorf("first events = %q, want %q", got, want)
		}
	})

	t.Run("order follows the file time", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		size := int64(700 * sizeMiB)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-5*time.Hour))
		firstDir := sparseFolder(t, e, first, size, base.Add(-time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-5*time.Hour))
		secondDir := sparseFolder(t, e, second, size, base.Add(-2*time.Hour))
		if err := e.tick(base.Add(time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v, want T-1 kept and T-2 gone by file time", exists(firstDir), exists(secondDir))
		}
		want := []string{sizeRemovedLine(second, uint64(size), 1)}
		if got := e.events(second); !reflect.DeepEqual(got, want) {
			t.Errorf("second events = %q, want %q", got, want)
		}
	})

	t.Run("a later finished_at makes the folder newer", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		size := int64(700 * sizeMiB)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-time.Hour))
		firstDir := sparseFolder(t, e, first, size, base.Add(-3*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-3*time.Hour))
		secondDir := sparseFolder(t, e, second, size, base.Add(-2*time.Hour))
		if err := e.tick(base.Add(time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v, want T-1 kept and T-2 gone by finished_at", exists(firstDir), exists(secondDir))
		}
	})

	t.Run("ties take T-2 before T-10", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		for i := 0; i < 10; i++ {
			e.task("open")
		}
		size := int64(700 * sizeMiB)
		for _, id := range []string{"T-2", "T-10"} {
			if err := e.l.SetStatus(id, "stopped"); err != nil {
				t.Fatalf("SetStatus %s: %v", id, err)
			}
			setFinishedAt(t, e, id, base)
		}
		secondDir := sparseFolder(t, e, "T-2", size, base)
		tenthDir := sparseFolder(t, e, "T-10", size, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if exists(secondDir) || !exists(tenthDir) {
			t.Errorf("folders exist = %v %v, want T-2 gone and T-10 kept", exists(secondDir), exists(tenthDir))
		}
		want := []string{sizeRemovedLine("T-2", uint64(size), 1)}
		if got := e.events("T-2"); !reflect.DeepEqual(got, want) {
			t.Errorf("T-2 events = %q, want %q", got, want)
		}
	})

	t.Run("two queued tasks wait for the second to be judged", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n")
		e.waitDeletes(t)
		size := int64(700 * sizeMiB)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base)
		firstDir := sparseFolder(t, e, first, size, base)
		second := e.task("stopped")
		setFinishedAt(t, e, second, base)
		secondDir := sparseFolder(t, e, second, size, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("tick 1: %v", err)
		}
		if !exists(firstDir) || !exists(secondDir) {
			t.Errorf("tick 1: folders exist = %v %v, want both kept while one task is queued", exists(firstDir), exists(secondDir))
		}
		if got := e.events(first); len(got) != 0 {
			t.Errorf("tick 1: first events = %q, want none", got)
		}
		if err := e.tick(base.Add(2*time.Hour + time.Minute)); err != nil {
			t.Fatalf("tick 2: %v", err)
		}
		if exists(firstDir) || !exists(secondDir) {
			t.Errorf("tick 2: folders exist = %v %v, want first gone and second kept", exists(firstDir), exists(secondDir))
		}
		want := []string{sizeRemovedLine(first, uint64(size), 1)}
		if got := e.events(first); !reflect.DeepEqual(got, want) {
			t.Errorf("tick 2: first events = %q, want %q", got, want)
		}
	})

	t.Run("no second pass before the next listing", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base)
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base)
		start := base.Add(2 * time.Hour)
		if err := e.tick(start); err != nil {
			t.Fatalf("tick 1: %v", err)
		}
		second := e.task("stopped")
		setFinishedAt(t, e, second, base)
		secondDir := sparseFolder(t, e, second, 2*sizeGiB, base)
		if err := e.tick(start.Add(time.Minute)); err != nil {
			t.Fatalf("tick 2 before the next listing: %v", err)
		}
		if !exists(secondDir) {
			t.Error("tick 2 ran a size pass before the next listing")
		}
		if err := e.tick(start.Add(scratchSweepInterval)); err != nil {
			t.Fatalf("tick 3 at the next listing: %v", err)
		}
		if exists(firstDir) || exists(secondDir) {
			t.Errorf("tick 3: folders exist = %v %v, want both gone", exists(firstDir), exists(secondDir))
		}
	})
}

func TestSweepSizeCountsProtectedFolders(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	t.Run("a working task stays and counts", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		protected := e.task("working")
		protectedDir := sparseFolder(t, e, protected, 700*sizeMiB, base)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 700*sizeMiB, base.Add(-time.Hour))
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(protectedDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v, want working kept and both stopped gone", exists(protectedDir), exists(firstDir), exists(secondDir))
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("working events = %q, want none", got)
		}
	})

	t.Run("a done task with a hand run stays and counts", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		protected := e.task("done")
		protectedDir := sparseFolder(t, e, protected, 700*sizeMiB, base)
		if _, err := e.l.StartHandRun(protected, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 700*sizeMiB, base.Add(-time.Hour))
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(protectedDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v, want hand-run task kept and both stopped gone", exists(protectedDir), exists(firstDir), exists(secondDir))
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("hand-run events = %q, want none", got)
		}
	})

	t.Run("a stopped task with a recent review stays and counts", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		protected := e.task("stopped")
		setFinishedAt(t, e, protected, base)
		protectedDir := sparseFolder(t, e, protected, 600*sizeMiB, base)
		reviewDir := sparseFolder(t, e, protected+".review", 400*sizeMiB, base.Add(90*time.Minute))
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 500*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 100*sizeMiB, base.Add(-time.Hour))
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(protectedDir) || !exists(reviewDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v %v, want task and review kept and both other stopped gone", exists(protectedDir), exists(reviewDir), exists(firstDir), exists(secondDir))
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("review task events = %q, want none", got)
		}
	})

	t.Run("a process-held task stays and counts", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		protected := e.task("stopped")
		setFinishedAt(t, e, protected, base.Add(-3*time.Hour))
		protectedDir := sparseFolder(t, e, protected, 700*sizeMiB, base.Add(-3*time.Hour))
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 700*sizeMiB, base.Add(-time.Hour))
		e.reaper.targets = []proc.Proc{{PID: 50, Command: "sleep 100"}}
		e.reaper.hook = func() {
			e.reaper.mu.Lock()
			e.reaper.targets = nil
			e.reaper.mu.Unlock()
		}
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(protectedDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v, want process task kept and both other stopped gone", exists(protectedDir), exists(firstDir), exists(secondDir))
		}
		if e.reaper.stops() {
			t.Error("Stop was called")
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("process task events = %q, want none", got)
		}
	})

	t.Run("a folder that cannot be read stays, counts and reports", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows ignores permission bits, so the folder stays readable")
		}
		if os.Geteuid() == 0 {
			t.Skip("root can read a folder without read permission")
		}
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		protected := e.task("stopped")
		setFinishedAt(t, e, protected, base.Add(-3*time.Hour))
		protectedDir := sparseFolder(t, e, protected, 700*sizeMiB, base.Add(-3*time.Hour))
		locked := filepath.Join(protectedDir, "locked")
		if err := os.Mkdir(locked, 0o700); err != nil {
			t.Fatal(err)
		}
		ageScratch(t, protectedDir, base.Add(-3*time.Hour))
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(locked, 0o700) })
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 700*sizeMiB, base.Add(-time.Hour))
		err := e.tick(base.Add(2 * time.Hour))
		if err == nil {
			t.Fatal("Tick error = nil, want the read error of the folder")
		}
		if strings.Contains(err.Error(), "over max_scratch_gb") {
			t.Errorf("Tick error = %v, want only the read error", err)
		}
		if !exists(protectedDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v, want unreadable kept and both other stopped gone", exists(protectedDir), exists(firstDir), exists(secondDir))
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("unreadable events = %q, want none", got)
		}
	})

	t.Run("a folder younger than an hour stays and counts", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		now := base.Add(2 * time.Hour)
		protected := e.task("stopped")
		setFinishedAt(t, e, protected, base.Add(90*time.Minute))
		protectedDir := sparseFolder(t, e, protected, 2*sizeGiB, base.Add(90*time.Minute))
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, 700*sizeMiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, 700*sizeMiB, base.Add(-time.Hour))
		err := e.tick(now)
		wantErr := sizeOverError(uint64(2*sizeGiB), 1)
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("Tick error = %v, want %q", err, wantErr)
		}
		if !exists(protectedDir) || exists(firstDir) || exists(secondDir) {
			t.Errorf("folders exist = %v %v %v, want young kept and both other stopped gone", exists(protectedDir), exists(firstDir), exists(secondDir))
		}
		if got := e.events(protected); len(got) != 0 {
			t.Errorf("young events = %q, want none", got)
		}
	})

	t.Run("keep_panes keeps every candidate", func(t *testing.T) {
		e := newSweepEnv(t, true, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		first := e.task("stopped")
		setFinishedAt(t, e, first, base.Add(-2*time.Hour))
		firstDir := sparseFolder(t, e, first, sizeGiB, base.Add(-2*time.Hour))
		second := e.task("stopped")
		setFinishedAt(t, e, second, base.Add(-time.Hour))
		secondDir := sparseFolder(t, e, second, sizeGiB, base.Add(-time.Hour))
		err := e.tick(base.Add(2 * time.Hour))
		wantErr := sizeOverError(uint64(2*sizeGiB), 1)
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("Tick error = %v, want %q", err, wantErr)
		}
		if !exists(firstDir) || !exists(secondDir) {
			t.Errorf("folders exist = %v %v, want both kept with keep_panes", exists(firstDir), exists(secondDir))
		}
		if got := e.events(first); len(got) != 0 {
			t.Errorf("first events = %q, want none", got)
		}
		if got := e.events(second); len(got) != 0 {
			t.Errorf("second events = %q, want none", got)
		}
	})

	t.Run("a folder with no ledger task does not count", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		foreign := sparseFolder(t, e, "T-99", 2*sizeGiB, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(foreign) {
			t.Error("foreign folder was removed")
		}
	})

	t.Run("exactly one hour old is taken", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		id := e.task("stopped")
		setFinishedAt(t, e, id, base)
		dir := sparseFolder(t, e, id, 2*sizeGiB, base)
		if err := e.tick(base.Add(time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if exists(dir) {
			t.Error("folder exactly one hour old was kept")
		}
		want := []string{sizeRemovedLine(id, uint64(2*sizeGiB), 1)}
		if got := e.events(id); !reflect.DeepEqual(got, want) {
			t.Errorf("events = %q, want %q", got, want)
		}
	})

	t.Run("cancellation during the process check moves nothing and returns its error", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		id := e.task("stopped")
		setFinishedAt(t, e, id, base)
		dir := sparseFolder(t, e, id, 2*sizeGiB, base)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e.reaper.hook = cancel
		err := e.sweep.Tick(ctx, base.Add(2*time.Hour))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Tick error = %v, want context.Canceled", err)
		}
		if !exists(dir) {
			t.Error("folder was removed after the context was cancelled")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("a cancelled context moves nothing and returns its error", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		id := e.task("stopped")
		setFinishedAt(t, e, id, base)
		dir := sparseFolder(t, e, id, 2*sizeGiB, base)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := e.sweep.Tick(ctx, base.Add(2*time.Hour))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Tick error = %v, want context.Canceled", err)
		}
		if !exists(dir) {
			t.Error("folder was removed with a cancelled context")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})
}

func TestSweepSizeOffAndDryRun(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	t.Run("0 turns the size rule off", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 0\n")
		e.waitDeletes(t)
		id := e.task("stopped")
		setFinishedAt(t, e, id, base)
		dir := sparseFolder(t, e, id, 21*sizeGiB, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) {
			t.Error("folder was removed with max_scratch_gb = 0")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
	})

	t.Run("dry run moves nothing and writes one line per task over two passes", func(t *testing.T) {
		e := newSweepEnv(t, false, true, "max_scratch_gb = 1\n", "stopped_scratch_days = 0\n")
		e.waitDeletes(t)
		var ids, dirs []string
		for i := 0; i < 2; i++ {
			id := e.task("stopped")
			setFinishedAt(t, e, id, base.Add(-time.Duration(i+1)*time.Hour))
			ids = append(ids, id)
			dirs = append(dirs, sparseFolder(t, e, id, 2*sizeGiB, base.Add(-time.Duration(i+1)*time.Hour)))
		}
		now := base.Add(2 * time.Hour)
		if err := e.tick(now); err != nil {
			t.Fatalf("tick 1: %v", err)
		}
		if err := e.tick(now.Add(2 * time.Hour)); err != nil {
			t.Fatalf("tick 2: %v", err)
		}
		for i, id := range ids {
			if !exists(dirs[i]) {
				t.Errorf("%s folder was moved in a dry run", id)
			}
			want := []string{sizeWouldLine(id, uint64(2*sizeGiB), 1)}
			if got := e.events(id); !reflect.DeepEqual(got, want) {
				t.Errorf("%s events = %q, want %q", id, got, want)
			}
		}
		if got := e.trash.count(); got != 0 {
			t.Errorf("delete calls = %d, want none in dry run", got)
		}
	})
}

func TestSweepSizeReportsWhatItCannotRemove(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	t.Run("live tasks over the limit report on each pass only", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 1\n")
		e.waitDeletes(t)
		id := e.task("working")
		dir := sparseFolder(t, e, id, 2*sizeGiB, base)
		now := base.Add(2 * time.Hour)
		want := sizeOverError(uint64(2*sizeGiB), 1)
		if err := e.tick(now); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("tick 1 error = %v, want %q", err, want)
		}
		if err := e.tick(now.Add(time.Minute)); err != nil {
			t.Fatalf("tick 2 between passes: %v, want no error", err)
		}
		if err := e.tick(now.Add(scratchSweepInterval)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("tick 3 error = %v, want %q", err, want)
		}
		if !exists(dir) {
			t.Error("live task folder was removed")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		inbox := filepath.Join(e.repo, ".anjir2", "inbox")
		entries, err := os.ReadDir(inbox)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ReadDir inbox: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("inbox has %d entries, want no manager message", len(entries))
		}
	})

	t.Run("no error under the limit", func(t *testing.T) {
		e := newSweepEnv(t, false, false, "max_scratch_gb = 20\n")
		e.waitDeletes(t)
		id := e.task("working")
		sparseFolder(t, e, id, 2*sizeGiB, base)
		if err := e.tick(base.Add(2 * time.Hour)); err != nil {
			t.Fatalf("Tick: %v", err)
		}
	})
}
