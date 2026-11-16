package flow

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// ContinueNext is the stage a continue starts at: the last checkpoint names
// the work that is done, this names the work that is left.
type ContinueNext string

const (
	// NextGate re-runs the tests and the scope gate, with their one fix round.
	NextGate ContinueNext = "gate"
	// NextReview runs the reviewed tier's review.
	NextReview ContinueNext = "review"
	// NextReviewFix sends the blocking findings to a new writer session, gates
	// its work and verifies it.
	NextReviewFix ContinueNext = "review fix"
	// NextVerify re-runs the tests and verifies the fix.
	NextVerify ContinueNext = "verify"
	// NextLand lands the work with the verified SHA.
	NextLand ContinueNext = "land"
	// NextHandCommit commits the hand writer's changes, or writes the writer
	// checkpoint when the flow's own hand commit is already the tip.
	NextHandCommit ContinueNext = "hand commit"
	// NextBrief runs the brief round again after a stop outside it.
	NextBrief ContinueNext = "brief"
	// NextWriter runs the writer again after a stop outside it, before its
	// first commit.
	NextWriter ContinueNext = "writer"
)

// reviewerOverrideRefusal is the refusal of a reviewer lane change after a
// verdict: the reviewer that judged the work verifies its fix.
const reviewerOverrideRefusal = "a reviewer lane change is allowed only before the first review verdict; the reviewer that judged the work verifies its fix (D-223)"

// continueLimit is how many times one task may be continued.
const continueLimit = 3

// continueRefused prefixes every refusal, so a refusal is recognisable
// wherever it is read.
const continueRefused = "continue refused: "

// ContinueInput is everything PlanContinue reads. It holds no reader and no
// writer: every fact is a field a test fills.
type ContinueInput struct {
	// Task is the task row as the ledger holds it.
	Task ledger.Task
	// Request is the stored request; HasRequest is false when none is stored.
	Request    Request
	HasRequest bool
	// Worktree is the stored worktree path.
	Worktree string
	// Events are the task's events, oldest first: the cause, the checkpoints
	// and the verdicts.
	Events []ledger.Event
	// Runs are the task's runs.
	Runs []ledger.Run
	// WorktreeExists and WorktreeClean are the state of the stored worktree.
	WorktreeExists bool
	WorktreeClean  bool
	// Tip is the branch tip in the worktree.
	Tip string
	// Continues is how many continues the task already used.
	Continues int
	// ClientDead is true when the stored client pid is positive and that
	// process is not alive: the crash path.
	ClientDead bool
	// ReviewerOverride is true when the continue carries a reviewer lane
	// change; the plan allows one only before the first review verdict.
	ReviewerOverride bool
	// TipOnBase is true when the branch holds no commit outside the base.
	TipOnBase bool
	// ForkUnknown is true when the merge base of the branch and the base
	// cannot be read; the writer branch then refuses instead of reading an
	// unknown fork as leftover commits.
	ForkUnknown bool
}

// ContinuePlan is the decision: the stage, the checkpoint it follows and the
// reviewer lane; Next is empty on a refusal, and Reason says why.
type ContinuePlan struct {
	Next ContinueNext
	// Stage is the stage of the last checkpoint, "" when there is none.
	Stage string
	// Verdict is the verdict line of a reviewed checkpoint.
	Verdict string
	// Reviewer is the lane of the reviewed checkpoint, for a verification.
	Reviewer Lane
	// FixUsed is the fix round the last checkpoint records: a spent round
	// grants no second fix.
	FixUsed bool
	// HandWriter marks a plan that follows a hand writer; the executor then
	// stops on a blocking review instead of opening a fix.
	HandWriter bool
	// AfterCrash marks a plan that takes over a task a dead client left
	// working or in review; the cause check is skipped.
	AfterCrash bool
	// Leftover is true when the earlier writer's work is still there:
	// uncommitted changes, commits outside the base, or both.
	Leftover bool
	// LeftoverBase is the fork sha the writer note names; ContinueWith sets
	// it after the plan.
	LeftoverBase string
	Reason       string
}

