package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

// continueFixNote opens the fix prompt of a continue: the writer session that
// read the findings is gone, but its work is still in the worktree.
const continueFixNote = "an earlier session of this task stopped; the review findings below are for the work in this worktree."

// continueWriterNote tells the new writer run that an earlier run's work is
// still in the worktree; %s is the fork sha.
const continueWriterNote = "This task stopped outside (for example a provider quota) during an earlier writer run, before its report. That run's work is still in this worktree: uncommitted changes (git status, git diff) and commits since the base (git log --oneline %s..HEAD). Read it first, keep what is right, finish the task and file the report as usual."

// Continue runs a stopped task on from its stage boundary after an outside
// stop, with the normal rules; a dry run returns the plan and writes nothing.
func Continue(ctx context.Context, d Deps, repo string, p config.Project, id string, dryRun bool) (string, error) {
	return ContinueWith(ctx, d, repo, p, id, dryRun, ContinueOptions{})
}

// ContinueOptions carries the reviewer lane change a continue may take before
// the first review verdict.
type ContinueOptions struct {
	// Reviewer is the new reviewer lane; the zero value means no change.
	Reviewer Lane
	// ReviewerAlts are the alternatives rebuilt for the new lane, in the same
	// order and with the same rules a run builds them; empty means none. On a
	// tier other than reviewed they are the brief round's and are stored as
	// BriefAlts (applyReviewerLane).
	ReviewerAlts []Lane
	// Decision is the decision that backs the change, as "D-n".
	Decision string
	// Named is the harness/model of the lane the continue line named, when the
	// resolved Reviewer keeps it; "" when the lane is a quota fallback or the
	// flags named no harness or model.
	Named string
	// QuotaCheck is called once before the task is claimed, with the lane the
	// continue starts and the stage it starts at; nil means no check. A
	// non-nil error refuses the continue before anything is recorded.
	QuotaCheck func(ctx context.Context, lane Lane, next ContinueNext) error
	// SizeOK is the decision ("D-n") that lets a task stopped by its size go
	// on; empty means none. It is stored in the task's request, so a continue
	// after it keeps the ticket too.
	SizeOK string
	// FixOK is the decision ("D-n") that lets a task stopped by a blocking
	// verification take one fix round; empty means none.
	FixOK string
	// Findings is the text of an outside review's blocking findings, with the
	// decision ("D-n") that lets a held ready task take one fix round after it;
	// empty means none.
	Findings string
	// ToBranch is the branch a continue --to-branch names for a held ready
	// task's landing: the task's own commits are recorded as one new branch
	// created from the current base instead of a squash commit onto the base.
	// Empty means the ordinary landing. Only a ready task held with run --hold
	// takes it (landHeld).
	ToBranch string
	// OntoBranch is the branch a continue --onto-branch names: the task's own
	// commits land on this existing local branch, moved by a fast-forward or
	// one merge commit, never rewritten (GitHub #62). At most one of the two.
	OntoBranch string
}

