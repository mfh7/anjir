package app_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// cleanFake is a herdr runner for Clean tests: it records the panes closed
// and the panes whose layout was read (the rebalance target is found through
// a layout read), and answers close with a configurable error.
type cleanFake struct {
	t       *testing.T
	closes  []string
	layouts []string
	closeEr map[string]error // pane -> the error pane close returns
}

func (f *cleanFake) Run(_ context.Context, args ...string) (string, error) {
	f.t.Helper()
	if len(args) >= 3 && args[0] == "pane" && args[1] == "layout" {
		f.layouts = append(f.layouts, args[3])
		// The layout of the closed pane also shows a pane of another task in
		// the same tab, so the clean can find a rebalance anchor.
		return `{"result":{"layout":{"panes":[` +
			`{"pane_id":"` + args[3] + `","rect":{"x":0,"y":0,"width":100,"height":100}},` +
			`{"pane_id":"keep-me","rect":{"x":200,"y":0,"width":100,"height":100}}]}}}`, nil
	}
	if len(args) >= 3 && args[0] == "pane" && args[1] == "close" {
		f.closes = append(f.closes, args[2])
		if err := f.closeEr[args[2]]; err != nil {
			return "", err
		}
	}
	return "", nil
}

// cleanFixture gives a repo with a ledger holding the named statuses and
// one worker run per task, on panes pane-1, pane-2, ... in order.
func cleanFixture(t *testing.T, statuses ...string) (string, *ledger.Ledger) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", "/nonexistent-worktrees")
	l, err := ledger.Open(repo + "/.anjir2/ledger.db")
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	for i, status := range statuses {
		id, err := l.NewTask("task", "one-shot", "")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		if status != "open" {
			if err := l.SetStatus(id, status); err != nil {
				t.Fatalf("SetStatus: %v", err)
			}
		}
		if _, err := l.StartRun(id, "worker", "pi", "", "pane-"+itoa(i+1), ""); err != nil {
			t.Fatalf("StartRun: %v", err)
		}
	}
	return repo, l
}

// itoa is a tiny n-to-string for pane names in the fixture.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestCleanClosesFinishedTaskPanesOnly(t *testing.T) {
	repo, _ := cleanFixture(t, "done", "stopped", "closed", "working", "review", "open")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 3 {
		t.Errorf("closed = %d, want 3 (the done, stopped and closed tasks)", n)
	}
	if len(f.closes) != 3 || f.closes[0] != "pane-1" || f.closes[1] != "pane-2" || f.closes[2] != "pane-3" {
		t.Errorf("closes = %v, want only pane-1, pane-2 and pane-3", f.closes)
	}
	// One rebalance on a pane of the tab that is still there.
	if len(f.layouts) < 2 || f.layouts[len(f.layouts)-1] != "keep-me" {
		t.Errorf("layout reads = %v, want the last one on the remaining pane", f.layouts)
	}
}

func TestCleanIgnoresPaneNotFound(t *testing.T) {
	repo, _ := cleanFixture(t, "done")
	f := &cleanFake{t: t, closeEr: map[string]error{
		"pane-1": errors.New("herdr: pane_not_found: pane pane-1 does not exist"),
	}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 0 {
		t.Errorf("closed = %d, want 0 (the pane was already gone)", n)
	}
}

func TestCleanOneTaskOnly(t *testing.T) {
	repo, _ := cleanFixture(t, "done", "stopped")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	n, err := a.Clean(context.Background(), repo, "T-2")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 1 || len(f.closes) != 1 || f.closes[0] != "pane-2" {
		t.Errorf("closed = %d closes = %v, want only pane-2", n, f.closes)
	}
}

func TestCleanUnknownTaskIDFails(t *testing.T) {
	repo, _ := cleanFixture(t, "done")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	if _, err := a.Clean(context.Background(), repo, "T-99"); err == nil {
		t.Error("Clean with an unknown task ID succeeded; want an error")
	}
	if len(f.closes) != 0 {
		t.Errorf("closes = %v, want none", f.closes)
	}
}

func TestCleanNothingToClose(t *testing.T) {
	repo, _ := cleanFixture(t, "working")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 0 || len(f.closes) != 0 {
		t.Errorf("closed = %d closes = %v, want none", n, f.closes)
	}
}

func TestCleanFailsOnRealCloseError(t *testing.T) {
	repo, _ := cleanFixture(t, "done", "stopped")
	f := &cleanFake{t: t, closeEr: map[string]error{
		"pane-1": errors.New("herdr: pane close: workspace gone"),
	}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	if _, err := a.Clean(context.Background(), repo, ""); err == nil {
		t.Error("Clean ignored a real pane close error; want it returned")
	}
}

func TestCleanLeavesAReadyTaskAlone(t *testing.T) {
	repo, _ := cleanFixture(t, "ready", "done")
	if err := os.MkdirAll(scratch.Dir(repo, "T-1"), 0o700); err != nil {
		t.Fatalf("create the ready task's scratch dir: %v", err)
	}
	if err := os.MkdirAll(scratch.Dir(repo, "T-2"), 0o700); err != nil {
		t.Fatalf("create the done task's scratch dir: %v", err)
	}
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 1 || len(f.closes) != 1 || f.closes[0] != "pane-2" {
		t.Errorf("closed = %d closes = %v, want only the done task's pane-2", n, f.closes)
	}
	if _, err := os.Stat(scratch.Dir(repo, "T-1")); err != nil {
		t.Errorf("ready task's scratch dir is gone, want it kept: %v", err)
	}
	if _, err := os.Stat(scratch.Dir(repo, "T-2")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("done task's scratch dir = %v, want it removed", err)
	}
}
