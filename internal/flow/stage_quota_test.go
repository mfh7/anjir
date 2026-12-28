package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/report"
)

// stageQuotaCall is one StageQuota ask: the stage judged and the lane the round
// would start.
type stageQuotaCall struct{ stage, lane string }

// recordingStageQuota allows every stage and records each call.
func recordingStageQuota(calls *[]stageQuotaCall) func(context.Context, string, string, Lane) error {
	return func(_ context.Context, _, stage string, lane Lane) error {
		*calls = append(*calls, stageQuotaCall{stage: stage, lane: laneID(lane)})
		return nil
	}
}

// stageQuotaRefusing refuses one stage and allows every other one.
func stageQuotaRefusing(stage string, err error) func(context.Context, string, string, Lane) error {
	return func(_ context.Context, _, got string, _ Lane) error {
		if got == stage {
			return err
		}
		return nil
	}
}

// stageQuotaPrefix is the pinned opening of the stop line a refused stage
// writes: the existing no-lane rule reads the continue that hits it as one
// that started no agent.
const stageQuotaPrefix = "no reviewer lane started: quota: "

// A stage quota that refuses the review stops the task before the reviewer
// pane opens: the worker's work stands, with its tested checkpoint and its
// worktree, and no reviewer run row exists.
func TestStageQuotaStopsBeforeReview(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.StageQuota = stageQuotaRefusing("review", errors.New("x"))
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want a stop when the review stage is refused")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeOutside {
		t.Fatalf("cause events = %q, want one %s", got, causeOutside)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], stageQuotaPrefix+"x") {
		t.Fatalf("escalate = %q, want the quota stop line", esc)
	}
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand calls = %d, want the worker only", e.herdr.runs)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Role != "code-writer" {
		t.Fatalf("runs = %+v, want the worker's only", runs)
	}
	cps := checkpoints(t, e.led, id)
	if got := countStage(cps, "tested"); got != 1 {
		t.Fatalf("tested checkpoints = %d, want 1", got)
	}
	if got := countStage(cps, "reviewed"); got != 0 {
		t.Fatalf("reviewed checkpoints = %d, want none", got)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
	if _, err := os.Stat(filepath.Join(e.project.WorktreesDir, id)); err != nil {
		t.Fatalf("worktree gone: %v", err)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// A stage quota that refuses the verification lets the review and its one fix
// run, then stops the task before any verification pane: the fixed checkpoint
// stands and no verification is launched.
func TestStageQuotaStopsBeforeVerification(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.deps.StageQuota = stageQuotaRefusing("verification", errors.New("x"))
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want a stop when the verification stage is refused")
	}
	wantStatus(t, e.led, id, "stopped")
	if n.review != 1 || n.verify != 0 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one review and no verification", n.review, n.verify)
	}
	if e.herdr.runs != 2 {
		t.Fatalf("RunCommand calls = %d, want the worker and the review", e.herdr.runs)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want the one fix", len(e.herdr.prompts))
	}
	cps := checkpoints(t, e.led, id)
	if got := countStage(cps, "fixed"); got != 1 {
		t.Fatalf("fixed checkpoints = %d, want 1", got)
	}
	if got := countStage(cps, "verified"); got != 0 {
		t.Fatalf("verified checkpoints = %d, want none", got)
	}
	if len(cps) == 0 || cps[len(cps)-1].Stage != "fixed" {
		t.Fatalf("last checkpoint = %+v, want the fixed one", cps)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], stageQuotaPrefix) {
		t.Fatalf("escalate = %q, want the quota stop line", esc)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// A stage quota that allows everything is asked once per reviewer round, in
// order, with the stage and the lane the round would start.
func TestStageQuotaStages(t *testing.T) {
	t.Run("brief, review and verification", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var calls []stageQuotaCall
		e.deps.StageQuota = recordingStageQuota(&calls)
		e.herdr.onRun = func(dir string, argv []string) {
			p := argv[len(argv)-1]
			if !strings.Contains(p, reviewerMarker) {
				e.workerReports("did the thing")(dir, argv)
				return
			}
			text := blockVerdict
			switch {
			case strings.Contains(p, verificationMarker):
				text = verifyOK
			case strings.Contains(p, "BRIEF of a task"):
				text = okVerdict
			}
			if m := reportID.FindStringSubmatch(p); m != nil {
				_ = report.Write(e.reportDir, m[1], "reviewer", text)
			}
		}
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		r := briefReq()
		r.Tier = TierReviewed
		r.Reviewer = Lane{Harness: "other", Model: "rev-model", Effort: "high"}

		if _, err := Run(context.Background(), e.deps, e.repo, e.project, r); err != nil {
			t.Fatalf("Run: %v", err)
		}
		want := []stageQuotaCall{
			{stage: "brief", lane: laneID(r.BriefReviewer)},
			{stage: "review", lane: laneID(r.Reviewer)},
			{stage: "verification", lane: laneID(r.Reviewer)},
		}
		if !slices.Equal(calls, want) {
			t.Fatalf("StageQuota calls = %+v, want %+v", calls, want)
		}
	})
	t.Run("split parts", func(t *testing.T) {
		e := blockEnv(t, &blockLanes{})
		var calls []stageQuotaCall
		e.deps.StageQuota = recordingStageQuota(&calls)
		s := splitStep(t, e, blockReq(), &reviewSplit{
			a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
			b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
			larger: 300,
		}, map[string]int{"m-a": 400})

		if _, err := splitRound(t, e, &s); err != nil {
			t.Fatalf("reviewLanes: %v", err)
		}
		want := []stageQuotaCall{
			{stage: "review", lane: laneID(laneA)},
			{stage: "review", lane: laneID(laneA)},
		}
		if !slices.Equal(calls, want) {
			t.Fatalf("StageQuota calls = %+v, want %+v", calls, want)
		}
	})
}