// ContinueWith is Continue with the reviewer lane change a stopped task may
// take before any reviewer judged the work.
func ContinueWith(ctx context.Context, d Deps, repo string, p config.Project, id string, dryRun bool, opts ContinueOptions) (string, error) {
	d.Roles = rolesOf(p)
	d.landApply = p.Land.Mode == config.LandApply
	if id == "" {
		return "", errors.New(continueRefused + "task id is empty")
	}
	// The pid is read before the plan's snapshot: the claim below compares
	// against it, so a concurrent winner's pid can never be replaced.
	clientPID, _, err := d.Ledger.ClientPID(id)
	if err != nil {
		return id, fmt.Errorf("%sthe client pid of %s cannot be read: %w", continueRefused, id, err)
	}
	clientDead := clientPID > 0 && !d.clientAlive()(clientPID)
	task, err := d.Ledger.Task(id)
	if err != nil {
		return id, fmt.Errorf("%stask %s cannot be read: %w", continueRefused, id, err)
	}
	encoded, worktree, ok, err := d.Ledger.TaskRequest(id)
	if err != nil {
		return id, fmt.Errorf("%sthe stored request of %s cannot be read: %w", continueRefused, id, err)
	}
	var r Request
	if ok {
		if err := json.Unmarshal([]byte(encoded), &r); err != nil {
			return id, fmt.Errorf("%sthe stored request of %s is unreadable: %w", continueRefused, id, err)
		}
	}
	// A merge request cannot be continued in apply mode: apply commits nothing
	// in the worktree, so the merge could neither be concluded nor landed. The
	// check runs before any claim or worktree read, and a dry run refuses too.
	if d.landApply && r.MergeSHA != "" {
		return id, errors.New(continueRefused + "a merge request cannot be continued in apply mode; run the merge in squash mode")
	}
	if strings.TrimSpace(r.TestCmd) != "" {
		p.TestCmd = strings.TrimSpace(r.TestCmd)
	}
	r = d.withProjectRules(p, r)
	if r.Seat == "" {
		r.Seat = d.writerSeat(r)
	}
	ontoBranch := strings.TrimSpace(opts.OntoBranch)
	tb := strings.TrimSpace(opts.ToBranch)
	if tb != "" && ontoBranch != "" {
		return id, errors.New(continueRefused + "use --to-branch or --onto-branch, not both")
	}
	flag := "--to-branch"
	if tb == "" && ontoBranch != "" {
		tb, flag = ontoBranch, "--onto-branch"
	}
	// landingOnto records the mode the task's landing dispatch stands under; a
	// recovery of an onto landing prints the onto result line, not the plan
	// line (GitHub #62).
	landingOnto := false
	if tb != "" {
		if !r.Hold {
			if task.Status == "ready" {
				return id, errors.New(continueRefused + fmt.Sprintf("%s lands a task held with run --hold; this task was not held, plain anjir2 continue applies it", flag))
			}
			return id, errors.New(continueRefused + fmt.Sprintf("%s lands a task held with run --hold; task %s was not held", flag, id))
		}
		// A working client crash and a stop both resume at the landing
		// itself when its dispatch stands (heldLandStage reads the branch
		// back); other statuses wait for the task to reach its boundary.
		if task.Status != "ready" && task.Status != "working" && task.Status != "stopped" {
			return id, errors.New(continueRefused + fmt.Sprintf("%s lands a held task at its landing; task %s is %s; run the plain continue, then anjir2 continue %s %s once it is stopped or ready", flag, id, task.Status, id, flag))
		}
		if task.Status != "ready" {
			// A stop or a crash is a landing point only once this task's
			// landing dispatch stands, or its landed proof leaves only
			// cleanup; before the landing the plain continue drives it on.
			events, err := d.Ledger.Events(id)
			if err != nil {
				return id, fmt.Errorf("%sthe events of %s cannot be read: %w", continueRefused, id, err)
			}
			if _, landed := heldLandedEvent(events); !landed {
				has := false
				recordedBase, recordedTo := "", ""
				recordedOnto := false
				if ready, ok := newestHeldReadyEvent(events); ok {
					recordedBase, recordedTo, recordedOnto, _, has, _ = heldLandingTarget(events, ready.ID)
					landingOnto = recordedOnto
				}
				if !has {
					return id, errors.New(continueRefused + fmt.Sprintf("%s lands a held task at its landing; task %s is %s before any landing dispatch; run the plain continue to reach the landing, then anjir2 continue %s %s", flag, id, task.Status, id, flag))
				}
				// A flag-swapped retry of a recorded branch landing refuses here,
				// before the claim and any continue event.
				if recordedTo != "" && recordedOnto != (flag == "--onto-branch") {
					reason := heldBranchMismatch(id, recordedBase, recordedTo, recordedOnto, tb, flag == "--onto-branch")
					return id, errors.New(continueRefused + reason)
				}
			}
		}
	}
	// A ready task goes to the apply stage, which runs before the events, the
	// runs and the worktree state are read: its refusals change nothing. A size
	// answer has nothing to ask there, and nothing may be claimed for it.
	if task.Status == "ready" && opts.SizeOK != "" {
		return id, errors.New(continueRefused + sizeOKStopRefusal)
	}
	if task.Status == "ready" {
		if r.Hold {
			if opts.Findings != "" {
				return d.fixHeld(ctx, repo, p, task, r, worktree, clientPID, dryRun, opts)
			}
			return d.landHeld(ctx, repo, p, task, r, worktree, clientPID, dryRun, opts)
		}
		return d.applyReady(ctx, repo, p, task, r, worktree, clientPID, dryRun, opts)
	}

	events, err := d.Ledger.Events(id)
	if err != nil {
		return id, fmt.Errorf("%sthe events of %s cannot be read: %w", continueRefused, id, err)
	}
	// An adopted merge whose abort is not recorded may still be mid-merge in the
	// main checkout: refuse before the clean read, the plan and any claim.
	if r.AdoptMerge && !adoptAborted(events) {
		return id, errors.New(continueRefused + adoptPending(r.MergeSHA).Error())
	}
	// An apply that recorded its writing line and never got further may have
	// written into the main checkout, so the clean read of it decides whether
	// this continue can plan at all. Every other continue reads no main
	// checkout here.
	mainDirty := false
	if open, _ := applyEventState(events, id); open {
		clean, err := d.Git.Clean(repo)
		if err != nil {
			return id, fmt.Errorf("%sread the main checkout: %w", continueRefused, err)
		}
		mainDirty = !clean
	}
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return id, fmt.Errorf("%sthe runs of %s cannot be read: %w", continueRefused, id, err)
	}
	used := continueCount(events) - uncountedContinues(events, runs)
	_, heldLanded := heldLandedEvent(events)
	heldLanded = r.Hold && heldLanded
	landingDispatch := false
	if r.Hold && !heldLanded {
		if ready, ok := newestHeldReadyEvent(events); ok {
			_, _, _, _, landingDispatch, _ = heldLandingTarget(events, ready.ID)
		}
	}
	exists, clean, tip := false, false, ""
	if !heldLanded {
		exists, clean, tip, err = d.continueState(worktree, task.Branch)
		if err != nil {
			return id, fmt.Errorf("%s%s", continueRefused, err)
		}
	}
	base := p.BaseBranch
	if base == "" {
		if base, err = d.Git.CurrentBranch(repo); err != nil {
			return id, fmt.Errorf("%sfind base branch: %w", continueRefused, err)
		}
	}
	tipOnBase := false
	forkUnknown := false
	fork := ""
	if tip != "" {
		fork, err = d.Git.MergeBase(repo, base, tip)
		if err != nil {
			forkUnknown = true
		} else {
			tipOnBase = fork == tip
		}
	}
	plan := PlanContinue(ContinueInput{
		Task: task, Request: r, HasRequest: ok, Worktree: worktree,
		Events: events, Runs: runs, WorktreeExists: exists, WorktreeClean: clean,
		Tip: tip, Continues: used, ClientDead: clientDead,
		MainDirty:        mainDirty,
		ReviewerOverride: opts.Reviewer != (Lane{}), TipOnBase: tipOnBase,
		ForkUnknown: forkUnknown, SizeOK: opts.SizeOK != "", FixOK: opts.FixOK != "",
		HeldLanded: heldLanded, LandingDispatch: landingDispatch,
	})
	if plan.ApplyCrash && !dryRun {
		t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
		return id, d.stopApplyCrash(ctx, t, clientPID)
	}
	if plan.Reason != "" {
		return id, errors.New(continueRefused + plan.Reason)
	}
	if plan.Leftover {
		plan.LeftoverBase = fork
	}
	findings, err := d.continueFindings(id, plan)
	if err != nil {
		return id, err
	}
	line := continueLine(id, plan, used+1, clientPID)
	if dryRun {
		if opts.Reviewer != (Lane{}) {
			line += fmt.Sprintf("; reviewer lane %s -> %s by %s", laneName(oldReviewer(r).Harness, oldReviewer(r).Model), laneName(opts.Reviewer.Harness, opts.Reviewer.Model), opts.Decision)
		}
		return line, nil
	}
	if opts.QuotaCheck != nil {
		if lane, ok := startLane(r, plan, opts); ok {
			if err := opts.QuotaCheck(ctx, lane, plan.Next); err != nil {
				return id, fmt.Errorf("%s%w", continueRefused, err)
			}
		}
	}
	// The claim compares and writes the pid and the status in one statement, so a
	// second continue that read the same pair loses it, and one that reads the
	// new live pid is refused by the plan.
	claimed, err := d.Ledger.ClaimTask(id, clientPID, d.pid(), task.Status)
	if err != nil {
		return id, fmt.Errorf("%sclaim the task: %w", continueRefused, err)
	}
	if !claimed {
		return id, errors.New(continueRefused + "another client took the task")
	}
	if plan.AfterCrash {
		// The task was working with a dead client, so that client is the only
		// process that took the apply lock for it: its claim is safe to drop.
		_, _ = d.Ledger.ReleaseClaim(applyLockKey, id)
	}

	old := oldReviewer(r)
	if opts.Reviewer != (Lane{}) {
		applyReviewerLane(&r, opts.Reviewer, opts.ReviewerAlts, opts.Named, opts.Decision)
	}
	if opts.SizeOK != "" {
		r.SizeOK = opts.SizeOK
	}
	targetBranch := strings.TrimSpace(opts.ToBranch)
	if targetBranch == "" {
		targetBranch = ontoBranch
	}
	t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger), toBranch: targetBranch, onto: ontoBranch != ""}
	note := t.noter(d)
	if opts.Reviewer != (Lane{}) {
		laneLine := fmt.Sprintf("lane: reviewer %s -> %s by %s", laneName(old.Harness, old.Model), laneName(opts.Reviewer.Harness, opts.Reviewer.Model), opts.Decision)
		if err := note("dispatch", laneLine); err != nil {
			return id, t.fail(ctx, d, err.Error(), err)
		}
	}
	if opts.SizeOK != "" || opts.Reviewer != (Lane{}) {
		if err := d.rewriteRequest(id, encoded, worktree, opts); err != nil {
			reason := "store the reviewer lane"
			if opts.SizeOK != "" {
				reason = "store the size answer"
			}
			return id, t.fail(ctx, d, fmt.Sprintf("%s: %v", reason, err), outside(err))
		}
	}
	dispatch := fmt.Sprintf("continue: at %s after an outside stop (%d of %d)", plan.Next, used+1, continueLimit)
	if plan.HandWriter {
		dispatch = fmt.Sprintf("continue: continued after a hand writer (%d of %d)", used+1, continueLimit)
	}
	if plan.AfterCrash {
		dispatch = fmt.Sprintf("continue: at %s after a client crash (pid %d) (%d of %d)", plan.Next, clientPID, used+1, continueLimit)
		if plan.HandWriter {
			dispatch = fmt.Sprintf("continue: continued after a hand writer, after a client crash (pid %d) (%d of %d)", clientPID, used+1, continueLimit)
		}
	}
	if plan.VerifyFix {
		dispatch = fmt.Sprintf("%s by %s (%d of %d)", verifyFixDispatch, opts.FixOK, used+1, continueLimit)
	}
	if err := note("dispatch", dispatch); err != nil {
		return id, t.fail(ctx, d, err.Error(), err)
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
	}
	if err := t.continueFrom(ctx, d, plan, findings); err != nil {
		return id, err
	}
	if landingOnto && plan.Next == NextLand {
		return fmt.Sprintf("continue %s: landed held task onto branch %s", id, targetBranch), nil
	}
	return line, nil
}

