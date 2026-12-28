package flow

import (
	"encoding/json"
	"fmt"
	"slices"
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
	// NextApplyCleanup removes the worktree and the branch of a task whose
	// change is already in the main checkout, and ends it done.
	NextApplyCleanup ContinueNext = "apply cleanup"
	// NextHeldCleanup removes the worktree, the branch and the scratch folder
	// of a held task whose landing already happened, and ends it done.
	NextHeldCleanup ContinueNext = "held cleanup"
)

// reviewerOverrideRefusal is the refusal of a reviewer lane change after a
// verdict: the reviewer that judged the work verifies its fix.
const reviewerOverrideRefusal = "a reviewer lane change is allowed only before the first review verdict; the reviewer that judged the work verifies its fix (D-223)"

// continueLimit is how many times one task may be continued.
const continueLimit = 3

// continueRefused prefixes every refusal, so a refusal is recognisable
// wherever it is read.
const continueRefused = "continue refused: "

// sizeOKStopRefusal refuses a size answer on a continue whose last stop was
// neither a size stop nor an outside one: nothing asked that question.
const sizeOKStopRefusal = "--size-ok continues only a size stop or an outside stop; the last stop of this task was neither"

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
	// MainDirty is true when an apply's writing line is open and the main
	// checkout is not clean.
	MainDirty bool
	// ReviewerOverride is true when the continue carries a reviewer lane
	// change; the plan allows one only before the first review verdict.
	ReviewerOverride bool
	// SizeOK is true when the continue carries the decision that lets a task
	// stopped by its size go on.
	SizeOK bool
	// FixOK is true when the continue carries the decision that lets a task
	// stopped by a blocking verification take one fix round.
	FixOK bool
	// TipOnBase is true when the branch holds no commit outside the base.
	TipOnBase bool
	// ForkUnknown is true when the merge base of the branch and the base
	// cannot be read; the writer branch then refuses instead of reading an
	// unknown fork as leftover commits.
	ForkUnknown bool
	// HeldLanded is true when a held task carries an anjir2-written landed
	// event newer than its held-ready event: only the cleanup is left.
	HeldLanded bool
	// LandingDispatch is true when a held task carries a landing dispatch
	// newer than its held-ready event (onto the base or to a branch, without
	// its landed proof): the continue resumes the landing itself and no
	// ordinary stage.
	LandingDispatch bool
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
	// FixUsed is true when either fix round was used: the gate's or the
	// review's, for a caller that only needs "any round spent".
	FixUsed bool
	// GateFixUsed is true when a writer run started at or after a failing
	// test, so the gate's one fix round is spent.
	GateFixUsed bool
	// ReviewFixUsed is true when a writer run started at or after a blocking
	// verdict, so the review's one fix round is spent.
	ReviewFixUsed bool
	// VerifyFix marks the fix round after a blocking verification, which
	// --fix-ok backs.
	VerifyFix bool
	// HandWriter marks a plan that follows a hand writer: it skips the cause
	// and clean checks and names the hand writer in the continue line.
	HandWriter bool
	// AfterCrash marks a plan that takes over a task a dead client left
	// working or in review; the cause check is skipped.
	AfterCrash bool
	// ApplyCrash marks a refusal that stops the task first: its client crashed
	// during an apply, so the continue cannot tell how far that apply came.
	ApplyCrash bool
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
	// A size answer is admitted only on a size stop or an outside one.
	if in.SizeOK && !crash {
		if cause, ok := lastCause(in.Events); !ok || (cause != causeOutside && !sizeStopped(in.Events)) {
			return refuse(sizeOKStopRefusal)
		}
	}
	// A blocking verification stays the newest stop through a crash and through
	// its fix round, which writes no cause before its own stop. So a spent
	// round, and a crashed continue without a fix answer, are refused here,
	// before the apply and hand-writer plans; a fix answer needs that stop.
	stopped := VerificationStopped(in.Events)
	if VerificationFixSpent(in.Events) || (stopped && crash && !in.FixOK) {
		return refuse("the last stop was a blocking verification; %s", VerificationNext(in.Task.ID, in.Events))
	}
	if in.FixOK && !stopped {
		return refuse(fixOKStopRefusal)
	}
	if plan, applies := planApplyContinue(in, crash); applies {
		return withReviewerOverride(in, plan)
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
		if reason := stopRefusal(cause, in); reason != "" {
			return refuse("%s", reason)
		}
	}
	if in.Request.Hold && in.HeldLanded {
		if in.Continues >= continueLimit {
			return refuse("continue is limited to %d; this task already used %d", continueLimit, in.Continues)
		}
		return withReviewerOverride(in, ContinuePlan{Next: NextHeldCleanup, AfterCrash: crash})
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
	// A recorded landing dispatch resumes the landing and no ordinary stage:
	// its target checks run in heldLandStage, never around a rerun stage.
	if in.Request.Hold && in.LandingDispatch {
		plan := ContinuePlan{Next: NextLand, Stage: "held"}
		plan.AfterCrash = crash
		return withReviewerOverride(in, plan)
	}

	cp, ok, reason := lastCheckpointOf(in.Events)
	if reason != "" {
		return refuse("%s", reason)
	}
	if _, reviewed := reviewedCheckpoint(in.Events); in.FixOK && (!ok || cp.Stage != "fixed" || !reviewed) {
		return refuse("the blocking verification left no \"fixed\" checkpoint after a review; continue cannot start its fix round")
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

// stopRefusal is the refusal of a stop that does not continue, "" for one that
// does: an outside stop always passes, and a size stop passes on a recorded
// yes, the continue's own or one a crashed client already stored. A failing
// test after the review fix is refused with its close and relaunch exits.
func stopRefusal(cause string, in ContinueInput) string {
	if cause == causeOutside {
		return ""
	}
	if cause == causeUnset && sizeStopped(in.Events) {
		if in.SizeOK || in.Request.SizeOK != "" {
			return ""
		}
		return fmt.Sprintf("the last stop was a size stop; continue it only with --size-ok D-n, the user's or a delegate's yes to the question size: continue %s:", in.Task.ID)
	}
	if cause == causeUnset && VerificationStopped(in.Events) {
		if in.FixOK {
			return "" // PlanContinue refused a spent round
		}
		return "the last stop was a blocking verification; " + VerificationNext(in.Task.ID, in.Events)
	}
	if cause == causeUnset && reviewFixTestStopped(in.Events) {
		return reviewFixTestRefusal(in.Task.ID)
	}
	return fmt.Sprintf("the last stop was not an outside cause (cause: %s)", cause)
}

// sizeStopped reports whether the newest stop of a task is its size check: the
// newest cause is unset and the newest escalate line opens a size stop.
func sizeStopped(events []ledger.Event) bool {
	cause, ok := lastCause(events)
	if !ok || cause != causeUnset {
		return false
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "escalate" {
			return strings.HasPrefix(events[i].Line, sizePrefix)
		}
	}
	return false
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
		if !isBriefRunRole(run.Role) {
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
		switch {
		case isBriefRunRole(run.Role):
		case run.Role == seat:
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
// The fix rounds come from the runs and events, never from the checkpoint's
// stored FixUsed: a round counts only when a writer run started at or after
// the failure it answered.
func planFromCheckpoint(in ContinueInput, cp checkpoint) ContinuePlan {
	refuse := func(format string, args ...any) ContinuePlan {
		return ContinuePlan{Reason: fmt.Sprintf(format, args...)}
	}
	if cp.SHA != "" && in.Tip != "" && in.Tip != cp.SHA {
		return refuse("the branch tip %s differs from the last checkpoint's sha %s", in.Tip, cp.SHA)
	}
	// The writer's own move is no lane change to decide on.
	if reason := laneChanged(cp, in.Request); reason != "" && !writerMoved(in.Events, cp, in.Request) {
		return refuse("%s", reason)
	}
	with := func(plan ContinuePlan) ContinuePlan {
		return fillFixRounds(in, plan)
	}
	reviewUsed := reviewFixUsed(in.Request.Seat, in.Runs, in.Events)

	switch cp.Stage {
	case "written":
		// A written checkpoint is inside the fix stage only when the newest
		// writer run is itself that fix: it started at or after a failing
		// test or a blocking verdict, so gateFixUsed or reviewFixUsed is a
		// round this run already spent. A replacement writer (a continue
		// after an outside stop, a lane switch, a hand writer) started before
		// any failure, so this continue takes its work to the gate.
		if run, ok := newestWriterRun(in.Request.Seat, in.Runs); ok && runAnswersFailure(run, in.Events) {
			return refuse("stopped inside the fix stage; continue cannot pick that up yet")
		}
		return with(ContinuePlan{Next: NextGate, Stage: cp.Stage})
	case "tested":
		return with(ContinuePlan{Next: afterTests(in.Request.tier()), Stage: cp.Stage})
	case "reviewed":
		v, ok := verdictOf(in.Events, cp.ReportID)
		if !ok {
			return refuse("the verdict of the reviewed checkpoint cannot be read")
		}
		if v.ok {
			return with(ContinuePlan{Next: NextLand, Stage: cp.Stage, Verdict: v.line})
		}
		// A blocking review starts the review's fix round unless a writer run
		// already answered a blocking verdict.
		if reviewUsed {
			return refuse("stopped inside the fix stage; continue cannot pick that up yet")
		}
		return with(ContinuePlan{Next: NextReviewFix, Stage: cp.Stage, Verdict: v.line, Reviewer: laneOf(cp)})
	case "fixed":
		reviewed, ok := reviewedCheckpoint(in.Events)
		if !ok {
			// A gate fix is re-gated before the review or the land: the tests
			// run again first, as after any fix.
			if in.Request.tier() == TierReviewed {
				return with(ContinuePlan{Next: NextReview, Stage: cp.Stage})
			}
			return with(ContinuePlan{Next: NextGate, Stage: cp.Stage})
		}
		if in.FixOK {
			return with(ContinuePlan{Next: NextReviewFix, Stage: cp.Stage, Reviewer: laneOf(reviewed), VerifyFix: true})
		}
		// The fix round after a blocking verification ends in a newer "fixed"
		// checkpoint; an older one means the stop came inside that round.
		if at := verifyFixAt(in.Events); at > 0 && cp.ReportID < at {
			return refuse("stopped inside the fix stage; continue cannot pick that up yet")
		}
		return with(ContinuePlan{Next: NextVerify, Stage: cp.Stage, Reviewer: laneOf(reviewed)})
	case "verified":
		return with(ContinuePlan{Next: NextLand, Stage: cp.Stage})
	}
	return refuse("the last checkpoint names the stage %q, which continue cannot pick up", cp.Stage)
}

// fillFixRounds sets the fix-round fields of a plan that the checkpoint
// boundary does not build, from the runs and events of the continue.
func fillFixRounds(in ContinueInput, plan ContinuePlan) ContinuePlan {
	plan.GateFixUsed = gateFixUsed(in.Request.Seat, in.Runs, in.Events)
	plan.ReviewFixUsed = reviewFixUsed(in.Request.Seat, in.Runs, in.Events)
	plan.FixUsed = plan.GateFixUsed || plan.ReviewFixUsed
	return plan
}

// newestWriterRun returns the newest run of the writer seat.
func newestWriterRun(writerRole string, runs []ledger.Run) (ledger.Run, bool) {
	var found ledger.Run
	ok := false
	for _, run := range runs {
		if run.Role == writerRole {
			found, ok = run, true
		}
	}
	return found, ok
}

// runAnswersFailure reports whether run started at or after a failing test or
// a blocking verdict: it is a fix of that failure, not a replacement writer.
func runAnswersFailure(run ledger.Run, events []ledger.Event) bool {
	_, gate := gateFixRun(run.Role, []ledger.Run{run}, events)
	_, review := reviewFixRun(run.Role, []ledger.Run{run}, events)
	return gate || review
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
// cap pick moved to or an earlier one the round went back to, so the request's
// reviewer alternatives and ReviewerBefore count as no change.
func laneChanged(cp checkpoint, r Request) string {
	if cp.Harness == "" {
		return ""
	}
	want := requestLaneOf(cp.Stage, r)
	if cp.Harness == want.Harness && cp.Model == want.Model {
		return ""
	}
	if cp.Stage == "reviewed" || cp.Stage == "verified" {
		for _, alt := range slices.Concat(r.ReviewerAlts, r.ReviewerBefore) {
			if cp.Harness == alt.Harness && cp.Model == alt.Model {
				return ""
			}
		}
	}
	return fmt.Sprintf("the lane of the %s checkpoint (%s) differs from the stored request's lane (%s); a lane change needs a decision (lane changed: CONT2)",
		cp.Stage, laneName(cp.Harness, cp.Model), laneName(want.Harness, want.Model))
}