// PlanContinue decides, without any side effect, whether a stopped task can
// be continued and where; every rule fails closed with a reason.
func PlanContinue(in ContinueInput) ContinuePlan {
	refuse := func(format string, args ...any) ContinuePlan {
		return ContinuePlan{Reason: fmt.Sprintf(format, args...)}
	}

	crash := false
	switch in.Task.Status {
	case "stopped":
	case "working", "review":
		if !in.ClientDead {
			return refuse("task status %q is not stopped", in.Task.Status)
		}
		crash = true
	default:
		return refuse("task status %q is not stopped", in.Task.Status)
	}
	if plan, applies := planHandContinue(in, crash); applies {
		plan.AfterCrash = crash
		return withReviewerOverride(in, plan)
	}
	if !crash {
		cause, ok := lastCause(in.Events)
		if !ok {
			return refuse("the last stop recorded no cause; continue only follows an outside stop")
		}
		if cause != causeOutside {
			return refuse("the last stop was not an outside cause (cause: %s)", cause)
		}
	}
	if in.Request.tier() == TierSpec {
		return refuse("the spec tier cannot be continued; its tickets run as tasks of their own")
	}
	if !in.HasRequest {
		return refuse("task %s has no stored request; it was not started by anjir2 run", in.Task.ID)
	}
	if in.Worktree == "" {
		return refuse("task %s has no stored worktree; nothing to continue in", in.Task.ID)
	}
	if !in.WorktreeExists {
		return refuse("the worktree %s is missing", in.Worktree)
	}
	if !in.WorktreeClean && !writerLeftover(in) {
		return refuse("the worktree %s is not clean; commit or discard its changes first", in.Worktree)
	}
	for _, run := range in.Runs {
		if run.Status == "running" {
			if crash {
				return refuse("run %d (%s) is still running; a dead client with a running run is anjir2 resume's case", run.ID, run.Role)
			}
			return refuse("run %d (%s) is still running", run.ID, run.Role)
		}
	}
	if in.Continues >= continueLimit {
		return refuse("continue is limited to %d; this task already used %d", continueLimit, in.Continues)
	}

	cp, ok, reason := lastCheckpointOf(in.Events)
	if reason != "" {
		return refuse("%s", reason)
	}
	if !ok {
		if briefRoundOnly(in.Runs) {
			plan := ContinuePlan{Next: NextBrief}
			plan.AfterCrash = crash
			return withReviewerOverride(in, plan)
		}
		if writerRerunRuns(in.Runs, in.Request.Seat) {
			if in.ForkUnknown {
				return refuse("the merge base of the task branch and the base cannot be read; continue cannot tell the earlier writer's commits")
			}
			plan := ContinuePlan{Next: NextWriter, Leftover: !in.WorktreeClean || !in.TipOnBase}
			plan.AfterCrash = crash
			return withReviewerOverride(in, plan)
		}
		return refuse("stopped inside the writer stage; continue cannot pick that up yet")
	}
	plan := planFromCheckpoint(in, cp)
	plan.AfterCrash = crash
	return withReviewerOverride(in, plan)
}

// withReviewerOverride applies the reviewer lane rule to a valid plan: a lane
// change is allowed only before the first review verdict.
func withReviewerOverride(in ContinueInput, plan ContinuePlan) ContinuePlan {
	if !in.ReviewerOverride || plan.Reason != "" {
		return plan
	}
	if _, ok := reviewedCheckpoint(in.Events); ok {
		return ContinuePlan{Reason: reviewerOverrideRefusal}
	}
	if codeReviewVerdict(in.Events) {
		return ContinuePlan{Reason: reviewerOverrideRefusal}
	}
	switch plan.Next {
	case NextGate, NextReview, NextHandCommit, NextBrief, NextWriter:
		return plan
	}
	return ContinuePlan{Reason: reviewerOverrideRefusal}
}

// codeReviewVerdict reports whether a reviewer judged the work: a verdict
// event that is not a brief-round verdict.
func codeReviewVerdict(events []ledger.Event) bool {
	for _, event := range events {
		if event.Kind == "verdict" && !strings.HasPrefix(event.Line, "brief: ") {
			return true
		}
	}
	return false
}

// briefRoundOnly reports whether every run of the task is a brief review, so
// a stop outside the brief round can run the brief again.
func briefRoundOnly(runs []ledger.Run) bool {
	for _, run := range runs {
		if run.Role != briefSeat {
			return false
		}
	}
	return true
}

// writerRerunRuns reports whether the runs are brief reviews and at least one
// run of the writer seat.
func writerRerunRuns(runs []ledger.Run, seat string) bool {
	if seat == "" {
		return false
	}
	written := false
	for _, run := range runs {
		switch run.Role {
		case briefSeat:
		case seat:
			written = true
		default:
			return false
		}
	}
	return written
}

// writerLeftover reports whether the no-checkpoint writer case applies: only
// brief and writer runs, none running, no checkpoint and a continue still
// allowed. That case keeps the earlier writer's work.
func writerLeftover(in ContinueInput) bool {
	if in.Continues >= continueLimit {
		return false
	}
	if _, ok, reason := lastCheckpointOf(in.Events); ok || reason != "" {
		return false
	}
	if !writerRerunRuns(in.Runs, in.Request.Seat) {
		return false
	}
	for _, run := range in.Runs {
		if run.Status == "running" {
			return false
		}
	}
	return true
}