// oldReviewer is the reviewer lane a stored request holds: the reviewer's, or
// the brief reviewer's when no reviewer is set.
func oldReviewer(r Request) Lane {
	if r.Reviewer != (Lane{}) {
		return r.Reviewer
	}
	return r.BriefReviewer
}

// startLane is the lane a continue starts, for the quota check: the writer's
// for the writer, gate and review-fix stages, the new or the stored reviewer's
// for a review, the checkpoint's reviewer for a verification and the brief
// round's lane for a brief: the flags' lane on a tier where they name it
// (applyReviewerLane), else the stored brief lane, never the run's reviewer. The land, hand commit and apply cleanup stages
// start no lane, and neither does a lane with no harness.
func startLane(r Request, plan ContinuePlan, opts ContinueOptions) (Lane, bool) {
	var lane Lane
	switch plan.Next {
	case NextWriter, NextGate, NextReviewFix:
		lane = Lane{Harness: r.Harness, Model: r.Model, Effort: r.Effort}
	case NextReview:
		lane = r.Reviewer
		if opts.Reviewer != (Lane{}) {
			lane = opts.Reviewer
		}
	case NextVerify:
		lane = plan.Reviewer
	case NextBrief:
		lane = r.BriefReviewer
		if opts.Reviewer != (Lane{}) && r.tier() != TierReviewed {
			lane = opts.Reviewer
		}
	default:
		return Lane{}, false
	}
	return lane, lane.Harness != ""
}

