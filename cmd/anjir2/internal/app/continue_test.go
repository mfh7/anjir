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

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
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

// TestContinueRefusesSpecTierTaskWhenKeyOff: a stored spec-tier task is
// refused while spec_tier is off, in a real continue and a dry run alike, with
// the same refusal and nothing changed.
func TestContinueRefusesSpecTierTaskWhenKeyOff(t *testing.T) {
	repo, id := quotaSeed(t, flow.TierSpec)
	want := "continue refused: task T-1 is on the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier"
	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("dry-run %v", dryRun), func(t *testing.T) {
			l := openLedger(t, repo)
			before := countEvents(t, l, id, "dispatch")
			f := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
			a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: io.Discard})
			var out bytes.Buffer
			err := a.Continue(context.Background(), repo, id, dryRun, flow.Lane{}, &out)
			if err == nil || err.Error() != want {
				t.Fatalf("Continue(dryRun=%v) error = %v, want %q", dryRun, err, want)
			}
			if out.Len() != 0 {
				t.Errorf("Continue(dryRun=%v) printed %q on a refusal, want nothing", dryRun, out.String())
			}
			if after := countEvents(t, l, id, "dispatch"); after != before {
				t.Errorf("dispatch events = %d, want the %d before the refusal", after, before)
			}
			task, err := l.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			if task.Status != "stopped" {
				t.Errorf("status = %q, want stopped", task.Status)
			}
			if calls := f.launched(); len(calls) != 0 {
				t.Errorf("refusal launched work: %v", calls)
			}
		})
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
// decision that names it and a model other than the writer's; on this one-shot
// task the flags name the brief lane, refused with the brief reviewer's text.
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
	if want := "the brief reviewer must run a different model than the writer (pi/test/model)"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// TestContinueReviewerOverrideRebuildsAlts: an override on a reviewed-tier
// continue rebuilds the stored ReviewerAlts for the new primary (roster
// without the writer's model), and the continue's review pick reads them: over
// the new primary's cap it runs the first fitting alternative.
func TestContinueReviewerOverrideRebuildsAlts(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	worktrees := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`test_cmd = "true"
worktrees_dir = %q

[[roster]]
harness = "codex"
model = "cap-model"

[[roster]]
harness = "omp"
model = "alt-model"

[models."cap-model"]
max_changed_lines = 10
`, worktrees)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	bootstrap := app.New(app.Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")

	worktree := filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-cap-alt", worktree, "main")
	body := make([]byte, 0, 600*len("worker line\n"))
	for i := 0; i < 600; i++ {
		body = append(body, "worker line\n"...)
	}
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "marker.txt")
	git(t, worktree, "commit", "-m", "worker: marker")

	l := openLedger(t, repo)
	id, err := l.NewTask("Cap alt", "reviewed", "t/1-cap-alt")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	stored := flow.Request{
		Title: "Cap alt", Prompt: "add marker", Harness: "pi", Model: "test/model",
		Tier: flow.TierReviewed, ReviewerSeat: "code-reviewer",
		Reviewer: flow.Lane{Harness: "pi", Model: "old-rev"},
	}
	encoded, err := json.Marshal(stored)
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
	l.Close()

	if _, err := app.New(app.Opts{}).AddDecision(repo, "which reviewer?", "review on codex/cap-model; it is over cap for this one", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	fake := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a := app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr, Decision: "D-1"})
	fake.onRun = func(cwd, cmd string) {
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks good\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	var out bytes.Buffer
	override := flow.Lane{Harness: "codex", Model: "cap-model"}
	if err := a.Continue(context.Background(), repo, id, false, override, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}

	l = openLedger(t, repo)
	defer l.Close()
	storedEncoded, _, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v", err)
	}
	var req flow.Request
	if err := json.Unmarshal([]byte(storedEncoded), &req); err != nil {
		t.Fatal(err)
	}
	if req.Reviewer != override || req.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("stored reviewer = %+v, brief = %+v; want %+v and the stored brief lane (none), never the reviewer's", req.Reviewer, req.BriefReviewer, override)
	}
	wantAlts := []flow.Lane{{Harness: "omp", Model: "alt-model"}}
	if len(req.ReviewerAlts) != 1 || req.ReviewerAlts[0] != wantAlts[0] {
		t.Fatalf("stored ReviewerAlts = %+v, want %+v (no writer or primary model)", req.ReviewerAlts, wantAlts)
	}
	lanes, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	switched := false
	for _, ev := range lanes {
		if ev.Kind == "lane" && strings.Contains(ev.Line, "lane review codex/cap-model -> omp/alt-model") && strings.Contains(ev.Line, "over cap 10") {
			switched = true
		}
	}
	if !switched {
		t.Fatalf("events = %+v, want the lane switch line", lanes)
	}
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var reviewer *ledger.Run
	for i := range runs {
		if runs[i].Role == "code-reviewer" {
			reviewer = &runs[i]
		}
	}
	if reviewer == nil || reviewer.Harness != "omp" || reviewer.Model != "alt-model" {
		t.Fatalf("runs = %+v, want the review on omp/alt-model", runs)
	}
	task, err := l.Task(id)
	if err != nil || task.Status != "done" {
		t.Fatalf("task status = %v, %v; want done", task.Status, err)
	}
}

func TestContinueOverrideModelOff(t *testing.T) {
	repo, id, _, _, _ := continueSetup(t)
	win := allDayWindow(t)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(f, "\n[models.\"m1\"]\nnot_during = [%q]\n", win); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Opts{})
	if _, err := a.AddDecision(repo, "which reviewer?", "use claude/m1", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	err = app.New(app.Opts{Decision: "D-1"}).Continue(context.Background(), repo, id, true, flow.Lane{Harness: "claude", Model: "m1"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "model m1 is not used during "+win) {
		t.Fatalf("Continue error = %v, want the not_during refusal", err)
	}
}
