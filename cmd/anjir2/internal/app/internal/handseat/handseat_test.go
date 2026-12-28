package handseat

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeHerdr records the launch calls; Wait returns at once, as a live agent
// would from the test's point of view.
type fakeHerdr struct {
	cwd      string
	labels   []string
	argv     []string
	closed   []string
	waitEr   error
	renameEr error
	onRun    func()
}

func (f *fakeHerdr) NewPane(_ context.Context, cwd string) (string, error) {
	f.cwd = cwd
	return "pane-1", nil
}

func (f *fakeHerdr) RunCommand(_ context.Context, _ string, argv []string) error {
	f.argv = append([]string(nil), argv...)
	if f.onRun != nil {
		f.onRun()
	}
	return nil
}

func (f *fakeHerdr) Rename(_ context.Context, _, label string) error {
	f.labels = append(f.labels, label)
	return f.renameEr
}

func (f *fakeHerdr) Wait(_ context.Context, _ string, _ []string, _ time.Duration) (string, error) {
	return "working", f.waitEr
}

func (f *fakeHerdr) ClosePane(_ context.Context, pane string) error {
	f.closed = append(f.closed, pane)
	return nil
}

// fakeGit answers the branch tip, the dirty paths and the review worktree
// calls of a hand seat's worktree.
type fakeGit struct {
	head     string
	dirty    []string
	headErr  error
	dirtyErr error
	addErr   error
	removeEr error
	adds     []addCall
	removes  []removeCall
	onAdd    func(dir string)
}

type addCall struct {
	repo, dir, branch, rev string
}

type removeCall struct {
	repo, dir, branch string
}

func (f *fakeGit) Head(_, _ string) (string, error) { return f.head, f.headErr }

func (f *fakeGit) DirtyFiles(string) ([]string, error) { return f.dirty, f.dirtyErr }

func (f *fakeGit) AddLandWorktree(repo, dir, branch, rev string) error {
	f.adds = append(f.adds, addCall{repo: repo, dir: dir, branch: branch, rev: rev})
	if f.onAdd != nil {
		f.onAdd(dir)
	}
	return f.addErr
}

func (f *fakeGit) RemoveLandWorktree(repo, dir, branch string) error {
	f.removes = append(f.removes, removeCall{repo: repo, dir: dir, branch: branch})
	return f.removeEr
}

// handTask returns an open ledger with n tasks; the last one has status.
func handTask(t *testing.T, n int, status string) (*ledger.Ledger, ledger.Task) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	var id string
	for range n {
		id, err = l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	return l, task
}

// promptFile writes text to a fresh file and returns its path.
func promptFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prompt.txt")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// handDeps is the wiring of one open: a fake harness, a fake pane client and
// the app's model rule.
func handDeps(l *ledger.Ledger, h Herdr, stderr io.Writer) Deps {
	return Deps{
		Ledger: l,
		Herdr:  h,
		Git:    &fakeGit{head: "sha-base"},
		Exe:    "/usr/local/bin/anjir2",
		Harnesses: map[string]harness.Harness{
			"fake": {Name: "fake", Cmd: "fake-agent", ModelArgs: []string{"--model", "{model}"}, PromptArgs: []string{"--prompt", "{prompt}"}},
		},
		CheckDecision: func(overrides []Override, decision string) error {
			if len(overrides) > 0 && strings.TrimSpace(decision) == "" {
				names := make([]string, len(overrides))
				for i, o := range overrides {
					names[i] = o.Flag
				}
				return errors.New("--model/--harness/--effort overrides need --decision D-n that names them; given: " + strings.Join(names, ", "))
			}
			return nil
		},
		SameModel: func(writer, reviewer config.Lane) bool {
			if writer.Model != "" && reviewer.Model != "" {
				return writer.Model == reviewer.Model
			}
			return writer.Harness == reviewer.Harness
		},
		Stderr: stderr,
	}
}

// launchInput is one valid open on a stopped task.
func launchInput(task ledger.Task, seat config.Seat, worktree, prompt string) Input {
	return Input{
		Repo:       filepath.Dir(worktree),
		Task:       task,
		Worktree:   worktree,
		Seat:       seat,
		Lane:       config.Lane{Harness: "fake", Model: "m1"},
		PromptFile: prompt,
	}
}

