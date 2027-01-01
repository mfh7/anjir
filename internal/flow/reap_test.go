package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// fakeReaper records each plan (its pane) and stop with the number of panes
// closed by then, and the marks of the last plan. targets/planErr are the first
// plan, targets2/planErr2 the second and left/leftErr the Left call; the zero
// value of left means nothing is left.
type fakeReaper struct {
	h                *fakeHerdr
	marks            []string
	targets          []proc.Proc
	report           reap.Report
	planErr, stopErr error
	targets2         []proc.Proc
	planErr2         error
	left             []proc.Proc
	leftErr          error
	plans            int
	calls            []string
}

func (f *fakeReaper) Plan(_ context.Context, pane string, marks []string) ([]proc.Proc, error) {
	f.calls = append(f.calls, fmt.Sprintf("plan %s, %d closed", pane, len(f.h.closed)))
	f.marks = marks
	f.plans++
	if f.plans > 1 {
		return f.targets2, f.planErr2
	}
	return f.targets, f.planErr
}

func (f *fakeReaper) Left(_ context.Context, targets []proc.Proc) ([]proc.Proc, error) {
	f.calls = append(f.calls, fmt.Sprintf("left %d targets", len(targets)))
	return f.left, f.leftErr
}
func (f *fakeReaper) Stop(context.Context, []proc.Proc) (reap.Report, error) {
	f.calls = append(f.calls, fmt.Sprintf("stop, %d closed", len(f.h.closed)))
	return f.report, f.stopErr
}

// outsideReaps is the text of each part of finalize's joined error that
// starts with "reap" and is marked outside.
func outsideReaps(err error) []string {
	var out []string
	for _, e := range err.(interface{ Unwrap() []error }).Unwrap() {
		if strings.HasPrefix(e.Error(), "reap") && isOutside(e) {
			out = append(out, e.Error())
		}
	}
	return out
}

// TestFinalizeReapsAfterTheClose: finalize plans the pane's processes and the
// orphans of the scratch folder and worktree before the pane closes, signals
// them after it closed, returns the reap line as an outside warning and keeps
// its cause; with KeepPanes it plans and signals nothing.
func TestFinalizeReapsAfterTheClose(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "wt", "T-1")
	f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}, {PID: 8}}, report: reap.Report{Stopped: []int{7, 8}, Killed: []int{8}}}
	e.deps.Reap = f
	marks, warn := ReapMarks(e.repo, id, wt)
	if warn != nil {
		t.Fatalf("ReapMarks warning = %v, want nil", warn)
	}
	err = e.deps.finalize(context.Background(), e.repo, id, runs, wt, "pane-1", "worker timeout", "stopped", errors.New("timeout"))
	if got, want := outsideReaps(err), []string{"reap: stopped 2 processes (pids 7 8) (killed: pids 8)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("outside reap parts of %v = %q, want %q", err, got, want)
	}
	if want := []string{"plan pane-1, 0 closed", "stop, 1 closed", "left 2 targets", "plan , 1 closed"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("reaper calls = %q, want %q", f.calls, want)
	}
	if got := eventLines(t, e.led, id, "watchdog"); !reflect.DeepEqual(got, []string{"reap: stopped 2 processes (pids 7 8) (killed: pids 8); checked, no process of this task is left"}) {
		t.Errorf("watchdog events = %q, want one reap line after the stop", got)
	}
	if !slices.Contains(f.marks, scratch.RoundDir(e.repo, id)) {
		t.Errorf("marks = %q, want the review round's folder among them", f.marks)
	}
	if len(f.marks) == 0 || f.marks[0] != scratch.Dir(e.repo, id) || f.marks[len(f.marks)-1] != wt || !reflect.DeepEqual(f.marks, marks) {
		t.Errorf("marks = %q, want the scratch folder first and the worktree last", f.marks)
	}
	if got := eventLines(t, e.led, id, "cause"); !reflect.DeepEqual(got, []string{causeUnset}) {
		t.Errorf("cause events = %q, want one %q", got, causeUnset)
	}

	e, id, runs = finalizeFixture(t)
	f = &fakeReaper{h: e.herdr}
	e.deps.Reap, e.deps.KeepPanes = f, true
	_ = e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause"))
	if len(f.calls) != 0 || len(e.herdr.closed) != 0 {
		t.Errorf("KeepPanes: reaper calls %v, closed %v; want none", f.calls, e.herdr.closed)
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Errorf("KeepPanes: watchdog events = %q, want none", got)
	}

	e, id, runs = finalizeFixture(t)
	f = &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
	e.deps.Reap = f
	err = e.deps.finalize(context.Background(), e.repo, id, runs, wt, "", "boom", "stopped", errors.New("cause"))
	if want := []string{"plan , 0 closed", "stop, 0 closed", "left 1 targets", "plan , 0 closed"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("empty pane: reaper calls = %q, want %q", f.calls, want)
	}
	if got, want := outsideReaps(err), []string{"reap: stopped 1 process (pids 7)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("empty pane: outside reap parts of %v = %q, want %q", err, got, want)
	}
	if got := eventLines(t, e.led, id, "watchdog"); !reflect.DeepEqual(got, []string{"reap: stopped 1 process (pids 7); checked, no process of this task is left"}) {
		t.Errorf("empty pane: watchdog events = %q, want one reap line", got)
	}
	if len(e.herdr.closed) != 0 {
		t.Errorf("empty pane: closed = %v, want none", e.herdr.closed)
	}
}

