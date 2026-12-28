package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// sweepReaper is a flow.Reaper for the sweeper tests: it returns fixed targets
// and error, may run a hook inside Plan, and records whether Stop was called.
type sweepReaper struct {
	mu         sync.Mutex
	plans      int
	targets    []proc.Proc
	planErr    error
	hook       func()
	stopCalled bool
}

func (r *sweepReaper) Plan(_ context.Context, _ string, _ []string) ([]proc.Proc, error) {
	r.mu.Lock()
	r.plans++
	hook := r.hook
	targets := r.targets
	planErr := r.planErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return targets, planErr
}

func (r *sweepReaper) Stop(_ context.Context, _ []proc.Proc) (reap.Report, error) {
	r.mu.Lock()
	r.stopCalled = true
	r.mu.Unlock()
	return reap.Report{}, nil
}

func (r *sweepReaper) Left(context.Context, []proc.Proc) ([]proc.Proc, error) {
	return nil, nil
}

func (r *sweepReaper) stops() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopCalled
}

// sweepTrash records calls of the sweeper's delete function and waits for the
// goroutines to finish, so a test never ends while one runs.
type sweepTrash struct {
	mu      sync.Mutex
	cond    *sync.Cond
	calls   int
	running int
	err     error
	block   chan struct{}
}

func newSweepTrash() *sweepTrash {
	f := &sweepTrash{}
	f.cond = sync.NewCond(&f.mu)
	return f
}

func (f *sweepTrash) delete(_ string) error {
	f.mu.Lock()
	f.calls++
	f.running++
	block := f.block
	err := f.err
	f.cond.Broadcast()
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	f.mu.Lock()
	f.running--
	f.cond.Broadcast()
	f.mu.Unlock()
	return err
}

func (f *sweepTrash) waitRunning(t *testing.T, n int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.running < n {
		f.cond.Wait()
	}
}

func (f *sweepTrash) waitIdle(t *testing.T, calls int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.calls < calls || f.running > 0 {
		f.cond.Wait()
	}
}

func (f *sweepTrash) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// sweepEnv is one repository with a watchdog loop and its real sweeper, over
// fakes for the reaper and the trash delete.
type sweepEnv struct {
	t      *testing.T
	repo   string
	l      *ledger.Ledger
	a      *App
	reaper *sweepReaper
	trash  *sweepTrash
	sweep  *scratchSweeper
}