// TestSeatOpenLaunchesInWorktreeWithLabel: the pane starts in the stored
// worktree with label "T-n <seat>", as a hand run recorded before RunCommand.
func TestSeatOpenLaunchesInWorktreeWithLabel(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 7, "stopped")
	worktree := t.TempDir()
	f := &fakeHerdr{}
	seat := config.Seat{Name: "code-reviewer", Does: config.DoesReview}
	sawRun := false
	f.onRun = func() {
		runs, err := l.Runs(task.ID)
		if err == nil && len(runs) == 1 && runs[0].Status == "running" && runs[0].Origin == ledger.OriginHand {
			sawRun = true
		}
	}

	err := Open(context.Background(), launchInput(task, seat, worktree, promptFile(t, "review it\n")), handDeps(l, f, io.Discard))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if f.cwd != worktree {
		t.Errorf("pane cwd = %q, want %q", f.cwd, worktree)
	}
	if len(f.labels) != 1 || f.labels[0] != "T-7 code-reviewer" {
		t.Errorf("labels = %v, want T-7 code-reviewer", f.labels)
	}
	if !sawRun {
		t.Error("the hand run was not running when RunCommand ran")
	}
	runs, err := l.Runs(task.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].Origin != ledger.OriginHand || runs[0].Role != "code-reviewer" || runs[0].Status != "running" {
		t.Fatalf("run = %+v, want a running hand run of code-reviewer", runs[0])
	}
	events, err := l.Events(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Kind == "dispatch" && strings.HasPrefix(e.Line, "hand seat code-reviewer on fake/m1 pane pane-1") {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want the hand dispatch line", events)
	}
	if len(f.argv) == 0 || !strings.Contains(strings.Join(f.argv, " "), "anjir2 report T-7 --role reviewer -") {
		t.Fatalf("prompt does not name the report command: %v", f.argv)
	}
}

// TestSeatOpenRefusesOpenTask: only a stopped or done task takes a hand seat,
// and a refusal starts no pane and records no run.
func TestSeatOpenRefusesOpenTask(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "open")
	f := &fakeHerdr{}
	err := Open(context.Background(), launchInput(task, config.Seat{Name: "code-reviewer", Does: config.DoesReview}, t.TempDir(), promptFile(t, "review\n")), handDeps(l, f, io.Discard))
	if err == nil || !strings.Contains(err.Error(), "stopped or done") {
		t.Fatalf("error = %v, want a stopped or done refusal", err)
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
	if runs, _ := l.Runs(task.ID); len(runs) != 0 {
		t.Fatalf("runs = %v, want none", runs)
	}
}

// writerInput is one valid open of the task's own writing seat.
func writerInput(task ledger.Task, worktree, prompt string) Input {
	in := launchInput(task, config.Seat{Name: "code-writer", Does: config.DoesWrite}, worktree, prompt)
	in.WriterSeat = "code-writer"
	in.Stored = &flow.Request{Seat: "code-writer", Scope: []string{"internal/flow/"}}
	return in
}

// TestSeatOpenWriterOnStoppedTask: a hand writer opens on a stopped task with
// the base sha and the scope in its event and prompt.
func TestSeatOpenWriterOnStoppedTask(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	worktree := t.TempDir()
	f := &fakeHerdr{}
	if err := Open(context.Background(), writerInput(task, worktree, promptFile(t, "write it\n")), handDeps(l, f, io.Discard)); err != nil {
		t.Fatalf("Open: %v", err)
	}
	runs, err := l.Runs(task.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].Origin != ledger.OriginHand || runs[0].Role != "code-writer" || runs[0].Status != "running" {
		t.Fatalf("run = %+v, want a running hand run of code-writer", runs[0])
	}
	events, err := l.Events(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	line := "hand writer code-writer on fake/m1 pane pane-1 from sha-base, dirty: none"
	found := false
	for _, e := range events {
		if e.Kind == "dispatch" && e.Line == line {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want %q", events, line)
	}
	prompt := strings.Join(f.argv, " ")
	for _, want := range []string{"you may change files only under these paths: internal/flow/", "do not commit; do not push; do not merge", "'/usr/local/bin/anjir2' report T-1 -"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q: %s", want, prompt)
		}
	}
}

// TestSeatOpenWriterRefusesDoneTask: a writing seat opens only on a stopped
// task; a done task is refused.
func TestSeatOpenWriterRefusesDoneTask(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "done")
	f := &fakeHerdr{}
	err := Open(context.Background(), writerInput(task, t.TempDir(), promptFile(t, "write\n")), handDeps(l, f, io.Discard))
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("error = %v, want a stopped-only refusal", err)
	}
	if f.cwd != "" {
		t.Error("a refused writer created a pane")
	}
}

// TestSeatOpenWriterRefusesOtherWritingSeat: only the task's own writer seat
// may be opened as a writer.
func TestSeatOpenWriterRefusesOtherWritingSeat(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{}
	in := writerInput(task, t.TempDir(), promptFile(t, "write\n"))
	in.WriterSeat = "doc-writer"
	err := Open(context.Background(), in, handDeps(l, f, io.Discard))
	if err == nil || !strings.Contains(err.Error(), "only the task's own writer seat doc-writer may be opened as a writer") {
		t.Fatalf("error = %v, want the W2 refusal", err)
	}
	if f.cwd != "" {
		t.Error("a refused writing seat created a pane")
	}
}

