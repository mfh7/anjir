package handseat

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

const landed = "0123456789abcdef0123456789abcdef01234567"

// reviewTask returns a ledger, a task in status and the ledger path.
func reviewTask(t *testing.T, status string) (*ledger.Ledger, ledger.Task, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	id, err := l.NewTask("a task", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	return l, task, path
}

// addMerge records the newest merge event of a task.
func addMerge(t *testing.T, l *ledger.Ledger, task string) {
	t.Helper()
	if err := l.AddEvent(task, "merge", "landed t/1-x into main as "+landed+"; verified 89abcdef0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
}

// missingWorktree is the stored worktree path of a done task whose land
// removed the directory.
func missingWorktree(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "T-1")
}

// reviewSeat is one reviewing seat.
func reviewSeat() config.Seat {
	return config.Seat{Name: "code-reviewer", Does: config.DoesReview}
}

// TestSeatOpenDoneTaskMakesReviewWorktree: a reviewing seat on a done task
// with a missing worktree adds it at the stored path on the landed commit.
func TestSeatOpenDoneTaskMakesReviewWorktree(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	if err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(fg.adds) != 1 {
		t.Fatalf("adds = %+v, want one", fg.adds)
	}
	got := fg.adds[0]
	if got.repo != filepath.Dir(worktree) || got.dir != worktree || got.branch != "anjir2-review/T-1" || got.rev != landed {
		t.Fatalf("add = %+v, want repo %s dir %s branch anjir2-review/T-1 rev %s", got, filepath.Dir(worktree), worktree, landed)
	}
	events, err := l.Events(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "seat open: review worktree " + worktree + " at " + landed + " (base " + landed + "^)"
	found := false
	for _, e := range events {
		if e.Kind == "dispatch" && e.Line == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want %q", events, want)
	}
	if f.cwd != worktree {
		t.Errorf("pane cwd = %q, want %q", f.cwd, worktree)
	}
}

// TestSeatOpenDoneTaskWithoutMergeEventRefused: a done task with no merge event
// has no landed commit and is refused before a worktree or pane.
func TestSeatOpenDoneTaskWithoutMergeEventRefused(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d)
	if err == nil || !strings.Contains(err.Error(), "has no landed commit") {
		t.Fatalf("error = %v, want the no landed commit refusal", err)
	}
	if len(fg.adds) != 0 {
		t.Fatalf("adds = %+v, want none", fg.adds)
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
}

// TestSeatOpenWriterOnDoneTaskStillRefused: a writing seat opens only on a
// stopped task, even when the done task has a landed commit.
func TestSeatOpenWriterOnDoneTaskStillRefused(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	err := Open(context.Background(), writerInput(task, worktree, promptFile(t, "write\n")), d)
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("error = %v, want a stopped-only refusal", err)
	}
	if len(fg.adds) != 0 {
		t.Fatalf("adds = %+v, want none", fg.adds)
	}
	if f.cwd != "" {
		t.Error("a refused writer created a pane")
	}
}

// TestSeatOpenDoneTaskExistingDirNoAdd: an existing stored path opens as today,
// with no worktree add.
func TestSeatOpenDoneTaskExistingDirNoAdd(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	worktree := t.TempDir()
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	if err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(fg.adds) != 0 {
		t.Fatalf("adds = %+v, want none", fg.adds)
	}
	if f.cwd != worktree {
		t.Errorf("pane cwd = %q, want %q", f.cwd, worktree)
	}
}

// TestSeatOpenRefusedOpenMakesNoWorktree: a refusal after the landed commit is
// found still adds no worktree and records no review event.
func TestSeatOpenRefusedOpenMakesNoWorktree(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	in := launchInput(task, reviewSeat(), worktree, filepath.Join(t.TempDir(), "missing-prompt.txt"))
	err := Open(context.Background(), in, d)
	if err == nil || !strings.Contains(err.Error(), "read the prompt file") {
		t.Fatalf("error = %v, want the prompt read refusal", err)
	}
	if len(fg.adds) != 0 {
		t.Fatalf("adds = %+v, want none", fg.adds)
	}
	events, err := l.Events(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if strings.HasPrefix(e.Line, ReviewTreeEventPrefix) {
			t.Fatalf("events = %+v, want no review worktree event", events)
		}
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
}

// TestSeatOpenReviewEventBeforeAdd: a failed intent event refuses the open and
// the worktree add never runs.
func TestSeatOpenReviewEventBeforeAdd(t *testing.T) {
	testenv.TempDir(t)
	l, task, path := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	ro, err := ledger.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()

	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(ro, f, io.Discard)
	d.Git = fg

	err = Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d)
	if err == nil {
		t.Fatal("Open succeeded with a ledger that cannot record the event")
	}
	if len(fg.adds) != 0 {
		t.Fatalf("adds = %+v, want none", fg.adds)
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
}

// TestSeatOpenFailureAfterAddRemovesTree: a pane failure after the add removes
// the review worktree at once.
func TestSeatOpenFailureAfterAddRemovesTree(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{renameEr: errors.New("rename refused")}
	fg := &fakeGit{head: "sha-base"}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d)
	if err == nil {
		t.Fatal("Open succeeded after a pane failure")
	}
	if len(fg.adds) != 1 {
		t.Fatalf("adds = %+v, want one", fg.adds)
	}
	if len(fg.removes) != 1 {
		t.Fatalf("removes = %+v, want one", fg.removes)
	}
	got := fg.removes[0]
	if got.repo != filepath.Dir(worktree) || got.dir != worktree || got.branch != "anjir2-review/T-1" {
		t.Fatalf("remove = %+v, want repo %s dir %s branch anjir2-review/T-1", got, filepath.Dir(worktree), worktree)
	}
}

// TestSeatOpenLostAddRaceReusesTree: an add error that leaves the directory in
// place reuses the winner's tree and keeps it.
func TestSeatOpenLostAddRaceReusesTree(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base", addErr: errors.New("worktree add failed")}
	fg.onAdd = func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	if err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(fg.adds) != 1 {
		t.Fatalf("adds = %+v, want one", fg.adds)
	}
	if f.cwd != worktree {
		t.Errorf("pane cwd = %q, want %q", f.cwd, worktree)
	}
	if len(fg.removes) != 0 {
		t.Fatalf("removes = %+v, want none", fg.removes)
	}
}

// TestSeatOpenFailedAddRemovesPartialBranch: an add error with no directory
// removes the branch the failed add may have made.
func TestSeatOpenFailedAddRemovesPartialBranch(t *testing.T) {
	testenv.TempDir(t)
	l, task, _ := reviewTask(t, "done")
	addMerge(t, l, task.ID)
	worktree := missingWorktree(t)
	f := &fakeHerdr{}
	fg := &fakeGit{head: "sha-base", addErr: errors.New("worktree add failed")}
	d := handDeps(l, f, io.Discard)
	d.Git = fg

	err := Open(context.Background(), launchInput(task, reviewSeat(), worktree, promptFile(t, "review\n")), d)
	if err == nil || !strings.Contains(err.Error(), "add the review worktree") {
		t.Fatalf("error = %v, want the add refusal", err)
	}
	if len(fg.adds) != 1 {
		t.Fatalf("adds = %+v, want one", fg.adds)
	}
	if len(fg.removes) != 1 {
		t.Fatalf("removes = %+v, want one", fg.removes)
	}
	got := fg.removes[0]
	if got.repo != filepath.Dir(worktree) || got.dir != worktree || got.branch != "anjir2-review/T-1" {
		t.Fatalf("remove = %+v, want repo %s dir %s branch anjir2-review/T-1", got, filepath.Dir(worktree), worktree)
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
}

// TestMergeEventLandedSHA: only a 40-hex commit after " as " is a landed sha.
func TestMergeEventLandedSHA(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{"valid", "landed t/1 into main as " + landed + "; verified 89abcdef0123456789abcdef0123456789abcdef", landed},
		{"no as", "landed t/1 into main " + landed, ""},
		{"short", "landed t/1 into main as 0123456; verified 89abcdef0123456789abcdef0123456789abcdef", ""},
		{"not hex", "landed t/1 into main as " + strings.Repeat("g", 40) + "; verified 89abcdef0123456789abcdef0123456789abcdef", ""},
		{"empty", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := landedSHA(c.line); got != c.want {
				t.Fatalf("landedSHA(%q) = %q, want %q", c.line, got, c.want)
			}
		})
	}
}