// rewriteRequest stores the continue's size answer and lane change in one
// decoded copy of the stored request, so neither write starts from stale text.
func (d Deps) rewriteRequest(id, encoded, worktree string, opts ContinueOptions) error {
	var stored Request
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		return err
	}
	if opts.SizeOK != "" {
		stored.SizeOK = opts.SizeOK
	}
	if opts.Reviewer != (Lane{}) {
		applyReviewerLane(&stored, opts.Reviewer, opts.ReviewerAlts, opts.Named, opts.Decision)
	}
	out, err := encodeRequest(stored)
	if err != nil {
		return err
	}
	return d.storeTaskRequest()(id, out, worktree)
}

// storeTaskRequest writes a task's stored request: the fake or override d
// carries, else the ledger.
func (d Deps) storeTaskRequest() func(id, requestJSON, worktree string) error {
	if d.storeRequest != nil {
		return d.storeRequest
	}
	return d.Ledger.SetTaskRequest
}

// applyReviewerLane sets the reviewer lane on a request as a run would: the
// reviewed tier keeps it and its alternatives as the reviewer's and leaves the
// brief lane, which the brief-reviewer seat chose, as stored; every other tier
// sets the brief lane and its alternatives (BriefAlts) and leaves the
// reviewer's alternatives as stored. The lane the
// continue line named replaces the stored name; a fallback lane clears it.
func applyReviewerLane(r *Request, lane Lane, alts []Lane, named, decision string) {
	if r.tier() == TierReviewed {
		r.Reviewer = lane
		r.ReviewerActor = lane.Actor
		r.ReviewerAlts = alts
		r.ReviewerBefore = nil
	} else {
		r.BriefReviewer = lane
		r.Reviewer = Lane{}
		r.BriefAlts = alts
	}
	if named == "" {
		r.ReviewerNamed, r.ReviewerNamedBy = "", ""
		return
	}
	r.ReviewerNamed, r.ReviewerNamedBy = named, decision
}

