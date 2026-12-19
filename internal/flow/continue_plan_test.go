package flow

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// planLog builds an event log for a plan test: ids follow the append order, so
// a checkpoint can name the verdict event that follows it. Each event gets a
// whole-second time one second after the previous one, so a run's start can be
// placed before or after any event.
type planLog struct{ events []ledger.Event }

func (l *planLog) add(kind, line string) int64 {
	n := int64(len(l.events) + 1)
	l.events = append(l.events, ledger.Event{ID: n, Time: fmt.Sprintf("2026-01-01T00:00:%02dZ", n-1), Kind: kind, Line: line})
	return n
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
			name: "no checkpoint with a writer commit continues at the writer",
			build: func(t *testing.T) ContinueInput {
				in, _ := planInputBase(t, TierOneShot)
				in.Request.Seat = "code-writer"
				in.Runs = []ledger.Run{{ID: 1, Role: "code-writer", Status: "done"}}
				return in
			},
			next: NextWriter,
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
			name: "written inside the fix: the newest writer run answers a failure",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierOneShot)
				in.Request.Seat = "code-writer"
				log.add("test", "fail: go test ./...")
				log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a", FixUsed: true})
				in.Events = log.events
				in.Runs = []ledger.Run{{ID: 1, Role: "code-writer", Status: "done", StartedAt: "2026-01-01T00:00:05.000000000Z"}}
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
			name: "reviewed blocking inside the fix: a writer run answers the verdict",
			build: func(t *testing.T) ContinueInput {
				in, log := planInputBase(t, TierReviewed)
				in.Request.Seat = "code-writer"
				log.add("test", "fail: go test ./...")
				reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
				log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model", FixUsed: true})
				in.Events = log.events
				in.Runs = []ledger.Run{{ID: 1, Role: "code-writer", Status: "done", StartedAt: "2026-01-01T00:00:05.000000000Z"}}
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

// TestPlanContinueReviewerOverrideBeforeReview: a reviewed-tier task stopped
// outside after its gate, before any verdict, continues at the review.
func TestPlanContinueReviewerOverrideBeforeReview(t *testing.T) {
	in, log := planInputBase(t, TierReviewed)
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	in.Events = log.events
	in.ReviewerOverride = true

	plan := PlanContinue(in)
	if plan.Reason != "" {
		t.Fatalf("plan refused: %s", plan.Reason)
	}
	if plan.Next != NextReview {
		t.Fatalf("next = %q, want %q", plan.Next, NextReview)
	}
}

// TestPlanContinueReviewerOverrideAfterVerdictRefused: once a reviewer judged
// the work, only that reviewer may verify its fix (D-223).
func TestPlanContinueReviewerOverrideAfterVerdictRefused(t *testing.T) {
	t.Run("blocking verdict", func(t *testing.T) {
		in, log := planInputBase(t, TierReviewed)
		reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
		log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
		in.Events = log.events
		in.ReviewerOverride = true

		plan := PlanContinue(in)
		if plan.Reason != reviewerOverrideRefusal {
			t.Fatalf("reason = %q, want %q", plan.Reason, reviewerOverrideRefusal)
		}
		if plan.Next != "" {
			t.Fatalf("next = %q on a refusal", plan.Next)
		}
	})
	t.Run("fixed after a review", func(t *testing.T) {
		in, log := planInputBase(t, TierReviewed)
		reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
		log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
		log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-b", Harness: "fake", Model: "model-a", FixUsed: true})
		in.Events = log.events
		in.Tip = "sha-b"
		in.ReviewerOverride = true

		plan := PlanContinue(in)
		if plan.Reason != reviewerOverrideRefusal {
			t.Fatalf("reason = %q, want %q", plan.Reason, reviewerOverrideRefusal)
		}
	})
}

// TestPlanContinueReviewerOverrideAfterUncheckpointedVerdictRefused: a verdict
// without its checkpoint still counts, so the same reviewer verifies (D-223).
func TestPlanContinueReviewerOverrideAfterUncheckpointedVerdictRefused(t *testing.T) {
	build := func(t *testing.T, verdict string) ContinueInput {
		t.Helper()
		in, log := planInputBase(t, TierReviewed)
		log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
		log.add("verdict", verdict)
		in.Events = log.events
		in.Runs = []ledger.Run{{ID: 1, Role: "code-reviewer", Status: "done"}}
		in.ReviewerOverride = true
		return in
	}
	for _, verdict := range []string{"VERDICT: blocking: x", "verify: VERDICT: OK"} {
		t.Run(verdict, func(t *testing.T) {
			plan := PlanContinue(build(t, verdict))
			if plan.Reason != reviewerOverrideRefusal {
				t.Fatalf("reason = %q, want %q", plan.Reason, reviewerOverrideRefusal)
			}
		})
	}
	t.Run("brief verdict only", func(t *testing.T) {
		plan := PlanContinue(build(t, "brief: OK"))
		if plan.Reason != "" {
			t.Fatalf("plan refused: %s", plan.Reason)
		}
		if plan.Next != NextReview {
			t.Fatalf("next = %q, want %q", plan.Next, NextReview)
		}
	})
}

// TestPlanContinueBriefRoundStopRunsBriefAgain: a task with no checkpoint and
// no run but the brief reviewer continues with a fresh brief round.
func TestPlanContinueBriefRoundStopRunsBriefAgain(t *testing.T) {
	t.Run("one done brief run", func(t *testing.T) {
		in, _ := planInputBase(t, TierOneShot)
		in.Runs = []ledger.Run{{ID: 1, Role: briefSeat, Status: "done"}}

		plan := PlanContinue(in)
		if plan.Reason != "" {
			t.Fatalf("plan refused: %s", plan.Reason)
		}
		if plan.Next != NextBrief || plan.Stage != "" {
			t.Fatalf("plan = %+v, want the brief with no stage", plan)
		}
	})
	t.Run("zero runs", func(t *testing.T) {
		in, _ := planInputBase(t, TierOneShot)

		plan := PlanContinue(in)
		if plan.Reason != "" {
			t.Fatalf("plan refused: %s", plan.Reason)
		}
		if plan.Next != NextBrief {
			t.Fatalf("next = %q, want %q", plan.Next, NextBrief)
		}
	})
}

// TestPlanContinueWriterStopWithCommitRuns: a task with a writer run, no
// checkpoint and a commit on the branch continues at the writer with the
// earlier work kept.
func TestPlanContinueWriterStopWithCommitRuns(t *testing.T) {
	in, _ := planInputBase(t, TierOneShot)
	in.Request.Seat = "code-writer"
	in.Runs = []ledger.Run{{ID: 1, Role: "code-writer", Status: "done"}}

	plan := PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextWriter || !plan.Leftover {
		t.Fatalf("plan = %+v, want the writer with the leftover", plan)
	}
}

// TestPlanContinueDirtyAfterCheckpointStillRefused: a written checkpoint keeps
// the clean-worktree refusal, whatever the runs are.
func TestPlanContinueDirtyAfterCheckpointStillRefused(t *testing.T) {
	in, log := planInputBase(t, TierOneShot)
	log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	in.Events = log.events
	in.WorktreeClean = false

	plan := PlanContinue(in)
	if !strings.Contains(plan.Reason, "is not clean") {
		t.Fatalf("reason = %q, want the not-clean refusal", plan.Reason)
	}
}

// TestContinueAfterLaneCapSwitchNotRefused: a reviewed or verified checkpoint
// on an alternative lane the cap pick chose is no lane change, so a continue
// is not refused; any other stage still is.
func TestContinueAfterLaneCapSwitchNotRefused(t *testing.T) {
	base, _ := planInputBase(t, TierReviewed)
	r := base.Request
	r.Reviewer = glmLane
	r.ReviewerAlts = []Lane{solLane}
	for _, stage := range []string{"reviewed", "verified"} {
		cp := checkpoint{Stage: stage, SHA: "sha-a", Harness: solLane.Harness, Model: solLane.Model}
		if got := laneChanged(cp, r); got != "" {
			t.Fatalf("%s checkpoint on the picked alt: laneChanged = %q, want none", stage, got)
		}
	}
	cp := checkpoint{Stage: "tested", SHA: "sha-a", Harness: solLane.Harness, Model: solLane.Model}
	if got := laneChanged(cp, r); !strings.Contains(got, "a lane change needs a decision") {
		t.Fatalf("tested checkpoint on another lane: laneChanged = %q, want the refusal", got)
	}
	if got := laneChanged(checkpoint{Stage: "verified", Harness: "third", Model: "m3"}, r); !strings.Contains(got, "a lane change needs a decision") {
		t.Fatalf("verified checkpoint on an unknown lane: laneChanged = %q, want the refusal", got)
	}
}

// TestPlanContinueHeldDispatchGoesToLand: a held task whose landing dispatch
// is recorded resumes the landing itself, not an ordinary stage: even when the
// events would otherwise plan a writer rerun, Next is land. Without the flag
// the same input keeps its ordinary plan.
func TestPlanContinueHeldDispatchGoesToLand(t *testing.T) {
	in, _ := planInputBase(t, TierOneShot)
	in.Request.Hold = true
	in.Request.Seat = "code-writer"
	in.Runs = []ledger.Run{{ID: 1, Role: "code-writer", Status: "done"}}

	plan := PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextWriter {
		t.Fatalf("plan without the dispatch gate = %+v, want the ordinary writer plan", plan)
	}
	in.LandingDispatch = true
	plan = PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextLand || plan.Stage != "held" {
		t.Fatalf("plan = %+v, want the land stage of the recorded dispatch", plan)
	}
	in.Task.Status = "working"
	in.ClientDead = true
	plan = PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextLand || !plan.AfterCrash {
		t.Fatalf("crash plan = %+v, want the land stage after the crash", plan)
	}
}