// planFromCheckpoint decides the stage a checkpoint boundary continues at.
func planFromCheckpoint(in ContinueInput, cp checkpoint) ContinuePlan {
	refuse := func(format string, args ...any) ContinuePlan {
		return ContinuePlan{Reason: fmt.Sprintf(format, args...)}
	}
	if cp.SHA != "" && in.Tip != "" && in.Tip != cp.SHA {
		return refuse("the branch tip %s differs from the last checkpoint's sha %s", in.Tip, cp.SHA)
	}
	if reason := laneChanged(cp, in.Request); reason != "" {
		return refuse("%s", reason)
	}

	switch cp.Stage {
	case "written":
		if cp.FixUsed {
			return refuse("stopped inside the fix stage; continue cannot pick that up yet")
		}
		return ContinuePlan{Next: NextGate, Stage: cp.Stage, FixUsed: cp.FixUsed}
	case "tested":
		return ContinuePlan{Next: afterTests(in.Request.tier()), Stage: cp.Stage, FixUsed: cp.FixUsed}
	case "reviewed":
		v, ok := verdictOf(in.Events, cp.ReportID)
		if !ok {
			return refuse("the verdict of the reviewed checkpoint cannot be read")
		}
		if v.ok {
			return ContinuePlan{Next: NextLand, Stage: cp.Stage, Verdict: v.line, FixUsed: cp.FixUsed}
		}
		if cp.FixUsed {
			return refuse("stopped inside the fix stage; continue cannot pick that up yet")
		}
		return ContinuePlan{Next: NextReviewFix, Stage: cp.Stage, Verdict: v.line, Reviewer: laneOf(cp), FixUsed: cp.FixUsed}
	case "fixed":
		reviewed, ok := reviewedCheckpoint(in.Events)
		if !ok {
			// A gate fix is re-gated before the review or the land: the tests
			// run again first, as after any fix.
			if in.Request.tier() == TierReviewed {
				return ContinuePlan{Next: NextReview, Stage: cp.Stage, FixUsed: cp.FixUsed}
			}
			return ContinuePlan{Next: NextGate, Stage: cp.Stage, FixUsed: cp.FixUsed}
		}
		return ContinuePlan{Next: NextVerify, Stage: cp.Stage, Reviewer: laneOf(reviewed), FixUsed: cp.FixUsed}
	case "verified":
		return ContinuePlan{Next: NextLand, Stage: cp.Stage, FixUsed: cp.FixUsed}
	}
	return refuse("the last checkpoint names the stage %q, which continue cannot pick up", cp.Stage)
}

// afterTests is the stage that follows a passing gate: the review of the
// reviewed tier, else the land.
func afterTests(tier string) ContinueNext {
	if tier == TierReviewed {
		return NextReview
	}
	return NextLand
}

// lastCause returns the newest cause event of a task, and whether it has one.
func lastCause(events []ledger.Event) (string, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "cause" {
			return events[i].Line, true
		}
	}
	return "", false
}

// lastCheckpointOf returns the newest checkpoint of a task, and an error text
// when one cannot be read.
func lastCheckpointOf(events []ledger.Event) (checkpoint, bool, string) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if err := json.Unmarshal([]byte(events[i].Line), &cp); err != nil {
			return checkpoint{}, false, fmt.Sprintf("checkpoint %d of the task cannot be read: %v", events[i].ID, err)
		}
		return cp, true, ""
	}
	return checkpoint{}, false, ""
}

// reviewedCheckpoint returns the newest "reviewed" checkpoint of a task.
func reviewedCheckpoint(events []ledger.Event) (checkpoint, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if err := json.Unmarshal([]byte(events[i].Line), &cp); err != nil {
			continue
		}
		if cp.Stage == "reviewed" {
			return cp, true
		}
	}
	return checkpoint{}, false
}

// verdictOf returns the verdict event a checkpoint's ReportID names, and
// false when that event is missing or holds no valid VERDICT line.
func verdictOf(events []ledger.Event, reportID int64) (verdict, bool) {
	for _, event := range events {
		if event.ID != reportID || event.Kind != "verdict" {
			continue
		}
		return parseVerdict(event.Line)
	}
	return verdict{}, false
}

// laneOf is the lane a checkpoint records.
func laneOf(cp checkpoint) Lane {
	return Lane{Harness: cp.Harness, Model: cp.Model, Effort: cp.Effort}
}

// requestLaneOf is the lane a checkpoint's stage runs in: the reviewer's for
// a review or a verification, the writer's otherwise.
func requestLaneOf(stage string, r Request) Lane {
	switch stage {
	case "reviewed", "verified":
		return r.Reviewer
	}
	return Lane{Harness: r.Harness, Model: r.Model, Effort: r.Effort}
}

// laneChanged names the lane change that stops a continue, since a lane
// change needs a decision; a checkpoint without a lane is not compared. For a
// reviewed or verified checkpoint the lane may be any one the changed-line
// cap pick moved to, so the request's reviewer alternatives count as no change.
func laneChanged(cp checkpoint, r Request) string {
	if cp.Harness == "" {
		return ""
	}
	want := requestLaneOf(cp.Stage, r)
	if cp.Harness == want.Harness && cp.Model == want.Model {
		return ""
	}
	if cp.Stage == "reviewed" || cp.Stage == "verified" {
		for _, alt := range r.ReviewerAlts {
			if cp.Harness == alt.Harness && cp.Model == alt.Model {
				return ""
			}
		}
	}
	return fmt.Sprintf("the lane of the %s checkpoint (%s) differs from the stored request's lane (%s); a lane change needs a decision (lane changed: CONT2)",
		cp.Stage, laneName(cp.Harness, cp.Model), laneName(want.Harness, want.Model))
}