// continueState reads the state of the worktree a continue needs: whether it
// exists, whether it is clean, and the branch tip.
func (d Deps) continueState(worktree, branch string) (exists, clean bool, tip string, err error) {
	if worktree == "" {
		return false, false, "", nil
	}
	if _, err := os.Stat(worktree); err != nil {
		if os.IsNotExist(err) {
			return false, false, "", nil
		}
		return false, false, "", fmt.Errorf("read the worktree %s: %w", worktree, err)
	}
	clean, err = d.Git.Clean(worktree)
	if err != nil {
		return true, false, "", fmt.Errorf("check the worktree %s: %w", worktree, err)
	}
	if branch == "" {
		return true, clean, "", nil
	}
	tip, err = d.Git.Head(worktree, branch)
	if err != nil {
		return true, clean, "", fmt.Errorf("read the branch tip of %s: %w", branch, err)
	}
	return true, clean, tip, nil
}

// continueFindings returns the body of the newest reviewer report when the
// plan needs it, and refuses a plan whose findings are missing.
func (d Deps) continueFindings(id string, plan ContinuePlan) (string, error) {
	if plan.Next != NextReviewFix && plan.Next != NextVerify {
		return "", nil
	}
	reports := report.ReviewerReports(d.ReportDir, id)
	if plan.VerifyFix {
		return d.judgedFindings(id, reports)
	}
	if len(reports) == 0 {
		return "", errors.New(continueRefused + "no reviewer report is filed; continue cannot read the findings")
	}
	body, err := os.ReadFile(reports[0].Path)
	if err != nil {
		return "", fmt.Errorf("%sread the findings of %s: %w", continueRefused, id, err)
	}
	findings := string(body)
	if plan.Next == NextVerify {
		events, err := d.Ledger.Events(id)
		if err != nil {
			return "", fmt.Errorf("%sthe events of %s cannot be read: %w", continueRefused, id, err)
		}
		if note, ok := fixBasis(events); ok && note.path != "" {
			findings = appendFixNote(findings, note)
		}
	}
	return findings, nil
}