// A continue that meets the same refused verification stops again with the
// same stop line and starts nothing; a later continue that is allowed runs
// the verification on the same reviewer lane.
func TestContinueAfterStageQuotaRunsTheStage(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.deps.StageQuota = stageQuotaRefusing("verification", errors.New("x"))
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want a stop when the verification stage is refused")
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	before, launches := len(runs), e.herdr.runs

	// The first continue hits the same stop: no run starts.
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("first Continue: want the same quota stop")
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) == 0 || !strings.HasPrefix(esc[len(esc)-1], stageQuotaPrefix) {
		t.Fatalf("escalate = %q, want the quota stop line as the newest", esc)
	}
	after, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != before {
		t.Fatalf("run rows = %d after the refused continue, want the %d before", len(after), before)
	}
	if e.herdr.runs != launches {
		t.Fatalf("RunCommand calls = %d after the refused continue, want the %d before", e.herdr.runs, launches)
	}
	wantStatus(t, e.led, id, "stopped")

	// Allowed, the next continue runs the verification on the same lane.
	e.deps.StageQuota = func(context.Context, string, string, Lane) error { return nil }
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("second Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.verify != 1 {
		t.Fatalf("verifications = %d, want 1", n.verify)
	}
	runs, err = e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != "other" || last.Model != "rev-model" {
		t.Fatalf("verification run = %+v, want the same reviewer lane", last)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestStageQuotaEmptyVerificationStops: a verification moves only to a lane of
// the same model, so a lane at 0 percent stops the task at the prefixed line
// even with a free alternative of another model present: no verification pane
// opens and no lane event is written.
func TestStageQuotaEmptyVerificationStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.deps.StageQuota = stageQuotaRefusing("verification", laneUsedUp{})
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	req := reviewedReq()
	req.ReviewerAlts = []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil {
		t.Fatal("Run: want a stop when the verification lane has 0 percent left")
	}
	wantStatus(t, e.led, id, "stopped")
	if n.review != 1 || n.verify != 0 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one review and no verification", n.review, n.verify)
	}
	if e.herdr.runs != 2 {
		t.Fatalf("RunCommand calls = %d, want the worker and the review", e.herdr.runs)
	}
	cps := checkpoints(t, e.led, id)
	if got := countStage(cps, "fixed"); got != 1 {
		t.Fatalf("fixed checkpoints = %d, want 1", got)
	}
	if got := countStage(cps, "verified"); got != 0 {
		t.Fatalf("verified checkpoints = %d, want none", got)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], stageQuotaPrefix+"lane used up") {
		t.Fatalf("escalate = %q, want the quota stop line", esc)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}
