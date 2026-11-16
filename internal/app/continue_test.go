package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// continueSetup leaves task T-1 stopped by an outside stop after its gate, in
// a real worktree with one commit: a one-shot continue re-runs the gate and
// lands it.
func continueSetup(t *testing.T) (repo, id, worktree string, l *ledger.Ledger, a *app.App) {
	t.Helper()
	isolateSessions(t)
	repo = initRepo(t)
	worktrees := filepath.Join(t.TempDir(), "wt")
	writeProject(t, repo, "true", worktrees)
	bootstrap := app.New(app.Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")

	worktree = filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-continue-me", worktree, "main")
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "marker.txt")
	git(t, worktree, "commit", "-m", "worker: marker")

	l = openLedger(t, repo)
	id, err := l.NewTask("Continue me", "one-shot", "t/1-continue-me")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(flow.Request{Title: "Continue me", Prompt: "add marker", Harness: "pi", Model: "test/model"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	sha := git(t, worktree, "rev-parse", "HEAD")
	checkpoint := fmt.Sprintf(`{"stage":"tested","sha":%q,"harness":"pi","model":"test/model","fix_used":false}`, sha)
	if err := l.AddEvent(id, "checkpoint", checkpoint); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	fake := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a = app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr})
	return repo, id, worktree, l, a
}

// TestContinueDryRunPrintsThePlanAndWritesNothing: a dry run prints the one
// plan line and changes no state.
func TestContinueDryRunPrintsThePlanAndWritesNothing(t *testing.T) {
	repo, id, _, l, a := continueSetup(t)
	before := countEvents(t, l, id, "dispatch")

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if want := "continue T-1: land after the tested checkpoint (1 of 3)\n"; out.String() != want {
		t.Fatalf("printed %q, want %q", out.String(), want)
	}
	if after := countEvents(t, l, id, "dispatch"); after != before {
		t.Fatalf("dispatch events = %d, want the %d before the dry run", after, before)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", task.Status)
	}
}

// TestContinueRefusalIsOneLineAndChangesNothing: a refusal prints no plan and
// returns one plain line, which the command turns into exit 1.
func TestContinueRefusalIsOneLineAndChangesNothing(t *testing.T) {
	repo, id, _, l, a := continueSetup(t)
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	before := countEvents(t, l, id, "dispatch")

	var out bytes.Buffer
	err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out)
	if err == nil {
		t.Fatal("Continue: want a refusal")
	}
	if !strings.HasPrefix(err.Error(), "continue refused: ") {
		t.Fatalf("refusal = %q", err)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Fatalf("refusal is not one line: %q", err)
	}
	if !strings.Contains(err.Error(), "not stopped") {
		t.Fatalf("refusal = %q, want the status fact", err)
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q on a refusal, want nothing", out.String())
	}
	if after := countEvents(t, l, id, "dispatch"); after != before {
		t.Fatalf("dispatch events = %d, want the %d before the refusal", after, before)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "working" {
		t.Fatalf("status = %q, want working", task.Status)
	}
}

// TestContinueLandsATestedTask: a one-shot task stopped outside after its gate
// continues at the gate, re-runs it and lands the work.
func TestContinueLandsATestedTask(t *testing.T) {
	repo, id, worktree, l, a := continueSetup(t)

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if want := "continue T-1: land after the tested checkpoint (1 of 3)\n"; out.String() != want {
		t.Fatalf("printed %q, want %q", out.String(), want)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Fatalf("status = %q, want done", task.Status)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "marker.txt")); err != nil || string(data) != "worker work\n" {
		t.Fatalf("marker.txt on main: %q, %v", data, err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Errorf("worktree still present after landing: %v", err)
	}
	if got := countEvents(t, l, id, "dispatch"); got != 1 {
		t.Fatalf("dispatch events = %d, want the one continue", got)
	}
}

// TestAppContinueReviewerOverrideNeedsDecision: a reviewer lane change needs a
// decision that names it and a model other than the writer's.
func TestAppContinueReviewerOverrideNeedsDecision(t *testing.T) {
	repo, id, _, _, _ := continueSetup(t)
	ctx := context.Background()
	lane := flow.Lane{Harness: "other", Model: "rev2"}

	err := app.New(app.Opts{}).Continue(ctx, repo, id, true, lane, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "need --decision") {
		t.Fatalf("error = %v, want the missing-decision refusal", err)
	}

	a := app.New(app.Opts{})
	if _, err := a.AddDecision(repo, "which reviewer?", "use other/rev9", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	err = app.New(app.Opts{Decision: "D-1"}).Continue(ctx, repo, id, true, lane, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "does not name --reviewer-model rev2") {
		t.Fatalf("error = %v, want the answer that does not name the model refused", err)
	}

	if _, err := a.AddDecision(repo, "same model?", "use pi test/model", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	err = app.New(app.Opts{Decision: "D-2"}).Continue(ctx, repo, id, true, flow.Lane{Harness: "pi", Model: "test/model"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "needs a reviewer on a different model than the writer") {
		t.Fatalf("error = %v, want the writer's model refused", err)
	}
}