// judgedFindings returns the consumed (.read) report whose VERDICT line the
// stopping verification's "verify: " verdict holds, or refuses when it is gone.
func (d Deps) judgedFindings(id string, reports []report.ReviewerReport) (string, error) {
	events, err := d.Ledger.Events(id)
	if err != nil {
		return "", fmt.Errorf("%sthe events of %s cannot be read: %w", continueRefused, id, err)
	}
	judged := ""
	for i := len(events) - 1; i >= 0 && judged == ""; i-- {
		if events[i].Kind == "verdict" {
			judged = events[i].Line
		}
	}
	for _, r := range reports {
		if !strings.HasSuffix(r.Path, ".read") {
			continue
		}
		body, err := os.ReadFile(r.Path)
		if err != nil {
			return "", fmt.Errorf("%sread the findings of %s: %w", continueRefused, id, err)
		}
		if v, ok := parseVerdict(string(body)); ok && "verify: "+v.line == judged {
			return string(body), nil
		}
		break
	}
	return "", errors.New(continueRefused + "the report the blocking verification judged is missing; continue cannot read its findings")
}

// continueCount counts the continues a task already used: the dispatch events
// whose text starts with "continue:".
func continueCount(events []ledger.Event) int {
	n := 0
	for _, event := range events {
		if event.Kind == "dispatch" && strings.HasPrefix(event.Line, "continue:") {
			n++
		}
	}
	return n
}

// continueLine is the one line a continue prints: the stage it starts at, the
// checkpoint it follows, and which continue of the limit this is.
func continueLine(id string, plan ContinuePlan, n, pid int) string {
	if plan.VerifyFix {
		return fmt.Sprintf("continue %s: review fix after a blocking verification (%d of %d)", id, n, continueLimit)
	}
	if plan.AfterCrash {
		if plan.HandWriter {
			return fmt.Sprintf("continue %s: continued after a hand writer, after a client crash (pid %d) (%d of %d)", id, pid, n, continueLimit)
		}
		return fmt.Sprintf("continue %s: %s after a client crash (pid %d) (%d of %d)", id, plan.Next, pid, n, continueLimit)
	}
	if plan.HandWriter {
		return fmt.Sprintf("continue %s: continued after a hand writer (%d of %d)", id, n, continueLimit)
	}
	if plan.Next == NextWriter {
		if plan.Leftover {
			return fmt.Sprintf("continue %s: writer after an outside stop, keeping the earlier writer's work (%d of %d)", id, n, continueLimit)
		}
		return fmt.Sprintf("continue %s: writer after an outside stop (%d of %d)", id, n, continueLimit)
	}
	if plan.Next == NextApplyCleanup {
		return fmt.Sprintf("continue %s: apply cleanup after an outside stop (%d of %d)", id, n, continueLimit)
	}
	if plan.Next == NextHeldCleanup {
		return fmt.Sprintf("continue %s: held landing cleanup after an outside stop (%d of %d)", id, n, continueLimit)
	}
	if plan.Next == NextBrief {
		return fmt.Sprintf("continue %s: brief after an outside stop (%d of %d)", id, n, continueLimit)
	}
	return fmt.Sprintf("continue %s: %s after the %s checkpoint (%d of %d)", id, plan.Next, plan.Stage, n, continueLimit)
}

