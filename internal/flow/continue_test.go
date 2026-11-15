package flow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

// planLog builds an event log for a plan test: ids follow the append order, so
// a checkpoint can name the verdict event that follows it.
type planLog struct{ events []ledger.Event }

func (l *planLog) add(kind, line string) int64 {
	l.events = append(l.events, ledger.Event{ID: int64(len(l.events) + 1), Kind: kind, Line: line})
	return int64(len(l.events))
}

func (l *planLog) checkpoint(t *testing.T, cp checkpoint) {
	t.Helper()
	line, err := json.Marshal(cp)
	if err != nil {
		t.Fatalf("encode checkpoint: %v", err)
	}
	l.add("checkpoint", string(line))
}

// planInputBase is a task that a continue may take: stopped by an outside
// cause, with a stored reviewed-tier request, a clean worktree and the branch
// tip at the checkpoint's sha.
func planInputBase(t *testing.T, tier string) (ContinueInput, *planLog) {
	t.Helper()
	log := &planLog{}
	log.add("cause", causeOutside)
	return ContinueInput{
		Task:           ledger.Task{ID: "T-1", Status: "stopped"},
		Request:        Request{Title: "x", Prompt: "do x", Harness: "fake", Model: "model-a", Tier: tier, Reviewer: Lane{Harness: "other", Model: "rev-model", Effort: "high"}},
		HasRequest:     true,
		Worktree:       "/tmp/wt/T-1",
		WorktreeExists: true,
		WorktreeClean:  true,
		Tip:            "sha-a",
		Events:         log.events,
	}, log
}

// TestContinuePlanTable pins every row of the continue plan and every refusal,
// on inputs only.
func TestContinuePlanTable(t *testing.T) {
	type row struct {
		name     string
		build    func(t *testing.T) ContinueInput
		next     ContinueNext
		reason   string
		verdict  string
		reviewer Lane
	}
	rows := []row{
		{
			name: "status is not stopped",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Task.Status = "working"
				return in
			},
			reason: `task status "working" is not stopped`,
		},
		{
			name: "no cause event",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Events = nil
				return in
			},
			reason: "the last stop recorded no cause",
		},
		{
			name: "cause unset",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.add("cause", causeUnset)
				in.Events = log.events
				return in
			},
			reason: "not an outside cause (cause: unset)",
		},
		{
			name: "spec tier",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierSpec)
				return in
			},
			reason: "the spec tier cannot be continued",
		},
		{
			name: "no stored request",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.HasRequest = false
				return in
			},
			reason: "has no stored request",
		},
		{
			name: "no stored worktree",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Worktree = ""
				return in
			},
			reason: "has no stored worktree",
		},
		{
			name: "worktree missing",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.WorktreeExists = false
				return in
			},
			reason: "is missing",
		},
		{
			name: "worktree dirty",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.WorktreeClean = false
				return in
			},
			reason: "is not clean",
		},
		{
			name: "a run still running",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Runs = []ledger.Run{{ID: 7, Role: "code-writer", Status: "running"}}
				return in
			},
			reason: "run 7 (code-writer) is still running",
		},
		{
			name: "three continues used",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Continues = 3
				return in
			},
			reason: "continue is limited to 3",
		},
		{
			name: "no checkpoint is inside the writer",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				return in
			},
			reason: "stopped inside the writer stage",
		},
		{
			name: "written continues at the gate",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				in.Events = log.events
				return in
			},
			next: NextGate,
		},
		{
			name: "written with the fix used is inside the fix",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a", FixUsed: true})
				in.Events = log.events
				return in
			},
			reason: "stopped inside the fix stage",
		},
		{
			name: "tested on the reviewed tier reviews",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				in.Events = log.events
				return in
			},
			next: NextReview,
		},
		{
			name: "tested one-shot lands",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				in.Events = log.events
				return in
			},
			next: NextLand,
		},
		{
			name: "reviewed OK lands",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				reportID := log.add("verdict", "VERDICT: OK")
				log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
				in.Events = log.events
				return in
			},
			next:    NextLand,
			verdict: "VERDICT: OK",
		},
		{
			name: "reviewed blocking without a fix starts the fix",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
				log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
				in.Events = log.events
				return in
			},
			next:     NextReviewFix,
			verdict:  "VERDICT: blocking: parse drops the last byte",
			reviewer: Lane{Harness: "other", Model: "rev-model"},
		},
		{
			name: "reviewed blocking with the fix used is inside the fix",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
				log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model", FixUsed: true})
				in.Events = log.events
				return in
			},
			reason: "stopped inside the fix stage",
		},
		{
			name: "fixed after a review verifies",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
				log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
				log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-b", Harness: "fake", Model: "model-a", FixUsed: true})
				in.Events = log.events
				in.Tip = "sha-b"
				return in
			},
			next:     NextVerify,
			reviewer: Lane{Harness: "other", Model: "rev-model"},
		},
		{
			name: "fixed after a gate fix on the reviewed tier reviews",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-b", Harness: "fake", Model: "model-a", FixUsed: true})
				in.Events = log.events
				in.Tip = "sha-b"
				return in
			},
			next: NextReview,
		},
		{
			name: "fixed after a gate fix one-shot re-gates",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-b", Harness: "fake", Model: "model-a", FixUsed: true})
				in.Events = log.events
				in.Tip = "sha-b"
				return in
			},
			next: NextGate,
		},
		{
			name: "verified lands",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				reportID := log.add("verdict", "verify: VERDICT: OK")
				log.checkpoint(t, checkpoint{Stage: "verified", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
				in.Events = log.events
				return in
			},
			next: NextLand,
		},
		{
			name: "the tip moved",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
				in.Events = log.events
				in.Tip = "sha-b"
				return in
			},
			reason: "differs from the last checkpoint's sha",
		},
		{
			name: "the lane changed",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "another", Model: "model-a"})
				in.Events = log.events
				return in
			},
			reason: "lane changed: CONT2",
		},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			plan := PlanContinue(r.build(t))
			if r.reason != "" {
				if plan.Reason == "" || !strings.Contains(plan.Reason, r.reason) {
					t.Fatalf("reason = %q, want %q", plan.Reason, r.reason)
				}
				if plan.Next != "" {
					t.Fatalf("next = %q on a refusal", plan.Next)
				}
				return
			}
			if plan.Reason != "" {
				t.Fatalf("reason = %q, want a plan", plan.Reason)
			}
			if plan.Next != r.next {
				t.Fatalf("next = %q, want %q", plan.Next, r.next)
			}
			if r.verdict != "" && plan.Verdict != r.verdict {
				t.Fatalf("verdict = %q, want %q", plan.Verdict, r.verdict)
			}
			if r.reviewer.Harness != "" && plan.Reviewer != r.reviewer {
				t.Fatalf("reviewer = %+v, want %+v", plan.Reviewer, r.reviewer)
			}
		})
	}
}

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

// hasPair reports whether args holds want right after name.
func hasPair(args []string, name, want string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name && args[i+1] == want {
			return true
		}
	}
	return false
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
