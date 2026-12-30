package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// doneGoalTask creates a done task on the ledger.
func doneGoalTask(t *testing.T, l *ledger.Ledger, title string) string {
	t.Helper()
	id, err := l.NewTask(title, "one-shot", "t/"+title)
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// setTestGoal stores an active goal with the given evidence command.
func setTestGoal(t *testing.T, a *App, repo, evidence string) {
	t.Helper()
	decision := goalUserDecision(t, repo, "yes")
	accept := "< 3600 s"
	if evidence == "" {
		accept = ""
	}
	if _, err := a.GoalSet(repo, "ship v2", goalDecisionArg(decision), evidence, accept); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
}

// TestStartGoalCheckSpec: a done task with an active goal that has evidence
// starts one check with the whole spec; a task that is not done, a ledger with
// no goal and a goal without evidence start nothing and print nothing; a
// starter error is one warning on stderr and nothing else.
func TestStartGoalCheckSpec(t *testing.T) {
	testenv.Home(t, t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("done task with an active goal that has evidence", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		id := doneGoalTask(t, l, "landed")
		l.Close()
		stderr := &bytes.Buffer{}
		fake := &fakeGateStarter{}
		a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
		setTestGoal(t, a, f.repo, "echo 12")
		l, err = ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		a.startGoalCheck(l, f.repo, id)
		if len(fake.specs) != 1 {
			t.Fatalf("starts = %d, want 1", len(fake.specs))
		}
		spec := fake.specs[0]
		wantArgv := []string{exe, "goal", "check", "--after", id}
		if strings.Join(spec.Argv, " ") != strings.Join(wantArgv, " ") {
			t.Errorf("Argv = %v, want %v", spec.Argv, wantArgv)
		}
		if spec.Dir != f.repo {
			t.Errorf("Dir = %q, want %q", spec.Dir, f.repo)
		}
		logDir, err := repoLogPath(f.repo, "goals")
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(logDir, "check.log"); spec.Log != want {
			t.Errorf("Log = %q, want %q", spec.Log, want)
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want empty", stderr.String())
		}
	})

	t.Run("task not done", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		id, err := l.NewTask("not done", "one-shot", "t/not-done")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		if err := l.SetStatus(id, "stopped"); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
		stderr := &bytes.Buffer{}
		fake := &fakeGateStarter{}
		a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
		setTestGoal(t, a, f.repo, "echo 12")
		a.startGoalCheck(l, f.repo, id)
		if len(fake.specs) != 0 {
			t.Errorf("starts = %d, want 0", len(fake.specs))
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want empty", stderr.String())
		}
	})

	t.Run("ledger without a goal", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		id := doneGoalTask(t, l, "landed")
		stderr := &bytes.Buffer{}
		fake := &fakeGateStarter{}
		a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
		a.startGoalCheck(l, f.repo, id)
		if len(fake.specs) != 0 {
			t.Errorf("starts = %d, want 0", len(fake.specs))
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want empty", stderr.String())
		}
		logDir, err := repoLogPath(f.repo, "goals")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(logDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("goals log directory exists with no goal: %v", err)
		}
	})

	t.Run("goal without evidence", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		id := doneGoalTask(t, l, "landed")
		l.Close()
		stderr := &bytes.Buffer{}
		fake := &fakeGateStarter{}
		a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
		setTestGoal(t, a, f.repo, "")
		l, err = ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		a.startGoalCheck(l, f.repo, id)
		if len(fake.specs) != 0 {
			t.Errorf("starts = %d, want 0", len(fake.specs))
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want empty", stderr.String())
		}
	})

	t.Run("starter fails", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		id := doneGoalTask(t, l, "landed")
		l.Close()
		startErr := errors.New("start refused")
		stderr := &bytes.Buffer{}
		fake := &fakeGateStarter{err: startErr}
		a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
		setTestGoal(t, a, f.repo, "echo 12")
		l, err = ledgerFor(f.repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		a.startGoalCheck(l, f.repo, id)
		if len(fake.specs) != 1 {
			t.Errorf("starts = %d, want 1", len(fake.specs))
		}
		want := fmt.Sprintf("anjir2: goal check after %s did not start: %v\n", id, startErr)
		if stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})
}