// continueFrom runs the planned stage and every stage after it, with the
// normal rules.
func (t *taskState) continueFrom(ctx context.Context, d Deps, plan ContinuePlan, findings string) error {
	switch plan.Next {
	case NextHandCommit:
		if err := t.handWriterCommit(ctx, d); err != nil {
			return err
		}
		if err := t.continueStages(ctx, d, plan, findings); err != nil {
			return err
		}
	case NextGate, NextReview:
		if err := t.continueStages(ctx, d, plan, findings); err != nil {
			return err
		}
	case NextReviewFix:
		if plan.Reviewer != (Lane{}) {
			// The lane that reviewed verifies the fix (D-223); the actor lookup
			// reads the stored request before the lane is reassigned.
			t.req.ReviewerActor = actorOfLane(t.req, plan.Reviewer)
			t.req.Reviewer = plan.Reviewer
		}
		if err := t.continueFix(ctx, d, findings); err != nil {
			return err
		}
	case NextVerify:
		if err := t.gateAtContinue(ctx, d, plan); err != nil {
			return err
		}
		if err := t.continueVerify(ctx, d, plan.Reviewer, findings); err != nil {
			return err
		}
	case NextLand:
		// A one-shot's "tested" checkpoint was never counted: the lands after a
		// review ("reviewed" and "verified") were counted before that review.
		if plan.Stage == "tested" {
			if err := t.sizeCheck(ctx, d); err != nil {
				return err
			}
		}
	case NextApplyCleanup:
		return t.finishApplied(ctx, d)
	case NextHeldCleanup:
		return t.finishLanded(ctx, d)
	case NextBrief, NextWriter:
		scratchDir, err := d.scratchStore().Create(t.repo, t.id)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("create scratch dir: %v", err), outside(err))
		}
		events, err := d.Ledger.Events(t.id)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the events: %v", err), outside(err))
		}
		note := ""
		if plan.Leftover && plan.Next == NextWriter {
			note = fmt.Sprintf(continueWriterNote, plan.LeftoverBase)
		}
		return t.fromBrief(ctx, d, scratchDir, briefVerdictRecorded(events), note)
	default:
		return t.fail(ctx, d, fmt.Sprintf("continue cannot start at the stage %q", plan.Next), errors.New("unknown continue stage"))
	}
	return t.landStage(ctx, d)
}

// briefVerdictRecorded reports whether a non-blocking brief verdict is on the
// task, so a rerun brief round is skipped.
func briefVerdictRecorded(events []ledger.Event) bool {
	for _, event := range events {
		if event.Kind != "verdict" {
			continue
		}
		switch {
		case event.Line == "brief: OK":
			return true
		case strings.HasPrefix(event.Line, "brief: skipped"):
			return true
		case strings.HasPrefix(event.Line, "brief: gaps of ") && strings.HasSuffix(event.Line, " answered"):
			return true
		}
	}
	return false
}

// continueStages runs the gate and the reviewed tier's review; a blocking
// review after a hand writer or a used fix round stops the task.
func (t *taskState) continueStages(ctx context.Context, d Deps, plan ContinuePlan, findings string) error {
	if err := t.gateAtContinue(ctx, d, plan); err != nil {
		return err
	}
	if err := t.sizeCheck(ctx, d); err != nil {
		return err
	}
	if t.req.tier() != TierReviewed {
		return nil
	}
	if err := t.returnReviewLane(ctx, d); err != nil {
		return err
	}
	if err := t.pickReviewLane(ctx, d); err != nil {
		return err
	}
	s := t.reviewStepOf(d)
	v, err := d.reviewLanes(ctx, &s, func(s reviewStep) (verdict, error) { return d.review(ctx, s) }, "review")
	t.keepReviewLane(s)
	if err != nil {
		return err
	}
	if err := d.writeReviewed(ctx, s, v); err != nil {
		return err
	}
	if v.ok {
		return nil
	}
	runs, err := d.Ledger.Runs(t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the runs: %v", err), outside(err))
	}
	events, err := d.Ledger.Events(t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the events: %v", err), outside(err))
	}
	writerSeat := d.writerSeat(t.req)
	// The review's fix round is spent only by a writer run that started at or
	// after a blocking verdict, so a replacement writer (after an outside
	// stop, a lane switch, a hand writer) still gets the fix round.
	if plan.ReviewFixUsed || reviewFixUsed(writerSeat, runs, events) {
		reason := "blocking after the fix round"
		if fix, ok := reviewFixRun(writerSeat, runs, events); ok && fix.Origin == ledger.OriginHand {
			reason = "blocking after the hand writer"
		}
		return t.fail(ctx, d, reason, nil)
	}
	return t.continueFix(ctx, d, v.text)
}

