package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const writerNoPickup = "stopped inside the writer stage; continue cannot pick that up yet"

// writerStopInput is a stopped task whose brief passed and whose writer run
// ended with no checkpoint.
func writerStopInput(t *testing.T) ContinueInput {
	t.Helper()
	in, _ := planInputBase(t, TierOneShot)
	in.Request.Seat = "code-writer"
	in.TipOnBase = true
	in.Runs = []ledger.Run{
		{ID: 1, Role: briefSeat, Status: "done"},
		{ID: 2, Role: "code-writer", Status: "done"},
	}
	return in
}

func TestPlanContinueWriterNoCommitRunsWriter(t *testing.T) {
	plan := PlanContinue(writerStopInput(t))
	if plan.Reason != "" || plan.Next != NextWriter || plan.Stage != "" {
		t.Fatalf("plan = %+v, want the writer with no stage", plan)
	}
}

func TestPlanContinueWriterLeftCommitRuns(t *testing.T) {
	in := writerStopInput(t)
	in.TipOnBase = false
	plan := PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextWriter || !plan.Leftover {
		t.Fatalf("plan = %+v, want the writer with the leftover", plan)
	}
}

func TestPlanContinueWriterDirtyRuns(t *testing.T) {
	in := writerStopInput(t)
	in.WorktreeClean = false
	plan := PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextWriter || !plan.Leftover {
		t.Fatalf("plan = %+v, want the writer with the leftover", plan)
	}
}

func TestPlanContinueOtherSeatRunRefused(t *testing.T) {
	in := writerStopInput(t)
	in.Runs = append(in.Runs, ledger.Run{ID: 3, Role: "code-reviewer", Status: "done"})
	if plan := PlanContinue(in); plan.Reason != writerNoPickup {
		t.Fatalf("reason = %q, want %q", plan.Reason, writerNoPickup)
	}
}

// seedWriterStop leaves a stopped task with a done brief round and a done
// writer run, no checkpoint.
func seedWriterStop(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, briefReq())
	addDoneBriefRun(t, e, id)
	if err := e.led.AddEvent(id, "verdict", "brief: gaps of T-1 answered"); err != nil {
		t.Fatal(err)
	}
	runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestContinueWriterRerunSkipsBrief(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[0].Role != briefSeat || runs[1].Role != "code-writer" || runs[2].Role != "code-writer" {
		t.Fatalf("runs = %+v, want the old brief and writer, then one new writer", runs)
	}
	if e.herdr.runs != 1 {
		t.Fatalf("launches = %d, want only the writer", e.herdr.runs)
	}
	want := "continue: at writer after an outside stop (1 of 3)"
	found := false
	for _, line := range dispatchLines(t, e.led, id) {
		found = found || line == want
	}
	if !found {
		t.Fatalf("dispatch lines = %q, want %q", dispatchLines(t, e.led, id), want)
	}
}

func TestContinueWriterRerunReviewerOverride(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-1"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	want := "lane: reviewer"
	found := false
	for _, line := range dispatchLines(t, e.led, id) {
		found = found || (strings.HasPrefix(line, want) && strings.HasSuffix(line, "by D-1"))
	}
	if !found {
		t.Fatalf("dispatch lines = %q, want a lane line", dispatchLines(t, e.led, id))
	}
}

func TestContinueTipOnBaseMergeBaseError(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.git.mergeBaseFn = func(string, string) (string, error) { return "", errors.New("no merge base") }

	continueRefusal(t, e, id, "the merge base of the task branch and the base cannot be read; continue cannot tell the earlier writer's commits")
	if got := dispatchLines(t, e.led, id); len(got) != 0 {
		t.Fatalf("dispatch lines = %q, want none: no claim taken", got)
	}
	wantStatus(t, e.led, id, "stopped")
}

// TestContinueWriterPromptNamesLeftover: a dirty worktree puts the continue
// note and the fork sha in the new writer's prompt; a clean worktree on the
// base keeps today's prompt.
func TestContinueWriterPromptNamesLeftover(t *testing.T) {
	t.Run("dirty worktree", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		id := seedWriterStop(t, e)
		e.git.clean = false
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		prompt := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
		if !strings.Contains(prompt, "stopped outside (for example a provider quota)") {
			t.Fatalf("writer prompt = %q, want the continue note", prompt)
		}
		if !strings.Contains(prompt, "sha-1..HEAD") {
			t.Fatalf("writer prompt = %q, want the fork sha in the note", prompt)
		}
	})
	t.Run("clean on base", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		id := seedWriterStop(t, e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		prompt := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
		if strings.Contains(prompt, "stopped outside (for example a provider quota)") {
			t.Fatalf("writer prompt = %q, want no continue note", prompt)
		}
	})
}

// TestContinueWriterCommitsLeftoverAtReport: the report's one commit holds the
// earlier writer's leftover change and the new change, and the written
// checkpoint follows the report.
func TestContinueWriterCommitsLeftoverAtReport(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.repo = initRepo(t)
	e.deps.Git = Gitx{}
	id := seedWriterStop(t, e)
	dir := filepath.Join(e.project.WorktreesDir, id)
	git(t, e.repo, "worktree", "add", "-b", "t/1-stop", dir, "main")
	if err := os.WriteFile(filepath.Join(dir, "leftover.txt"), []byte("leftover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var committed []string
	var branchCommits string
	e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
		committed = strings.Fields(git(t, dir, "show", "--name-only", "--pretty=format:", "HEAD"))
		branchCommits = git(t, dir, "rev-list", "--count", "main..HEAD")
		return "ok", nil
	}
	e.herdr.onRun = routeRuns(e, func(dir string, argv []string) {
		if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		e.workerReports("did the thing")(dir, argv)
	}, okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if len(committed) != 2 || !slices.Contains(committed, "leftover.txt") || !slices.Contains(committed, "new.txt") {
		t.Fatalf("commit files = %q, want the leftover and the new change in one commit", committed)
	}
	if branchCommits != "1" {
		t.Fatalf("commits on the branch = %s, want 1", branchCommits)
	}
	if got := countStage(checkpoints(t, e.led, id), "written"); got != 1 {
		t.Fatalf("written checkpoints = %d, want 1", got)
	}
	events := mustEvents(t, e, id)
	reportAt, writtenAt := -1, -1
	for i, event := range events {
		switch {
		case event.Kind == "report":
			reportAt = i
		case event.Kind == "checkpoint" && strings.Contains(event.Line, `"stage":"written"`):
			writtenAt = i
		}
	}
	if reportAt < 0 || writtenAt < 0 || writtenAt < reportAt {
		t.Fatalf("report at %d, written checkpoint at %d; want the checkpoint after the report", reportAt, writtenAt)
	}
}

// TestContinueLineNamesLeftover: the continue line names the kept work only
// when the plan has a leftover.
func TestContinueLineNamesLeftover(t *testing.T) {
	plan := ContinuePlan{Next: NextWriter, Leftover: true}
	want := "continue T-1: writer after an outside stop, keeping the earlier writer's work (1 of 3)"
	if got := continueLine("T-1", plan, 1, 0); got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
	plan.Leftover = false
	want = "continue T-1: writer after an outside stop (1 of 3)"
	if got := continueLine("T-1", plan, 1, 0); got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
}
