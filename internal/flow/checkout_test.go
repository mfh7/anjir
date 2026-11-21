package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// dirtySeq answers DirtyFiles with the given lists, one per call; the last
// list repeats.
func dirtySeq(lists ...[]string) func(n int) []string {
	return func(n int) []string {
		if n > len(lists) {
			return lists[len(lists)-1]
		}
		return lists[n-1]
	}
}

// wantNotLanded fails when the task landed anything or lost its worktree: a
// run stopped by the checkout guard keeps the work where it is.
func wantNotLanded(t *testing.T, e env) {
	t.Helper()
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
}

// The main checkout changed after the worker reported, and stayed changed: the
// task stops through the single finalizer, names the files, lands nothing and
// keeps the worktree and its panes.
func TestCheckoutChangedAfterWorkerReportStops(t *testing.T) {
	for _, keep := range []bool{false, true} {
		name := "panes closed"
		if keep {
			name = "KeepPanes"
		}
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.deps.KeepPanes = keep
			e.herdr.onRun = e.workerReports("did the thing")
			dirty := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "f.txt"}
			e.git.dirtyFiles = dirtySeq(dirty)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
			if err == nil || !strings.Contains(err.Error(), "stopped") {
				t.Fatalf("Run error = %v, want the task stopped", err)
			}
			wantStatus(t, e.led, id, "stopped")
			wantEvents(t, e.led, id, "tier", "dispatch", "report", "escalate")
			esc := eventLines(t, e.led, id, "escalate")
			if len(esc) != 1 {
				t.Fatalf("escalate events = %v, want one", esc)
			}
			// The first five files are named, no more.
			want := "the main checkout changed during the run: " + strings.Join(dirty[:checkoutNamedFiles], ", ")
			if !strings.HasPrefix(esc[0], want) {
				t.Fatalf("escalate event = %q, want it to start with %q", esc[0], want)
			}
			if strings.Contains(esc[0], dirty[checkoutNamedFiles]) {
				t.Fatalf("escalate event names more than %d files: %q", checkoutNamedFiles, esc[0])
			}
			// The returned message names the worktree and tells the user the
			// work is safe there.
			wtDir := filepath.Join(e.project.WorktreesDir, id)
			if !strings.Contains(err.Error(), wtDir) || !strings.Contains(err.Error(), "the work is safe in the worktree") {
				t.Fatalf("the stop message does not say where the work is safe: %v", err)
			}
			if !strings.Contains(esc[0], "worktree kept at") {
				t.Fatalf("escalate event does not keep the worktree: %q", esc[0])
			}
			// A dirty answer is asked about again before it counts.
			if e.git.dirtyCalls != checkoutRetries {
				t.Fatalf("DirtyFiles calls = %d, want %d (the retry)", e.git.dirtyCalls, checkoutRetries)
			}
			wantNotLanded(t, e)
			// The writer's run ended when its report was consumed; the stop
			// that follows is the flow's, so the run stays done and no run is
			// left running.
			if runs, err := e.led.Runs(id); err != nil || len(runs) != 1 || runs[0].Status != "done" || !runs[0].EndedAt.Valid {
				t.Fatalf("runs = %+v, %v; want the writer run done and ended", runs, err)
			}
			if keep {
				noCloses(t, e)
			} else {
				closedPane(t, e.herdr, "pane-1")
			}
		})
	}
}

// A checkout that is dirty once and clean again is another run landing right
// now (a staged squash merge): the task goes on and lands.
func TestCheckoutDirtyOnceThenCleanLands(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	e.git.dirtyFiles = dirtySeq([]string{"file.txt"}, nil)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	if e.git.dirtyCalls < 2 {
		t.Fatalf("DirtyFiles calls = %d, want the dirty answer retried", e.git.dirtyCalls)
	}
}