// TestFinalizeReapFailureIsAWarning: a failed plan or stop is one error marked
// outside in the chain; the pane still closes, the stop still runs on the
// planned targets and the cause stays the flow's.
func TestFinalizeReapFailureIsAWarning(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 9}}, planErr: errors.New("pane w1: herdr down"), stopErr: errors.New("signal 9: operation not permitted")}
	e.deps.Reap = f
	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause"))
	if got, want := outsideReaps(err), []string{"reap: pane w1: herdr down", "reap: signal 9: operation not permitted"}; !reflect.DeepEqual(got, want) {
		t.Errorf("outside reap parts of %v = %q, want %q", err, got, want)
	}
	if want := []string{"plan pane-1, 0 closed", "stop, 1 closed", "left 1 targets", "plan , 1 closed"}; !reflect.DeepEqual(f.calls, want) || !reflect.DeepEqual(e.herdr.closed, []string{"pane-1"}) {
		t.Errorf("reaper calls %q, closed %v; want %q and the pane closed", f.calls, e.herdr.closed, want)
	}
	if got := eventLines(t, e.led, id, "watchdog"); !reflect.DeepEqual(got, []string{"reap: signal 9: operation not permitted; not checked: reap: pane w1: herdr down"}) {
		t.Errorf("watchdog events = %q, want the not checked line", got)
	}
	if got := eventLines(t, e.led, id, "cause"); !reflect.DeepEqual(got, []string{causeUnset}) {
		t.Errorf("cause events = %q, want one %q", got, causeUnset)
	}
	wantStatus(t, e.led, id, "stopped")
}

// hangingClose is a herdr whose ClosePane blocks until its context ends and
// records the deadline it was given; every other call goes to inner.
type hangingClose struct {
	inner Herdr
	got   time.Duration
}

func (h *hangingClose) ClosePane(ctx context.Context, pane string) error {
	if d, ok := ctx.Deadline(); ok {
		h.got = time.Until(d)
	}
	<-ctx.Done() // a hung herdr close: only the bound ends it
	return ctx.Err()
}
func (h *hangingClose) NewPane(ctx context.Context, dir string) (string, error) {
	return h.inner.NewPane(ctx, dir)
}
func (h *hangingClose) RunCommand(ctx context.Context, pane string, argv []string) error {
	return h.inner.RunCommand(ctx, pane, argv)
}
func (h *hangingClose) Rename(ctx context.Context, pane, label string) error {
	return h.inner.Rename(ctx, pane, label)
}
func (h *hangingClose) Wait(ctx context.Context, pane string, states []string, timeout time.Duration) (string, error) {
	return h.inner.Wait(ctx, pane, states, timeout)
}
func (h *hangingClose) Prompt(ctx context.Context, pane, text string) error {
	return h.inner.Prompt(ctx, pane, text)
}
func (h *hangingClose) Interrupt(ctx context.Context, pane string) error {
	return h.inner.Interrupt(ctx, pane)
}
func (h *hangingClose) PaneState(ctx context.Context, pane string) (herdr.PaneState, error) {
	return h.inner.PaneState(ctx, pane)
}

// TestFinalizeCloseBound: the pane close runs on its own short bound
// (CloseBound, not the finalize context, which has no cancel): a hung close
// ends at the bound, is one outside warning, and StopReap still runs on the
// targets the plan read. The bound is injectable, so the test waits a short
// injected bound, not a real 10 s.
func TestFinalizeCloseBound(t *testing.T) {
	old := closeReapBound
	bound := 20 * time.Millisecond
	closeReapBound = func() (close, reap time.Duration) { return bound, ReapBound }
	t.Cleanup(func() { closeReapBound = old })
	e, id, runs := finalizeFixture(t)
	hc := &hangingClose{inner: e.herdr}
	e.deps.Herdr = hc
	f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
	e.deps.Reap = f
	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause"))
	var closeErr bool
	for _, part := range err.(interface{ Unwrap() []error }).Unwrap() {
		if strings.Contains(part.Error(), "close pane") && isOutside(part) {
			closeErr = true
		}
	}
	if !closeErr {
		t.Errorf("error = %v, want one outside close-pane warning", err)
	}
	if hc.got == 0 || hc.got > bound {
		t.Errorf("close bound = %v, want at most %v: the close must not run on the unbounded finalize context", hc.got, bound)
	}
	if want := []string{"plan pane-1, 0 closed", "stop, 0 closed", "left 1 targets", "plan , 0 closed"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("reaper calls = %q, want %q: the stop still runs on the planned targets", f.calls, want)
	}
	if got, want := outsideReaps(err), []string{"reap: stopped 1 process (pids 7)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("outside reap parts of %v = %q, want %q", err, got, want)
	}
}

