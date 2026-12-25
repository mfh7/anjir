package app_test

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// gateRecorder records every gate start request instead of running a process.
type gateRecorder struct {
	specs []app.StartSpec
}

func (r *gateRecorder) StartGate(spec app.StartSpec) (int, error) {
	r.specs = append(r.specs, spec)
	return 4242, nil
}

// linkTask records that task replaces prev, as a run with --supersedes does.
func linkTask(t *testing.T, l *ledger.Ledger, task, prev string) {
	t.Helper()
	if err := l.AddEvent(task, "supersedes", prev); err != nil {
		t.Fatalf("AddEvent supersedes %s: %v", task, err)
	}
}

// closedAs returns the status of id, its last cause and its last close line.
func closedAs(t *testing.T, l *ledger.Ledger, id string) (status, cause, line string) {
	t.Helper()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		switch e.Kind {
		case "cause":
			cause = e.Line
		case "close":
			line = e.Line
		}
	}
	return task.Status, cause, line
}

// wantLines fails unless out is exactly the given lines, each ended by a newline.
func wantLines(t *testing.T, out string, lines ...string) {
	t.Helper()
	got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if out == "" {
		got = nil
	}
	if len(got) != len(lines) {
		t.Fatalf("stderr has %d lines, want %d:\n%s", len(got), len(lines), out)
	}
	for i := range lines {
		if got[i] != lines[i] {
			t.Errorf("stderr line %d = %q, want %q", i+1, got[i], lines[i])
		}
	}
}

// wantSuperseded fails unless id is closed with the cause superseded by
// landed.
func wantSuperseded(t *testing.T, l *ledger.Ledger, id, landed string) {
	t.Helper()
	want := "superseded: " + landed + " landed"
	status, cause, line := closedAs(t, l, id)
	if status != "closed" || cause != "superseded" || line != want {
		t.Fatalf("%s: status %q, cause %q, close %q; want closed, superseded, %q", id, status, cause, line, want)
	}
}

// TestCloseLandedClosesSupersededChain (GitHub #12): a hand landing closes
// every stopped task on its supersedes chain with the cause superseded and
// closes their ended hand panes; it stops at the first task that is not
// stopped, a link back into the chain ends it, and a refused landing closes
// nothing.
func TestCloseLandedClosesSupersededChain(t *testing.T) {
	t.Run("chain", func(t *testing.T) {
		repo, full := handLandedRepo(t)
		l := openLedger(t, repo)
		oldest := landedTask(t, l, "oldest", "stopped")
		endedHandRun(t, l, oldest, "pane-oldest", "done")
		middle := landedTask(t, l, "middle", "stopped")
		linkTask(t, l, middle, oldest)
		other := landedTask(t, l, "other", "stopped")
		id := landedTask(t, l, "landing", "stopped")
		linkTask(t, l, id, middle)
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if _, err := a.CloseLanded(repo, id, full[:12], "landed by hand"); err != nil {
			t.Fatalf("CloseLanded: %v", err)
		}
		wantSuperseded(t, l, middle, id)
		wantSuperseded(t, l, oldest, id)
		if status, _, _ := closedAs(t, l, other); status != "stopped" {
			t.Fatalf("unlinked task %s: status %q, want stopped", other, status)
		}
		if countString(f.closes, "pane-oldest") != 1 {
			t.Fatalf("closes = %v, want pane-oldest once", f.closes)
		}
		wantLines(t, stderr.String(),
			"anjir2: closed "+middle+": superseded, "+id+" landed",
			"anjir2: closed "+oldest+": superseded, "+id+" landed")
	})
	t.Run("an unknown predecessor is one warning", func(t *testing.T) {
		repo, full := handLandedRepo(t)
		l := openLedger(t, repo)
		id := landedTask(t, l, "landing", "stopped")
		linkTask(t, l, id, "T-99")
		_, readErr := l.Task("T-99")
		if readErr == nil {
			t.Fatal("T-99 exists")
		}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &stderr})
		if _, err := a.CloseLanded(repo, id, full[:12], "landed by hand"); err != nil {
			t.Fatalf("CloseLanded: %v", err)
		}
		if status, _, _ := closedAs(t, l, id); status != "done" {
			t.Fatalf("%s: status %q, want done", id, status)
		}
		wantLines(t, stderr.String(), "anjir2: warning: superseded close stopped at T-99: "+readErr.Error())
	})
	t.Run("stops at a task that is not stopped", func(t *testing.T) {
		repo, full := handLandedRepo(t)
		l := openLedger(t, repo)
		oldest := landedTask(t, l, "oldest", "stopped")
		done := landedTask(t, l, "done", "done")
		linkTask(t, l, done, oldest)
		id := landedTask(t, l, "landing", "stopped")
		linkTask(t, l, id, done)
		a := app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if _, err := a.CloseLanded(repo, id, full[:12], "landed by hand"); err != nil {
			t.Fatalf("CloseLanded: %v", err)
		}
		if status, _, _ := closedAs(t, l, done); status != "done" {
			t.Fatalf("%s: status %q, want done", done, status)
		}
		if status, _, _ := closedAs(t, l, oldest); status != "stopped" {
			t.Fatalf("%s behind a done task: status %q, want stopped", oldest, status)
		}
	})
	t.Run("a link back into the chain ends the walk", func(t *testing.T) {
		repo, full := handLandedRepo(t)
		l := openLedger(t, repo)
		first := landedTask(t, l, "first", "stopped")
		second := landedTask(t, l, "second", "stopped")
		linkTask(t, l, first, second)
		linkTask(t, l, second, first)
		id := landedTask(t, l, "landing", "stopped")
		linkTask(t, l, id, second)
		a := app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if _, err := a.CloseLanded(repo, id, full[:12], "landed by hand"); err != nil {
			t.Fatalf("CloseLanded: %v", err)
		}
		wantSuperseded(t, l, second, id)
		wantSuperseded(t, l, first, id)
	})
	t.Run("a refused landing closes nothing", func(t *testing.T) {
		repo, _ := handLandedRepo(t)
		l := openLedger(t, repo)
		prev := landedTask(t, l, "prev", "stopped")
		id := landedTask(t, l, "landing", "stopped")
		linkTask(t, l, id, prev)
		a := app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if _, err := a.CloseLanded(repo, id, "main", "landed by hand"); err == nil {
			t.Fatal("CloseLanded main: want a refusal")
		}
		if status, _, _ := closedAs(t, l, prev); status != "stopped" {
			t.Fatalf("%s: status %q, want stopped", prev, status)
		}
	})
}