// TestLandingStartsGoalCheck: CloseLanded of a ready task with an active goal
// starts one check naming the landed task; a second landing with a failing
// starter still returns the full sha, marks the task done and prints the one
// warning once.
func TestLandingStartsGoalCheck(t *testing.T) {
	testenv.Home(t, t.TempDir())
	f := newGateFixture(t, "")
	fake := &fakeGateStarter{}
	stderr := &bytes.Buffer{}
	a := New(Opts{Herdr: failRunner{t}, GateStarter: fake, Stderr: stderr})
	setTestGoal(t, a, f.repo, "echo 12")

	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	first, err := l.NewTask("first landing", "one-shot", "t/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(first, "ready"); err != nil {
		t.Fatal(err)
	}
	sha, err := a.CloseLanded(f.repo, first, f.head, "landed by hand")
	if err != nil {
		t.Fatalf("CloseLanded: %v", err)
	}
	if sha != f.head {
		t.Errorf("sha = %q, want %q", sha, f.head)
	}
	if task, err := l.Task(first); err != nil || task.Status != "done" {
		t.Fatalf("%s status = %q, %v; want done", first, task.Status, err)
	}
	if len(fake.specs) != 1 {
		t.Fatalf("starts = %d, want 1", len(fake.specs))
	}
	argv := fake.specs[0].Argv
	if len(argv) != 5 || argv[3] != "--after" || argv[4] != first {
		t.Errorf("Argv = %v, want --after %s", argv, first)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	if _, err := a.CloseLanded(f.repo, first, f.head, "again"); err == nil {
		t.Fatal("CloseLanded of a done task: want a refusal")
	}
	if len(fake.specs) != 1 {
		t.Errorf("starts after the refusal = %d, want 1", len(fake.specs))
	}

	second, err := l.NewTask("second landing", "one-shot", "t/second")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(second, "ready"); err != nil {
		t.Fatal(err)
	}
	startErr := errors.New("start refused")
	failFake := &fakeGateStarter{err: startErr}
	failStderr := &bytes.Buffer{}
	failApp := New(Opts{Herdr: failRunner{t}, GateStarter: failFake, Stderr: failStderr})
	sha, err = failApp.CloseLanded(f.repo, second, f.head, "landed by hand")
	if err != nil {
		t.Fatalf("CloseLanded with a failing starter: %v", err)
	}
	if sha != f.head {
		t.Errorf("sha = %q, want %q", sha, f.head)
	}
	if task, err := l.Task(second); err != nil || task.Status != "done" {
		t.Fatalf("%s status = %q, %v; want done", second, task.Status, err)
	}
	want := fmt.Sprintf("anjir2: goal check after %s did not start: %v\n", second, startErr)
	if failStderr.String() != want {
		t.Errorf("stderr = %q, want %q", failStderr.String(), want)
	}
}

// TestGoalCheckAfterTellsManager: the first check sends the manager one line
// with the goal prefix; a new value with the same result sends nothing; a
// changed result sends the previous result after "; before:"; and a failed
// send still leaves the row stored and returns the error.
func TestGoalCheckAfterTellsManager(t *testing.T) {
	f := newGateFixture(t, "")
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	setManagerPane(t, f.repo)
	answer := filepath.Join(t.TempDir(), "answer")
	if err := os.WriteFile(answer, []byte("12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New(Opts{})
	setTestGoal(t, a, f.repo, "cat '"+answer+"'")
	ctx := context.Background()
	short := f.head[:7]

	line, err := a.GoalCheckAfter(ctx, f.repo, "T-1")
	if err != nil {
		t.Fatalf("GoalCheckAfter first: %v", err)
	}
	wantLine := fmt.Sprintf("goal G-1 check after T-1: met: 12 (accept: < 3600 s) at %s", short)
	if line != wantLine {
		t.Errorf("line = %q, want %q", line, wantLine)
	}
	path := onePointer(t, fake, "mgr-pane", "anjir2: message from goal, read ")
	text := readFile(t, path)
	if !strings.HasPrefix(text, "goal: goal G-1 check after T-1: ") {
		t.Errorf("message = %q, want the goal check line", text)
	}
	if strings.Contains(text, "; before:") {
		t.Errorf("message = %q, want no before tail on the first check", text)
	}

	if err := os.WriteFile(answer, []byte("11\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.notified = nil
	line, err = a.GoalCheckAfter(ctx, f.repo, "T-1")
	if err != nil {
		t.Fatalf("GoalCheckAfter with the same result: %v", err)
	}
	wantLine = fmt.Sprintf("goal G-1 check after T-1: met: 11 (accept: < 3600 s) at %s", short)
	if line != wantLine {
		t.Errorf("line = %q, want %q", line, wantLine)
	}
	if len(fake.notified) != 0 {
		t.Errorf("notified = %+v, want no message for the same result", fake.notified)
	}

	if err := os.Remove(answer); err != nil {
		t.Fatal(err)
	}
	fake.notified = nil
	line, err = a.GoalCheckAfter(ctx, f.repo, "T-1")
	if err != nil {
		t.Fatalf("GoalCheckAfter with the changed result: %v", err)
	}
	if !strings.HasPrefix(line, "goal G-1 check after T-1: error: ") {
		t.Errorf("line = %q, want an error check", line)
	}
	if strings.Contains(line, "; before:") {
		t.Errorf("returned line = %q, want no before tail", line)
	}
	path = onePointer(t, fake, "mgr-pane", "anjir2: message from goal, read ")
	text = readFile(t, path)
	if !strings.HasSuffix(text, "; before: met\n") {
		t.Errorf("message = %q, want it to end with the previous result", text)
	}

	if err := os.WriteFile(answer, []byte("12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sendErr := errors.New("send refused")
	fake.sendErr = sendErr
	if _, err := a.GoalCheckAfter(ctx, f.repo, "T-1"); err == nil || !errors.Is(err, sendErr) {
		t.Fatalf("GoalCheckAfter with a failed send error = %v, want %v", err, sendErr)
	}
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, ok, err := l.LatestGoalCheck(1)
	if err != nil || !ok {
		t.Fatalf("LatestGoalCheck = %+v, %v, %v; want the stored row", c, ok, err)
	}
	if c.Result != ledger.GoalMet || c.Value != "12" || c.Task != "T-1" {
		t.Errorf("stored check = %+v, want met 12 for T-1", c)
	}
}