func newSweepEnv(t *testing.T, keepPanes, dryRun bool, extra ...string) *sweepEnv {
	t.Helper()
	testenv.TempDir(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"true\"\n"
	if keepPanes {
		content += "keep_panes = true\n"
	}
	for _, line := range extra {
		content += line
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	r := &sweepReaper{}
	tr := newSweepTrash()
	a := New(Opts{Reap: r, Herdr: &watchdogRunner{}, Stderr: &strings.Builder{}})
	lp := a.watchdogLoop(l, repo, p, WatchdogOpts{DryRun: dryRun})
	sw, ok := lp.Sweep.(*scratchSweeper)
	if !ok {
		t.Fatalf("loop.Sweep = %T, want *scratchSweeper", lp.Sweep)
	}
	sw.emptyTrash = tr.delete
	return &sweepEnv{t: t, repo: repo, l: l, a: a, reaper: r, trash: tr, sweep: sw}
}

func (e *sweepEnv) task(status string) string {
	e.t.Helper()
	id, err := e.l.NewTask("task", "one-shot", "")
	if err != nil {
		e.t.Fatalf("NewTask: %v", err)
	}
	if status != "open" {
		if err := e.l.SetStatus(id, status); err != nil {
			e.t.Fatalf("SetStatus %s %s: %v", id, status, err)
		}
	}
	return id
}

// folder makes the scratch folder name under the repository's root with one
// file of content, and returns the folder path.
func (e *sweepEnv) folder(name, content string) string {
	e.t.Helper()
	dir := filepath.Join(scratch.Root(e.repo), name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *sweepEnv) tick(now time.Time) error {
	return e.sweep.Tick(context.Background(), now)
}

func (e *sweepEnv) events(id string) []string {
	e.t.Helper()
	all, err := e.l.Events(id)
	if err != nil {
		e.t.Fatalf("Events(%s): %v", id, err)
	}
	var out []string
	for _, ev := range all {
		if ev.Kind == "watchdog" {
			out = append(out, ev.Line)
		}
	}
	return out
}

// ageScratch sets the modification time of path and every entry under it.
func ageScratch(t *testing.T, path string, when time.Time) {
	t.Helper()
	err := filepath.WalkDir(path, func(p string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(p, when, when)
	})
	if err != nil {
		t.Fatalf("age %s: %v", path, err)
	}
}

func removedLine(name string, size uint64, status string) string {
	return fmt.Sprintf("scratch: removed %s (%s), left behind after the task was %s", name, spaceText(size), status)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestSweepRemovesFinishedFolders(t *testing.T) {
	e := newSweepEnv(t, false, false)
	doneID := e.task("done")
	closedID := e.task("closed")
	doneDir := e.folder(doneID, "1234")
	doneReview := e.folder(doneID+".review", "123456")
	closedDir := e.folder(closedID, "12345678")
	closedReview := e.folder(closedID+".review", "1")
	now := time.Now()

	for i := 0; i < 2; i++ {
		if err := e.tick(now.Add(time.Duration(i) * time.Minute)); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	for _, dir := range []string{doneDir, doneReview, closedDir, closedReview} {
		if exists(dir) {
			t.Errorf("folder %s still there", dir)
		}
	}
	wantDone := []string{
		removedLine(doneID, 4, "done"),
		removedLine(doneID+".review", 6, "done"),
	}
	if got := e.events(doneID); !reflect.DeepEqual(got, wantDone) {
		t.Errorf("done events = %q, want %q", got, wantDone)
	}
	wantClosed := []string{
		removedLine(closedID, 8, "closed"),
		removedLine(closedID+".review", 1, "closed"),
	}
	if got := e.events(closedID); !reflect.DeepEqual(got, wantClosed) {
		t.Errorf("closed events = %q, want %q", got, wantClosed)
	}
	if err := e.tick(now.Add(2 * time.Minute)); err != nil {
		t.Fatalf("later tick: %v", err)
	}
	if got := e.events(doneID); !reflect.DeepEqual(got, wantDone) {
		t.Errorf("done events after a later sweep = %q, want unchanged", got)
	}
	if got := e.events(closedID); !reflect.DeepEqual(got, wantClosed) {
		t.Errorf("closed events after a later sweep = %q, want unchanged", got)
	}
	e.trash.waitIdle(t, 1)
}

func TestSweepTakesOnlyTheOldReviewFolderOfAStoppedTask(t *testing.T) {
	t.Run("old review removed and task folder kept", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("stopped")
		taskDir := e.folder(id, "keep")
		reviewDir := e.folder(id+".review", "old")
		now := time.Now()
		ageScratch(t, reviewDir, now.Add(-2*time.Hour))
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if exists(reviewDir) {
			t.Errorf("old review folder still there")
		}
		if !exists(taskDir) {
			t.Errorf("task folder was removed")
		}
		want := []string{removedLine(id+".review", 3, "stopped")}
		if got := e.events(id); !reflect.DeepEqual(got, want) {
			t.Errorf("events = %q, want %q", got, want)
		}
		e.trash.waitIdle(t, 1)
	})
	t.Run("review changed within the hour stays", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("stopped")
		taskDir := e.folder(id, "keep")
		reviewDir := e.folder(id+".review", "old")
		deep := filepath.Join(reviewDir, "deep", "nested", "file.txt")
		if err := os.MkdirAll(filepath.Dir(deep), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(deep, []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		ageScratch(t, reviewDir, now.Add(-2*time.Hour))
		recent := now.Add(-30 * time.Minute)
		if err := os.Chtimes(deep, recent, recent); err != nil {
			t.Fatal(err)
		}
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(reviewDir) || !exists(taskDir) {
			t.Errorf("folders must stay: review %v task %v", exists(reviewDir), exists(taskDir))
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
	t.Run("running run keeps the review", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("stopped")
		taskDir := e.folder(id, "keep")
		reviewDir := e.folder(id+".review", "old")
		now := time.Now()
		ageScratch(t, reviewDir, now.Add(-2*time.Hour))
		if _, err := e.l.StartRun(id, "worker", "pi", "", "pane-1", ""); err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(reviewDir) || !exists(taskDir) {
			t.Errorf("folders must stay: review %v task %v", exists(reviewDir), exists(taskDir))
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
	t.Run("keep_panes keeps the review", func(t *testing.T) {
		e := newSweepEnv(t, true, false)
		id := e.task("stopped")
		taskDir := e.folder(id, "keep")
		reviewDir := e.folder(id+".review", "old")
		now := time.Now()
		ageScratch(t, reviewDir, now.Add(-2*time.Hour))
		if err := e.tick(now); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(reviewDir) || !exists(taskDir) {
			t.Errorf("folders must stay: review %v task %v", exists(reviewDir), exists(taskDir))
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
}

func TestSweepKeepsLiveUnknownAndHandRunFolders(t *testing.T) {
	e := newSweepEnv(t, false, false)
	live := map[string]string{}
	for _, status := range []string{"open", "working", "review", "ready"} {
		id := e.task(status)
		live[id] = e.folder(id, "live")
		e.folder(id+".review", "live")
	}
	doneID := e.task("done")
	doneDir := e.folder(doneID, "keep")
	doneReview := e.folder(doneID+".review", "keep")
	if _, err := e.l.StartHandRun(doneID, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	unknown := e.folder("T-99", "unknown")
	unknownReview := e.folder("T-99.review", "unknown")
	now := time.Now()
	for i := 0; i < 2; i++ {
		if err := e.tick(now.Add(time.Duration(i) * time.Minute)); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	for id, dir := range live {
		if !exists(dir) || !exists(filepath.Join(scratch.Root(e.repo), id+".review")) {
			t.Errorf("live task %s lost a folder", id)
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("live task %s events = %q, want none", id, got)
		}
	}
	for _, dir := range []string{doneDir, doneReview, unknown, unknownReview} {
		if !exists(dir) {
			t.Errorf("folder %s was removed", dir)
		}
	}
	if got := e.events(doneID); len(got) != 0 {
		t.Errorf("done task with a running hand run events = %q, want none", got)
	}
	e.trash.waitIdle(t, 1)
}

func TestSweepKeepsAFolderWithAProcess(t *testing.T) {
	t.Run("a target keeps the folders", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("done")
		dir := e.folder(id, "x")
		review := e.folder(id+".review", "x")
		e.reaper.targets = []proc.Proc{{PID: 50, Command: "sleep 100"}}
		if err := e.tick(time.Now()); err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if !exists(dir) || !exists(review) {
			t.Error("folders with a target were removed")
		}
		if e.reaper.stops() {
			t.Error("Stop was called")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
	t.Run("a plan error is reported and keeps the folders", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("done")
		dir := e.folder(id, "x")
		review := e.folder(id+".review", "x")
		e.reaper.planErr = errors.New("plan broke")
		err := e.tick(time.Now())
		if err == nil || !strings.Contains(err.Error(), "plan broke") {
			t.Fatalf("Tick error = %v, want the plan error", err)
		}
		if !exists(dir) || !exists(review) {
			t.Error("folders with a failed plan were removed")
		}
		if e.reaper.stops() {
			t.Error("Stop was called")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
	t.Run("a LeftAlone keeps the folders silently", func(t *testing.T) {
		e := newSweepEnv(t, false, false)
		id := e.task("done")
		dir := e.folder(id, "x")
		review := e.folder(id+".review", "x")
		e.reaper.planErr = &reap.LeftAlone{Procs: []proc.Proc{{PID: 7, Command: "node x", Cwd: "/x"}}}
		if err := e.tick(time.Now()); err != nil {
			t.Fatalf("Tick: %v, want silence for LeftAlone", err)
		}
		if !exists(dir) || !exists(review) {
			t.Error("folders with a LeftAlone were removed")
		}
		if e.reaper.stops() {
			t.Error("Stop was called")
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		e.trash.waitIdle(t, 1)
	})
}

func TestSweepReadsTheStatusAfterTheChecks(t *testing.T) {
	e := newSweepEnv(t, false, false)
	id := e.task("done")
	dir := e.folder(id, "x")
	review := e.folder(id+".review", "x")
	e.reaper.hook = func() {
		if err := e.l.SetStatus(id, "working"); err != nil {
			t.Errorf("SetStatus in hook: %v", err)
		}
	}
	if err := e.tick(time.Now()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if !exists(dir) || !exists(review) {
		t.Error("folders were removed though the status changed before the ledger read")
	}
	if got := e.events(id); len(got) != 0 {
		t.Errorf("events = %q, want none", got)
	}
	e.trash.waitIdle(t, 1)
}

func TestSweepOneTaskPerTickAndHourly(t *testing.T) {
	e := newSweepEnv(t, false, false)
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ids := map[string]string{}
	for _, status := range []string{"done", "done", "done"} {
		id := e.task(status)
		ids[id] = e.folder(id, "x")
	}
	// The fixture has T-1..T-3 as done; T-4 is added later.
	tasks := []string{"T-1", "T-2", "T-3"}
	if err := e.tick(base); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if exists(ids[tasks[0]]) || !exists(ids[tasks[1]]) || !exists(ids[tasks[2]]) {
		t.Errorf("tick 1: folders after one tick: T-1 %v T-2 %v T-3 %v", exists(ids[tasks[0]]), exists(ids[tasks[1]]), exists(ids[tasks[2]]))
	}
	late := e.task("done")
	lateDir := e.folder(late, "late")
	if err := e.tick(base.Add(time.Minute)); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if exists(ids[tasks[1]]) || !exists(ids[tasks[2]]) || !exists(lateDir) {
		t.Errorf("tick 2: folders after two ticks: T-2 %v T-3 %v late %v", exists(ids[tasks[1]]), exists(ids[tasks[2]]), exists(lateDir))
	}
	if err := e.tick(base.Add(59 * time.Minute)); err != nil {
		t.Fatalf("tick 3: %v", err)
	}
	if exists(ids[tasks[2]]) || !exists(lateDir) {
		t.Errorf("tick 3 before the hour: T-3 %v late %v; want T-3 judged and late not listed yet", exists(ids[tasks[2]]), exists(lateDir))
	}
	if err := e.tick(base.Add(60 * time.Minute)); err != nil {
		t.Fatalf("tick 4: %v", err)
	}
	if exists(lateDir) {
		t.Errorf("tick 4 at the hour: late folder still there")
	}
	e.trash.waitIdle(t, 1)
}

func TestSweepDryRunRemovesNothing(t *testing.T) {
	e := newSweepEnv(t, false, true)
	id := e.task("done")
	dir := e.folder(id, "1234")
	review := e.folder(id+".review", "123456")
	base := time.Now()
	if err := e.tick(base); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if err := e.tick(base.Add(2 * time.Hour)); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if !exists(dir) || !exists(review) {
		t.Error("dry run moved a folder")
	}
	want := []string{
		fmt.Sprintf("scratch: would remove %s (%s), %s (%s), left behind after the task was done", id, spaceText(4), id+".review", spaceText(6)),
	}
	if got := e.events(id); !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run events = %q, want %q", got, want)
	}
	entries, err := os.ReadDir(scratch.Root(e.repo))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "trash-") {
			t.Errorf("dry run moved %s into the trash", entry.Name())
		}
	}
	if got := e.trash.count(); got != 0 {
		t.Errorf("delete calls = %d, want none in dry run", got)
	}
}

func TestSweepRefusesALinkedRoot(t *testing.T) {
	t.Run("listing", func(t *testing.T) {
		e := newSweepEnv(t, false, true)
		id := e.task("done")
		target := t.TempDir()
		if err := os.MkdirAll(filepath.Join(target, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, id, "file.txt"), []byte("1234"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, scratch.Root(e.repo)); err != nil {
			t.Fatal(err)
		}
		if err := e.tick(time.Now()); !errors.Is(err, scratch.ErrRefused) {
			t.Fatalf("Tick error = %v, want ErrRefused", err)
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		if !exists(filepath.Join(target, id, "file.txt")) {
			t.Error("target folder changed")
		}
	})
	t.Run("measuring", func(t *testing.T) {
		e := newSweepEnv(t, false, true)
		id := e.task("done")
		target := t.TempDir()
		if err := os.MkdirAll(filepath.Join(target, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, id, "file.txt"), []byte("1234"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, scratch.Root(e.repo)); err != nil {
			t.Fatal(err)
		}
		if err := e.sweep.judge(context.Background(), id, time.Now()); !errors.Is(err, scratch.ErrRefused) {
			t.Fatalf("judge error = %v, want ErrRefused", err)
		}
		if got := e.events(id); len(got) != 0 {
			t.Errorf("events = %q, want none", got)
		}
		if !exists(filepath.Join(target, id, "file.txt")) {
			t.Error("target folder changed")
		}
	})
}

func TestSweepRenamesTheBatchBeforeWritingEvents(t *testing.T) {
	e := newSweepEnv(t, false, false)
	id := e.task("done")
	dir := e.folder(id, "1234")
	review := e.folder(id+".review", "123456")
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(e.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	defer conn.ExecContext(ctx, "ROLLBACK")
	done := make(chan error, 1)
	go func() { done <- e.tick(time.Now()) }()
	deadline := time.Now().Add(2 * time.Second)
	for exists(dir) || exists(review) {
		if time.Now().After(deadline) {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
			<-done
			t.Fatalf("folders still there while the event write is blocked: task %v review %v", exists(dir), exists(review))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := conn.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Tick: %v", err)
	}
	e.trash.waitIdle(t, 1)
	if got := e.events(id); len(got) != 2 {
		t.Errorf("events = %q, want two removed lines", got)
	}
}

func tickWithin(t *testing.T, s *scratchSweeper, now time.Time) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.Tick(context.Background(), now) }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Tick waited for the trash delete")
		return nil
	}
}

func TestSweepTickDoesNotWaitForTheDelete(t *testing.T) {
	e := newSweepEnv(t, false, false)
	id1 := e.task("done")
	id2 := e.task("done")
	dir1 := e.folder(id1, "x")
	dir2 := e.folder(id2, "x")
	block := make(chan struct{})
	e.trash.block = block
	base := time.Now()
	if err := tickWithin(t, e.sweep, base); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	e.trash.waitRunning(t, 1)
	if got := e.trash.count(); got != 1 {
		t.Fatalf("delete calls after tick 1 = %d, want 1", got)
	}
	if err := tickWithin(t, e.sweep, base.Add(time.Minute)); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if got := e.trash.count(); got != 1 {
		t.Errorf("delete calls after tick 2 = %d, want still 1", got)
	}
	if exists(dir1) || exists(dir2) {
		t.Errorf("folders still at their names: %v, %v", exists(dir1), exists(dir2))
	}
	close(block)
	e.trash.waitIdle(t, 1)
}