// A base branch that another task landed on is not an error: the checkout
// stays clean when only the HEAD of the base moves, so the task lands.
func TestMovedBaseHeadLands(t *testing.T) {
	e := newEnv(t)
	e.repo = initRepo(t)
	e.deps.Git = Gitx{}
	e.herdr.onRun = func(dir string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		if err := os.WriteFile(filepath.Join(dir, "worker.txt"), []byte("work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", "worker.txt")
		git(t, dir, "commit", "-m", "worker: worker.txt")
		if err := report.Write(e.reportDir, m[1], "", "did it"); err != nil {
			t.Fatal(err)
		}
	}
	// Another task lands on the base while this one is being tested: the tip of
	// the base moves, and the checkout stays clean. The land happens once, on
	// the gate's run; the merge test's second run must not land again.
	landed := false
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		if landed {
			return "ok", nil
		}
		landed = true
		if err := os.WriteFile(filepath.Join(e.repo, "parallel.txt"), []byte("other\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, e.repo, "add", "parallel.txt")
		git(t, e.repo, "commit", "-m", "parallel: land")
		return "ok", nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if got := git(t, e.repo, "log", "-1", "--pretty=%s"); got != "Fix x (T-1)" {
		t.Fatalf("land commit subject = %q", got)
	}
	if !strings.Contains(git(t, e.repo, "log", "--pretty=%s"), "parallel: land") {
		t.Fatal("the landing of the other task is gone")
	}
}

// The guard runs again right before the land: a checkout that goes dirty
// during the test run and stays dirty stops the task before anything lands.
func TestCheckoutChangedBeforeLandStops(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	// Clean at the report, dirty from the moment the tests pass.
	tested := false
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		tested = true
		return "ok", nil
	}
	e.git.dirtyFiles = func(int) []string {
		if !tested {
			return nil
		}
		return []string{"someone-elses.txt"}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want the task stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "the main checkout changed during the run: someone-elses.txt") {
		t.Fatalf("escalate event = %v", esc)
	}
	wantNotLanded(t, e)
}

// The guard also runs after the review fix's report, so a checkout changed
// during a reviewed task stops it before the verification.
func TestCheckoutChangedAfterReviewFixStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	// The checkout is clean until the review fix's report; a stray write
	// appears with that fix.
	fixed := false
	e.herdr.onPrompt = func(text string) {
		e.workerReportsAgain("fixed it")(text)
		if strings.Contains(text, "an independent review of your work") {
			fixed = true
		}
	}
	e.git.dirtyFiles = func(int) []string {
		if fixed {
			return []string{"stray.txt"}
		}
		return nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want the task stopped after the review fix", err)
	}
	if n.verify != 0 {
		t.Fatalf("verification launches = %d, want none", n.verify)
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "the main checkout changed during the run: stray.txt") {
		t.Fatalf("escalate event = %v", esc)
	}
	wantNotLanded(t, e)
}

// The guard also runs after the gate fix's report, before the fixed work is
// tested again: a checkout that changes with that fix stops the task there,
// without a second test run and without landing.
func TestCheckoutChangedAfterGateFixStops(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom", errors.New("exit status 1")
		}
		return "ok", nil
	}
	fixed := false
	e.herdr.onPrompt = func(text string) {
		e.workerReportsAgain("fixed")(text)
		fixed = true
	}
	e.git.dirtyFiles = func(int) []string {
		if fixed {
			return []string{"stray.txt"}
		}
		return nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want the task stopped after the fix", err)
	}
	// The fixed work is never tested again: the guard stops the run first.
	if calls != 1 {
		t.Fatalf("test ran %d times, want 1 (no test after the fix)", calls)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "the main checkout changed during the run: stray.txt") {
		t.Fatalf("escalate event = %v", esc)
	}
	wantNotLanded(t, e)
}

// The guard's retry is the one the ticket names: a dirty answer is asked again
// up to 5 times, 400 ms apart, and at most 5 files are named.
func TestCheckoutGuardRetryConstants(t *testing.T) {
	if checkoutRetries != 5 {
		t.Errorf("checkoutRetries = %d, want 5", checkoutRetries)
	}
	if checkoutBackoff != 400*time.Millisecond {
		t.Errorf("checkoutBackoff = %s, want 400ms", checkoutBackoff)
	}
	if checkoutNamedFiles != 5 {
		t.Errorf("checkoutNamedFiles = %d, want 5", checkoutNamedFiles)
	}
}

// A failing dirty check on git's part stops the task with the git error, not
// as a changed checkout.
func TestCheckoutDirtyCheckFailureStops(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	e.git.dirtyErr = errors.New("git status failed")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "check the main checkout") {
		t.Fatalf("Run error = %v, want the checkout check failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantNotLanded(t, e)
}

// The escalate line of a checkout error comes from stopReason; any other error
// keeps its own text.
func TestStopReasonNamesTheChangedCheckout(t *testing.T) {
	moved := checkoutMoved{files: []string{"a.txt", "b.txt"}, dir: "/wt/T-1"}
	if got, want := stopReason(moved), "the main checkout changed during the run: a.txt, b.txt"; got != want {
		t.Fatalf("stopReason = %q, want %q", got, want)
	}
	if !strings.Contains(moved.Error(), "the work is safe in the worktree /wt/T-1") {
		t.Fatalf("the error does not name the worktree: %v", moved)
	}
	wrapped := errors.Join(errors.New("other"), moved)
	if got := stopReason(wrapped); !strings.Contains(got, "the main checkout changed") {
		t.Fatalf("stopReason of a wrapped guard error = %q", got)
	}
	plain := errors.New("test failed twice: true")
	if got := stopReason(plain); got != plain.Error() {
		t.Fatalf("stopReason = %q, want the error's own text", got)
	}
}

// guardCheckout itself: the retry count, the named files and the clean answer.
func TestGuardCheckoutRetriesThenStops(t *testing.T) {
	d := Deps{Git: &fakeGit{dirtyFiles: dirtySeq([]string{"a.txt"})}}
	err := d.guardCheckout(context.Background(), "T-1", "/repo", "/wt/T-1")
	var moved checkoutMoved
	if !errors.As(err, &moved) {
		t.Fatalf("guardCheckout error = %v, want a checkoutMoved", err)
	}
	if moved.dir != "/wt/T-1" || strings.Join(moved.files, ",") != "a.txt" {
		t.Fatalf("moved = %+v", moved)
	}
	if !strings.Contains(err.Error(), "the work is safe in the worktree /wt/T-1") {
		t.Fatalf("guardCheckout error does not tell the user where the work is: %v", err)
	}

	g := &fakeGit{dirtyFiles: dirtySeq([]string{"a.txt"}, nil)}
	if err := (Deps{Git: g}).guardCheckout(context.Background(), "T-1", "/repo", "/wt/T-1"); err != nil {
		t.Fatalf("guardCheckout after one dirty answer = %v, want nil", err)
	}
	if g.dirtyCalls != 2 {
		t.Fatalf("DirtyFiles calls = %d, want 2", g.dirtyCalls)
	}
}

// A cancelled parent stops the retry instead of waiting it out.
func TestGuardCheckoutCancelStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := (Deps{Git: &fakeGit{dirtyFiles: dirtySeq([]string{"a.txt"})}}).guardCheckout(ctx, "T-1", "/repo", "/wt/T-1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("guardCheckout error = %v, want context.Canceled", err)
	}
}