// TestRunLandingClosesSuperseded (GitHub #12): a run with --supersedes that
// lands closes the task it replaces with the cause superseded.
func TestRunLandingClosesSuperseded(t *testing.T) {
	isolateSessions(t)
	a, f, repo := readyRepo(t)
	for key, value := range map[string]string{"worker.harness": "pi", "worker.model": "test/model", "worker.effort": "low"} {
		if err := a.Set(repo, key, value); err != nil {
			t.Fatal(err)
		}
	}
	l := openLedger(t, repo)
	prev := landedTask(t, l, "prev", "stopped")
	f.onRun = workerCommitsAndReports(t, a, repo)
	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Fake change", Prompt: "add marker", Supersedes: prev})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if status, _, _ := closedAs(t, l, id); status != "done" {
		t.Fatalf("%s: status %q, want done", id, status)
	}
	wantSuperseded(t, l, prev, id)
}

// TestContinueLandingClosesSuperseded (GitHub #12): a continue that lands the
// task closes the task it replaces; a dry run closes nothing.
func TestContinueLandingClosesSuperseded(t *testing.T) {
	repo, id, _, l, _ := continueSetup(t)
	prev := landedTask(t, l, "prev", "stopped")
	linkTask(t, l, id, prev)
	rec := &gateRecorder{}
	fake := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a := app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}, GateStarter: rec})
	decision, err := l.AddDecision("Q?", "yes", "user", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.GoalSet(repo, "ship v2", "D-"+strconv.FormatInt(decision, 10), "echo 12", "< 3600 s"); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	if err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Continue dry run: %v", err)
	}
	if len(rec.specs) != 0 {
		t.Errorf("starts after a dry run = %d, want 0", len(rec.specs))
	}
	if status, _, _ := closedAs(t, l, prev); status != "stopped" {
		t.Fatalf("after a dry run %s: status %q, want stopped", prev, status)
	}
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantSuperseded(t, l, prev, id)
	if len(rec.specs) != 1 {
		t.Fatalf("starts after the landing = %d, want 1", len(rec.specs))
	}
	argv := rec.specs[0].Argv
	if len(argv) != 5 || argv[3] != "--after" || argv[4] != id {
		t.Errorf("Argv = %v, want --after %s", argv, id)
	}
}

// TestResumeLandingClosesSuperseded (GitHub #12): a resume that lands the task
// closes the task it replaces.
func TestResumeLandingClosesSuperseded(t *testing.T) {
	repo, id, _, _, a := resumeSetup(t)
	l := openLedger(t, repo)
	prev := landedTask(t, l, "prev", "stopped")
	linkTask(t, l, id, prev)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")
	if _, err := a.Resume(context.Background(), repo, id); err != nil {
		<-reported
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	if status, _, _ := closedAs(t, l, id); status != "done" {
		t.Fatalf("%s: status %q, want done", id, status)
	}
	wantSuperseded(t, l, prev, id)
}