// TestSeatOpenWriterAcceptsDirtyWorktree: a dirty worktree is accepted and its
// paths are recorded in the dispatch event.
func TestSeatOpenWriterAcceptsDirtyWorktree(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{}
	d := handDeps(l, f, io.Discard)
	d.Git = &fakeGit{head: "sha-base", dirty: []string{"a.go", "b.go"}}
	if err := Open(context.Background(), writerInput(task, t.TempDir(), promptFile(t, "write\n")), d); err != nil {
		t.Fatalf("Open: %v", err)
	}
	events, err := l.Events(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Kind == "dispatch" && strings.Contains(e.Line, "dirty: a.go, b.go") {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want the dirty paths", events)
	}
}

// TestSeatOpenWriterRefusesReviewerModel: a hand writer on the reviewer's model
// is not independent and is refused, also when the review may only go back to
// that model.
func TestSeatOpenWriterRefusesReviewerModel(t *testing.T) {
	same, other := config.Lane{Harness: "fake", Model: "m1"}, config.Lane{Harness: "fake", Model: "m9"}
	for _, stored := range []flow.Request{
		{Reviewer: same},
		{Reviewer: other, ReviewerBefore: []flow.Lane{same}},
	} {
		testenv.TempDir(t)
		l, task := handTask(t, 1, "stopped")
		f := &fakeHerdr{}
		in := writerInput(task, t.TempDir(), promptFile(t, "write\n"))
		stored.Seat, stored.Tier = "code-writer", flow.TierReviewed
		in.Stored = &stored
		err := Open(context.Background(), in, handDeps(l, f, io.Discard))
		if err == nil || !strings.Contains(err.Error(), "the same model as the task's reviewer fake/m1") {
			t.Fatalf("error = %v, want the same-model refusal", err)
		}
		if f.cwd != "" {
			t.Error("a refused writer created a pane")
		}
	}
}

// TestSeatOpenRefusesSameModelAsWriter: the review must be independent of the
// task's last writer run.
func TestSeatOpenRefusesSameModelAsWriter(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{}
	in := launchInput(task, config.Seat{Name: "code-reviewer", Does: config.DoesReview}, t.TempDir(), promptFile(t, "review\n"))
	in.Writer = &ledger.Run{Harness: "fake", Model: "m1"}
	err := Open(context.Background(), in, handDeps(l, f, io.Discard))
	if err == nil || !strings.Contains(err.Error(), "same model") {
		t.Fatalf("error = %v, want the same-model refusal", err)
	}
	if f.cwd != "" {
		t.Error("a refused open created a pane")
	}
}

// TestSeatOpenOverrideNeedsDecision: a lane override needs a decision, by the
// same check run uses.
func TestSeatOpenOverrideNeedsDecision(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{}
	in := launchInput(task, config.Seat{Name: "code-reviewer", Does: config.DoesReview}, t.TempDir(), promptFile(t, "review\n"))
	in.Overrides = []Override{{Flag: "--model", Value: "m2"}}
	err := Open(context.Background(), in, handDeps(l, f, io.Discard))
	if err == nil || !strings.Contains(err.Error(), "--decision") {
		t.Fatalf("error = %v, want the decision refusal", err)
	}
	if f.cwd != "" {
		t.Error("a refused override created a pane")
	}
}

// TestSeatOpenAgentNotStartedEndsRun: a wait that finds no agent ends the run
// as agent-not-started, closes the pane and returns the error.
func TestSeatOpenAgentNotStartedEndsRun(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{waitEr: errors.New("agent_not_found")}
	err := Open(context.Background(), launchInput(task, config.Seat{Name: "code-reviewer", Does: config.DoesReview}, t.TempDir(), promptFile(t, "review\n")), handDeps(l, f, io.Discard))
	if err == nil {
		t.Fatal("Open succeeded with no agent")
	}
	runs, err := l.Runs(task.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].Status != "stopped" || !runs[0].Reason.Valid || runs[0].Reason.String != "agent-not-started" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want stopped with reason agent-not-started", runs[0])
	}
	if len(f.closed) != 1 || f.closed[0] != "pane-1" {
		t.Fatalf("closed = %v, want pane-1", f.closed)
	}
}

// TestSeatOpenRenameFailureEndsRun: a rename failure after the run is recorded
// ends it agent-not-started, closes the pane and makes Open fail.
func TestSeatOpenRenameFailureEndsRun(t *testing.T) {
	testenv.TempDir(t)
	l, task := handTask(t, 1, "stopped")
	f := &fakeHerdr{renameEr: errors.New("rename refused")}
	err := Open(context.Background(), launchInput(task, config.Seat{Name: "code-reviewer", Does: config.DoesReview}, t.TempDir(), promptFile(t, "review\n")), handDeps(l, f, io.Discard))
	if err == nil {
		t.Fatal("Open succeeded after a rename failure")
	}
	runs, err := l.Runs(task.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].Status != "stopped" || !runs[0].Reason.Valid || runs[0].Reason.String != "agent-not-started" {
		t.Fatalf("run = %+v, want stopped with reason agent-not-started", runs[0])
	}
	if len(f.closed) != 1 || f.closed[0] != "pane-1" {
		t.Fatalf("closed = %v, want pane-1", f.closed)
	}
}
