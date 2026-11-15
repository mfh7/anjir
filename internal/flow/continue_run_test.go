package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/report"
)

// seedStopped leaves a task stopped by an outside cause: the request and the
// worktree are stored, the worktree exists, and no run is open.
func seedStopped(t *testing.T, e env, r Request) (string, string) {
	t.Helper()
	id, err := e.led.NewTask(r.Title, r.tier(), "t/1-stop")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	dir := filepath.Join(e.project.WorktreesDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create worktree: %v", err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, r), dir); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if err := e.led.AddEvent(id, "cause", causeOutside); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
	if err := e.led.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id, dir
}

// addCheckpoint records cp as the task's next checkpoint.
func addCheckpoint(t *testing.T, e env, id string, cp checkpoint) {
	t.Helper()
	if err := e.deps.appendCheckpoint(id, cp); err != nil {
		t.Fatalf("appendCheckpoint: %v", err)
	}
}

// addVerdict records a verdict event and returns its id.
func addVerdict(t *testing.T, e env, id, line string) int64 {
	t.Helper()
	if err := e.led.AddEvent(id, "verdict", line); err != nil {
		t.Fatalf("AddEvent verdict: %v", err)
	}
	reportID, err := e.led.LastEventID(id)
	if err != nil {
		t.Fatalf("LastEventID: %v", err)
	}
	return reportID
}

// stopCauseUnset replaces the task's cause event with an unset one.
func stopCauseUnset(t *testing.T, e env, id string) {
	t.Helper()
	if err := e.led.AddEvent(id, "cause", causeUnset); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
}

// continueRefusal runs Continue and fails unless it refused with one plain
// line that names want.
func continueRefusal(t *testing.T, e env, id, want string) string {
	t.Helper()
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil {
		t.Fatal("Continue: want a refusal")
	}
	if !strings.HasPrefix(err.Error(), continueRefused) {
		t.Fatalf("error = %q, want the continue refusal prefix", err)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Fatalf("refusal is not one line: %q", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal = %q, want %q", err, want)
	}
	return err.Error()
}

// hasPair reports whether args holds want right after name.
func hasPair(args []string, name, want string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name && args[i+1] == want {
			return true
		}
	}
	return false
}

// TestContinueTestedReviewsAndLands: a reviewed-tier task stopped outside after
// its gate continues with the review and lands.
func TestContinueTestedReviewsAndLands(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(line, "review after the tested checkpoint (1 of 3)") {
		t.Fatalf("plan line = %q", line)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	dispatches := eventLines(t, e.led, id, "dispatch")
	if len(dispatches) != 2 || !strings.HasPrefix(dispatches[0], "continue: at review after an outside stop (1 of 3)") {
		t.Fatalf("dispatch events = %q", dispatches)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "VERDICT: OK" {
		t.Fatalf("verdict events = %q", got)
	}
	tests := eventLines(t, e.led, id, "test")
	if len(tests) != 1 || tests[0] != "pass: true" {
		t.Fatalf("test events = %q, want the gate run again", tests)
	}
}

// TestContinueGateFixOpensNewWriter: a failing gate at a continue gets its one
// fix round in a new writer session, then the gate passes and the work lands.
func TestContinueGateFixOpensNewWriter(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom", errors.New("exit 1")
		}
		return "ok", nil
	}
	e.herdr.onRun = e.workerReports("fixed it")

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 1 || len(e.herdr.prompts) != 0 {
		t.Fatalf("panes = %d, prompts = %d; want one new writer session and no prompt", e.herdr.panes, len(e.herdr.prompts))
	}
	prompt := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
	if !strings.Contains(prompt, "the project test command failed") {
		t.Fatalf("fix prompt = %q, want the failing gate", prompt)
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 1 {
		t.Fatalf("fixed checkpoints = %d, want 1", got)
	}
	if got := countStage(checkpoints(t, e.led, id), "tested"); got != 1 {
		t.Fatalf("tested checkpoints = %d, want the one after the fix", got)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueVerifiedLandsAfterIndexLock: a task stopped by an index.lock at
// the land continues from the verified checkpoint and lands, with no agent.
func TestContinueVerifiedLandsAfterIndexLock(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", Harness: "other", Model: "rev-model"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	addCheckpoint(t, e, id, checkpoint{Stage: "verified", SHA: "sha-1", Harness: "other", Model: "rev-model"})

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 0 || e.herdr.runs != 0 {
		t.Fatalf("panes = %d, runs = %d; want no agent launched", e.herdr.panes, e.herdr.runs)
	}
	if len(e.git.landed) != 1 || e.git.landed[0][2] != "Fix x (T-1)" {
		t.Fatalf("landed = %v, want one landing of the task message", e.git.landed)
	}
	merge := eventLines(t, e.led, id, "merge")
	if len(merge) != 1 || !strings.Contains(merge[0], "verified sha-1") {
		t.Fatalf("merge event = %q, want the verified sha", merge)
	}
}

// TestContinueReviewBlockingFixesAndVerifies: a blocking review stopped before
// its fix continues with a new writer session, its gate, and the verification.
func TestContinueReviewBlockingFixesAndVerifies(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 0 || n.verify != 1 {
		t.Fatalf("review launches = %+v, want only the verification", n)
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("prompts = %d, want the fix launched as a new session", len(e.herdr.prompts))
	}
	if len(e.herdr.argvs) == 0 || !strings.Contains(e.herdr.argvs[0][len(e.herdr.argvs[0])-1], continueFixNote) {
		t.Fatalf("the fix session prompt lacks the continue note")
	}
	if !strings.Contains(e.herdr.argvs[0][len(e.herdr.argvs[0])-1], "parse drops the last byte") {
		t.Fatalf("the fix session prompt lacks the findings")
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 1 {
		t.Fatalf("fixed checkpoints = %d, want 1", got)
	}
	if got := countStage(checkpoints(t, e.led, id), "verified"); got != 1 {
		t.Fatalf("verified checkpoints = %d, want 1", got)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueFixedVerifiesWithSameReviewer: a gate-fixed task continues by
// verifying with the lane of the reviewed checkpoint, not the request's.
func TestContinueFixedVerifiesWithSameReviewer(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	req := reviewedReq()
	req.Reviewer.Effort = "high"
	id, _ := seedStopped(t, e, req)
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	// The reviewed checkpoint keeps the lane the review ran in: same harness
	// and model, another effort than the stored request.
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model", Effort: "low"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	tests := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		tests++
		return "ok", nil
	}
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), okVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if tests == 0 {
		t.Fatal("the tests did not run again before the verification")
	}
	if n.verify != 1 {
		t.Fatalf("verifications = %d, want 1", n.verify)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != "other" || last.Model != "rev-model" {
		t.Fatalf("verification run = %+v, want the reviewed checkpoint's lane", last)
	}
	argv := e.herdr.argvs[len(e.herdr.argvs)-1]
	if !hasPair(argv, "--effort", "low") {
		t.Fatalf("verification argv = %q, want the reviewed checkpoint's effort", argv)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueRefusesUnsetCause: a stop the flow cannot name is refused before
// anything changes.
func TestContinueRefusesUnsetCause(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	stopCauseUnset(t, e, id)
	before := len(kinds(t, e.led, id))

	reason := continueRefusal(t, e, id, "not an outside cause (cause: unset)")
	if !strings.Contains(reason, "continue refused: ") {
		t.Fatalf("refusal = %q", reason)
	}
	if after := len(kinds(t, e.led, id)); after != before {
		t.Fatalf("events = %d, want the %d before the refusal", after, before)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || e.herdr.panes != 0 {
		t.Fatal("a refusal launched work")
	}
}

// TestContinueRefusesMovedTip: a branch tip that differs from the checkpoint's
// sha is refused and nothing is landed.
func TestContinueRefusesMovedTip(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake"})
	e.git.headFn = func(int) string { return "sha-b" }

	continueRefusal(t, e, id, "the branch tip sha-b differs from the last checkpoint's sha sha-a")
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestContinueStopsAfterThree: a fourth continue is refused and says so.
func TestContinueStopsAfterThree(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	for i := 1; i <= continueLimit; i++ {
		if err := e.led.AddEvent(id, "dispatch", "continue: at review after an outside stop (1 of 3)"); err != nil {
			t.Fatal(err)
		}
	}
	continueRefusal(t, e, id, "continue is limited to 3; this task already used 3")
	wantStatus(t, e.led, id, "stopped")
}

// TestContinueDryRunWritesNothing: the dry run returns the plan line and
// records nothing.
func TestContinueDryRunWritesNothing(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	before := len(kinds(t, e.led, id))

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
	if err != nil {
		t.Fatalf("Continue dry run: %v", err)
	}
	if line != "continue T-1: review after the tested checkpoint (1 of 3)" {
		t.Fatalf("plan line = %q", line)
	}
	if after := len(kinds(t, e.led, id)); after != before {
		t.Fatalf("events = %d, want the %d before the dry run", after, before)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || e.herdr.panes != 0 || e.herdr.runs != 0 {
		t.Fatal("a dry run launched work")
	}
}