// TestCloseReapBoundDefault: with no injection the bounds are the constants
// CloseBound and ReapBound.
func TestCloseReapBoundDefault(t *testing.T) {
	if close, reapBound := closeReapBound(); close != CloseBound || reapBound != ReapBound {
		t.Errorf("bounds = %v, %v; want %v, %v", close, reapBound, CloseBound, ReapBound)
	}
}

// TestReapMarksResolveSymlinks: each mark comes as given and, when it differs,
// with its symlinks resolved, also for a path that is gone (through its
// nearest folder that is there).
func TestReapMarksResolveSymlinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Join evaluates in order: the folder is made before the link to it.
	if err := errors.Join(os.Mkdir(filepath.Join(dir, "real"), 0o700), os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "link"))); err != nil {
		t.Fatal(err)
	}
	marks, warn := ReapMarks("/repo", "T-1", filepath.Join(dir, "link", "gone", "T-1"))
	if warn != nil {
		t.Fatalf("ReapMarks warning = %v, want nil: a link inside the worktree root", warn)
	}
	want := []string{filepath.Join(dir, "link", "gone", "T-1"), filepath.Join(dir, "real", "gone", "T-1")}
	if len(marks) < 2 || !reflect.DeepEqual(marks[len(marks)-2:], want) {
		t.Errorf("ReapMarks = %q, want it to end with %q", marks, want)
	}
}

// TestReapMarksDropsEscapingSymlink: a link that points the task's own entry
// at another folder is not a mark, so a process naming the folder it points at
// is never selected; the dropped resolution is one reap warning, and the entry
// as given stays a mark.
func TestReapMarksDropsEscapingSymlink(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt, out := filepath.Join(dir, "worktrees", "T-1"), filepath.Join(dir, "unrelated")
	if err := errors.Join(os.MkdirAll(filepath.Dir(wt), 0o700), os.MkdirAll(out, 0o700), os.Symlink(out, wt)); err != nil {
		t.Fatal(err)
	}
	marks, warn := ReapMarks("/repo", "T-1", wt)
	if warn == nil || !strings.Contains(warn.Error(), "resolves to "+out) || !strings.Contains(warn.Error(), "another folder") {
		t.Errorf("warning = %v, want the worktree resolution dropped as another folder", warn)
	}
	for _, m := range marks {
		if m == out {
			t.Errorf("marks = %q, want no mark for the unrelated folder", marks)
		}
	}
	if len(marks) == 0 || marks[len(marks)-1] != wt {
		t.Errorf("marks = %q, want the worktree as given last", marks)
	}
	// An orphan under the folder the link points at is not a target.
	all := []proc.Proc{{PID: 424242, PPID: 1, Command: "bash " + filepath.Join(out, "service.sh")}}
	if got := reap.Plan(all, nil, marks, 2); len(got) != 0 {
		t.Errorf("Plan = %+v, want no target from a mark that escapes its root", got)
	}
	// A scratch folder that links out of the scratch root is dropped the same way.
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	if err := errors.Join(os.MkdirAll(scratch.Root("/repo"), 0o700), os.Symlink(out, scratch.Dir("/repo", "T-1"))); err != nil {
		t.Fatal(err)
	}
	marks, warn = ReapMarks("/repo", "T-1", "")
	if warn == nil || !strings.Contains(warn.Error(), "resolves to "+out) {
		t.Errorf("warning = %v, want the scratch folder resolution dropped", warn)
	}
	for _, m := range marks {
		if m == out {
			t.Errorf("marks = %q, want no mark for the unrelated folder", marks)
		}
	}
}

// TestFinalizeReapMarkEscapeIsOutsideWarning: a worktree that links out of its
// folder is dropped before the plan, the drop is one outside part of
// finalize's error, and the plan never sees the unrelated folder.
func TestFinalizeReapMarkEscapeIsOutsideWarning(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt, out := filepath.Join(dir, "worktrees", "T-1"), filepath.Join(dir, "unrelated")
	if err := errors.Join(os.MkdirAll(filepath.Dir(wt), 0o700), os.MkdirAll(out, 0o700), os.Symlink(out, wt)); err != nil {
		t.Fatal(err)
	}
	f := &fakeReaper{h: e.herdr}
	e.deps.Reap = f
	err = e.deps.finalize(context.Background(), e.repo, id, runs, wt, "pane-1", "boom", "stopped", errors.New("cause"))
	var dropped []string
	for _, part := range err.(interface{ Unwrap() []error }).Unwrap() {
		if !strings.Contains(part.Error(), "resolves to "+out) {
			continue
		}
		if !isOutside(part) {
			t.Errorf("part %q must be marked outside", part)
		}
		dropped = append(dropped, part.Error())
	}
	if len(dropped) != 1 {
		t.Errorf("mark warnings = %q, want one", dropped)
	}
	for _, m := range f.marks {
		if m == out {
			t.Errorf("plan marks = %q, want no mark for the unrelated folder", f.marks)
		}
	}
}