// continueFix runs the review's one fix round after a stop in a new writer
// session, gates its work and has it verified.
func (t *taskState) continueFix(ctx context.Context, d Deps, findings string) error {
	s := t.reviewStepOf(d)
	s.workerPane = "" // the writer session of the earlier run is gone
	// A note filed while the task was stopped is used without a hold.
	findings, err := d.fixFindings(ctx, s, findings)
	if err != nil {
		return d.stopFix(ctx, s, err)
	}
	scratchDir, err := d.scratchStore().Create(t.repo, t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	prompt := continueFixNote + "\n\n" + reviewFixPromptWithRules(t.req.WriterUserRules, d.agentPrompt(t.id, t.dir), findings)
	d.discardReports(ctx, t.id, d.roles().Writer)
	w, err := t.startWriter(ctx, d, workerSession{prompt: prompt, scratchDir: scratchDir, label: "fix"})
	if err != nil {
		return err
	}
	if w.exit != nil {
		if w.exit.runReason == "" {
			return t.fail(ctx, d, w.exit.reason, w.exit.cause)
		}
		return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, w.exit.reason, w.exit.runReason, w.exit.cause)
	}
	s.workerPane = w.pane
	reportID, err := d.awaitFix(ctx, s, w.pane, w.run)
	if err != nil {
		return d.stopFix(ctx, s, err)
	}
	if err := d.fixDone(ctx, s, t.p.TestCmd, reportID, reviewFixTestFailed, "out of scope after the review fix"); err != nil {
		return d.stopFix(ctx, s, err)
	}
	return d.verifyFix(ctx, s, findings)
}

// continueVerify verifies the fix at a continue with the reviewer lane of the
// reviewed checkpoint that blocked it.
func (t *taskState) continueVerify(ctx context.Context, d Deps, lane Lane, findings string) error {
	s := t.reviewStepOf(d)
	s.req.Reviewer = lane
	s.req.ReviewerActor = actorOfLane(t.req, lane)
	return d.verifyFix(ctx, s, findings)
}

// gateAtContinue runs the gate after a stop: a failing round opens a new
// writer session with the gate's fix prompt, then the gate runs once more. A
// spent fix round stops on a failure, and a re-gate before a verification
// keeps the "fixed" checkpoint as the last boundary.
func (t *taskState) gateAtContinue(ctx context.Context, d Deps, plan ContinuePlan) error {
	note := t.noter(d)
	required := requiredCheck{cmd: t.p.RequiredTests.Cmd, pass: t.p.RequiredTests.Pass, names: t.req.RequiredTests}
	g, err := d.verify(ctx, t.dir, t.base, t.p.TestCmd, t.req.ExtraTestCmd, required, t.req.Scope, t.req.Reserved, t.req.mergeIdentity())
	if err != nil {
		return t.fail(ctx, d, stopReason(err), outside(err))
	}
	g = g.forTier(t.req.tier(), d.modifiedFiles(t.dir, t.base), t.p.TestFileGlobs())
	if err := noteGate(g, d.ReportDir, t.id, note); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	if !g.failed() {
		if plan.Next == NextVerify {
			return nil
		}
		return t.testedStage(ctx, d, note)
	}
	if plan.GateFixUsed {
		err := finalGateErr("test failed after the fix", "out of scope after the fix", g)
		return t.fail(ctx, d, stopReason(err), err)
	}
	scratchDir, err := d.scratchStore().Create(t.repo, t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	prompt := fixPromptWithRules(t.req.WriterUserRules, d.agentPrompt(t.id, t.dir), t.base, t.req.Scope, g)
	d.discardReports(ctx, t.id, d.roles().Writer)
	w, err := t.startWriter(ctx, d, workerSession{prompt: prompt, scratchDir: scratchDir, label: "fix"})
	if err != nil {
		return err
	}
	if w.exit != nil {
		if w.exit.runReason == "" {
			return t.fail(ctx, d, w.exit.reason, w.exit.cause)
		}
		return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, w.exit.reason, w.exit.runReason, w.exit.cause)
	}
	s := t.reviewStepOf(d)
	s.workerPane = w.pane
	reportID, err := d.awaitFix(ctx, s, w.pane, w.run)
	if err != nil {
		return d.stopFix(ctx, s, err)
	}
	if err := d.fixDone(ctx, s, t.p.TestCmd, reportID, "test failed twice: "+t.p.TestCmd, "out of scope after the fix"); err != nil {
		return d.stopFix(ctx, s, err)
	}
	return t.testedStage(ctx, d, note)
}
