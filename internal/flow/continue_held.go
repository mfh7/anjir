package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// heldReadyPrefix starts the merge event a held squash task writes when it
	// ends ready with its worktree and branch kept.
	heldReadyPrefix = "ready: held "
	// heldLandingPrefix starts the dispatch event that records a continue
	// taking a held task onto the base it lands on.
	heldLandingPrefix = "land: held task onto "
	// heldToBranchCut separates the target branch in the landing dispatch of
	// a continue run with --to-branch: the task's own commits are recorded as
	// one new branch instead of a squash commit on the base.
	heldToBranchCut = " to branch "
	// landedPrefix starts the merge event a held landing records as proof.
	landedPrefix = "landed "
)

// errHeldLandingBase is the malformed landing record: a dispatch line that
// names no base branch cannot be recovered from without guessing.
var errHeldLandingBase = errors.New("the landing dispatch names no base branch")

// newestHeldReadyEvent returns the newest held-ready merge event of a task.
func newestHeldReadyEvent(events []ledger.Event) (ledger.Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "merge" && strings.HasPrefix(e.Line, heldReadyPrefix) {
			return e, true
		}
	}
	return ledger.Event{}, false
}

// heldLandingEvidence reports whether a task carries a landing dispatch or a
// landed line, with or without a held-ready event.
func heldLandingEvidence(events []ledger.Event) bool {
	for _, e := range events {
		if e.Kind == "dispatch" && strings.HasPrefix(e.Line, heldLandingPrefix) {
			return true
		}
		if e.Kind == "merge" && strings.HasPrefix(e.Line, landedPrefix) {
			return true
		}
	}
	return false
}

// heldLandingTarget returns the base and the target branch of the newest
// landing dispatch newer than readyID, whether one exists, whether both a base
// landing and a branch landing stand (mixed), and an error when a line is
// malformed: a missing or spaced base, or a branch cut with a missing or
// spaced name. branch is empty for the ordinary landing onto the base; for a
// mixed record the base names the base landing to recover and branch the
// newest branch name.
func heldLandingTarget(events []ledger.Event, readyID int64) (base, branch string, mixed, has bool, err error) {
	newestBase, newestBaseAt, newestBranch, newestBranchAt := "", int64(-1), "", int64(-1)
	anyBase, anyBranch, anyAt := "", "", int64(-1)
	for _, e := range events {
		if e.ID <= readyID {
			continue
		}
		if e.Kind != "dispatch" || !strings.HasPrefix(e.Line, heldLandingPrefix) {
			continue
		}
		rest := strings.TrimPrefix(e.Line, heldLandingPrefix)
		var b, to string
		if before, cutTo, cut := strings.Cut(rest, heldToBranchCut); cut {
			if before == "" || cutTo == "" || strings.ContainsAny(before, " \t\r\n") || strings.ContainsAny(cutTo, " \t\r\n") {
				return "", "", false, true, errHeldLandingBase
			}
			b, to = before, cutTo
		} else {
			if rest == "" || strings.ContainsAny(rest, " \t\r\n") {
				return "", "", false, true, errHeldLandingBase
			}
			b = rest
		}
		has = true
		if e.ID > anyAt {
			anyBase, anyBranch, anyAt = b, to, e.ID
		}
		if to == "" {
			if e.ID > newestBaseAt {
				newestBase, newestBaseAt = b, e.ID
			}
		} else if e.ID > newestBranchAt {
			newestBranch, newestBranchAt = to, e.ID
		}
	}
	if !has {
		return "", "", false, false, nil
	}
	if newestBase != "" && newestBranch != "" {
		// A base landing and a branch landing of the same task cannot both
		// stand for a branch landing: the branch one could double-land a base
		// commit that a crashed base landing left without its proof. The
		// plain continue can still recover the base landing.
		return newestBase, newestBranch, true, true, nil
	}
	return anyBase, anyBranch, false, true, nil
}

// heldLandingMixed is the stop text of a task whose landing record names both
// landings.
func heldLandingMixed(id, base, branch string) string {
	return fmt.Sprintf("the landing dispatches of %s name both a landing onto %s and a landing to branch %s: run anjir2 continue %s without --to-branch to finish the landing on the base, or close it", id, base, branch, id)
}

// heldBranchMismatch is the instruction of a continue whose landing differs
// from the landing the task's dispatch already recorded: the plain continue of
// a to-branch landing, or a to-branch (or plain) continue naming another
// target than the recorded one.
func heldBranchMismatch(id, base, recordedTo, askedTo string) string {
	switch {
	case askedTo == "":
		return fmt.Sprintf("the landing dispatch of %s named branch %s; run anjir2 continue %s --to-branch %s to finish it, or close it", id, recordedTo, id, recordedTo)
	case recordedTo == "":
		return fmt.Sprintf("the landing dispatch of %s named a landing onto %s; plain anjir2 continue %s finishes it, or close it", id, base, id)
	default:
		return fmt.Sprintf("the landing dispatch of %s named branch %s, not %s; run anjir2 continue %s --to-branch %s, or close it", id, recordedTo, askedTo, id, recordedTo)
	}
}

// heldLandedEvent returns the newest landed merge event when it is newer than
// the newest held-ready event; an older landed line never counts.
func heldLandedEvent(events []ledger.Event) (ledger.Event, bool) {
	ready, ok := newestHeldReadyEvent(events)
	if !ok {
		return ledger.Event{}, false
	}
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "merge" && strings.HasPrefix(e.Line, landedPrefix) {
			if e.ID > ready.ID {
				return e, true
			}
			return ledger.Event{}, false
		}
	}
	return ledger.Event{}, false
}

// landHeld lands a held ready squash task on the base with the ordinary land
// rules. A dry run or a dirty main checkout answers without touching the task;
// every refusal comes before the claim, and every failure after it goes
// through the task's fail exit.
func (d Deps) landHeld(ctx context.Context, repo string, p config.Project, task ledger.Task, r Request, worktree string, clientPID int, dryRun bool, opts ContinueOptions) (string, error) {
	id := task.ID
	toBranch := strings.TrimSpace(opts.ToBranch)
	refuse := func(reason string) (string, error) {
		return id, errors.New(continueRefused + reason)
	}
	if opts.Reviewer != (Lane{}) {
		return refuse("a ready task takes no reviewer lane change")
	}
	if p.Land.Mode == config.LandApply {
		return refuse(fmt.Sprintf("task %s was held with --hold in squash mode, but [land] mode is not squash; set mode = \"squash\" again or close it", id))
	}
	missing := fmt.Sprintf("the worktree %s of ready task %s is missing; close it", worktree, id)
	if worktree == "" {
		return refuse(missing)
	}
	if _, err := os.Stat(worktree); err != nil {
		if os.IsNotExist(err) {
			return refuse(missing)
		}
		return refuse(fmt.Sprintf("read the worktree %s: %v", worktree, err))
	}
	events, err := d.Ledger.Events(id)
	if err != nil {
		return refuse(fmt.Sprintf("the events of %s cannot be read: %v", id, err))
	}
	ready, ok := newestHeldReadyEvent(events)
	if !ok {
		return refuse(fmt.Sprintf("task %s has no held-ready event; close it", id))
	}
	head, branch, err := d.Git.CheckoutHead(repo)
	if err != nil {
		return refuse(fmt.Sprintf("read the main checkout: %v", err))
	}
	name := branch
	if name == "" {
		name = "detached HEAD"
	}
	clean, err := d.Git.Clean(repo)
	if err != nil {
		return refuse(fmt.Sprintf("read the main checkout: %v", err))
	}
	if dryRun {
		line := fmt.Sprintf("continue %s: land onto %s at %s", id, name, shortSHA(head))
		if toBranch != "" {
			line += fmt.Sprintf(" to branch %s", toBranch)
		}
		if !clean {
			line += fmt.Sprintf("; the main checkout is not clean, %s stays ready", id)
		}
		return line, nil
	}
	if !clean {
		return fmt.Sprintf("continue %s: the main checkout is not clean; %s stays ready", id, id), nil
	}
	base := p.BaseBranch
	if base == "" {
		if base, err = d.Git.CurrentBranch(repo); err != nil {
			return refuse(fmt.Sprintf("find base branch: %v", err))
		}
	}
	if len([]rune(heldLandingPrefix+base)) > maxEventRunes {
		return refuse("base branch name too long for the landing record")
	}
	if toBranch != "" {
		if r.MergeSHA != "" {
			return refuse(fmt.Sprintf("--to-branch does not land a merge task; plain anjir2 continue %s lands it on %s", id, base))
		}
		if strings.HasPrefix(toBranch, "anjir2-") {
			return refuse(fmt.Sprintf("--to-branch %s: anjir2 reserves the anjir2- branch prefix", toBranch))
		}
		if len([]rune(heldLandingPrefix+base+heldToBranchCut+toBranch)) > maxEventRunes {
			return refuse("branch name too long for the landing record")
		}
		// The landed proof names the task branch, the branch, and two full
		// commit ids; the ledger cuts lines at maxEventRunes, and the board
		// and the hand-seat review read the proof sha back from it.
		if len([]rune(landedToBranchLine(task.Branch, toBranch, shaFiller, shaFiller))) > maxEventRunes {
			return refuse("branch name too long for the landing proof line")
		}
		if err := d.Git.ValidBranchName(repo, toBranch); err != nil {
			return refuse(fmt.Sprintf("--to-branch: %v", err))
		}
	}
	recordedBase, recordedTo, mixed, hasDispatch, err := heldLandingTarget(events, ready.ID)
	if err != nil {
		t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
		return id, t.fail(ctx, d, fmt.Sprintf("the landing record of %s is malformed: %v", id, err), outside(err))
	}
	t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
	if hasDispatch && mixed {
		if toBranch != "" {
			err := errors.New(heldLandingMixed(id, recordedBase, recordedTo))
			return id, t.fail(ctx, d, err.Error(), outside(err))
		}
	} else if hasDispatch && recordedTo != toBranch {
		err := errors.New(heldBranchMismatch(id, recordedBase, recordedTo, toBranch))
		return id, t.fail(ctx, d, err.Error(), outside(err))
	}
	if hasDispatch && recordedBase != base {
		err := fmt.Errorf("the landing dispatch of %s named base %s, but the base is now %s; worktree and branch kept", id, recordedBase, base)
		return id, t.fail(ctx, d, err.Error(), outside(err))
	}
	if toBranch != "" && !hasDispatch {
		// A fresh landing: no branch of that name may hide earlier work, and
		// the new branch is only "from the current base" while the base still
		// sits at the commit the task forked from.
		exists, err := d.Git.BranchExists(repo, toBranch)
		if err != nil {
			return refuse(fmt.Sprintf("look up branch %s: %v", toBranch, err))
		}
		if exists {
			return refuse(fmt.Sprintf("branch %s already exists: pick another name or remove it; the base, the task and its worktree are untouched", toBranch))
		}
		tip, err := d.Git.Head(repo, task.Branch)
		if err != nil {
			return refuse(fmt.Sprintf("read the branch tip: %v", err))
		}
		fork, err := d.Git.MergeBase(repo, base, tip)
		if err != nil {
			return refuse(fmt.Sprintf("read the merge base: %v", err))
		}
		head, err := d.Git.Head(repo, base)
		if err != nil {
			return refuse(fmt.Sprintf("read the base head: %v", err))
		}
		if fork != head {
			return refuse(fmt.Sprintf("--to-branch lands the task's own commits from the base it forked at, and %s moved to %s since; plain anjir2 continue %s lands the squash commit on it, or close it", base, shortSHA(head), id))
		}
	}
	if clientPID > 0 && clientPID != d.pid() && d.clientAlive()(clientPID) {
		return refuse("another client took the task")
	}
	claimed, err := d.Ledger.ClaimClientPID(id, clientPID, d.pid())
	if err != nil {
		return refuse(fmt.Sprintf("claim the task: %v", err))
	}
	if !claimed {
		return refuse("another client took the task")
	}
	if !hasDispatch || (mixed && toBranch == "") {
		line := heldLandingPrefix + base
		if toBranch != "" {
			line += heldToBranchCut + toBranch
		}
		if err := t.noter(d)("dispatch", line); err != nil {
			return id, t.fail(ctx, d, err.Error(), err)
		}
	}
	t.toBranch = toBranch
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
	}
	if err := t.landStage(ctx, d); err != nil {
		return id, err
	}
	if toBranch != "" {
		return fmt.Sprintf("continue %s: landed held task to branch %s", id, toBranch), nil
	}
	return fmt.Sprintf("continue %s: landed held task onto %s", id, base), nil
}

// heldLandStage is the land stage of a held squash task. A fresh run records
// the held-ready state; a restart after the landing dispatch recovers a
// committed match before it would land again; an anjir2-written landed line
// proves the landing and only cleanup remains.
func (t *taskState) heldLandStage(ctx context.Context, d Deps) error {
	if d.landApply {
		err := fmt.Errorf("held task %s cannot end in apply mode: set mode = \"squash\" again or close it", t.id)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	note := t.noter(d)
	events, err := d.Ledger.Events(t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the events: %v", err), outside(err))
	}
	ready, readyOK := newestHeldReadyEvent(events)
	if !readyOK {
		if !heldLandingEvidence(events) {
			return t.readyStage(ctx, d, true)
		}
		err := fmt.Errorf("task %s has no held-ready event; close it", t.id)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if _, landed := heldLandedEvent(events); landed {
		return t.finishLanded(ctx, d)
	}
	recordedBase, recordedTo, mixed, hasDispatch, err := heldLandingTarget(events, ready.ID)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("the landing record of %s is malformed: %v", t.id, err), outside(err))
	}
	if !hasDispatch {
		return t.readyStage(ctx, d, true)
	}
	if mixed {
		if t.toBranch != "" {
			err := errors.New(heldLandingMixed(t.id, recordedBase, recordedTo))
			return t.fail(ctx, d, err.Error(), outside(err))
		}
		if err := t.noter(d)("dispatch", heldLandingPrefix+recordedBase); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
	} else if recordedTo != t.toBranch {
		err := errors.New(heldBranchMismatch(t.id, recordedBase, recordedTo, t.toBranch))
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if recordedBase != t.base {
		err := fmt.Errorf("the landing dispatch of %s named base %s, but the base is now %s; worktree and branch kept", t.id, recordedBase, t.base)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if t.toBranch != "" {
		return t.heldToBranchCommit(ctx, d, note)
	}
	return t.heldLandedCommit(ctx, d, note)
}

// heldLandedCommit checks the verified checkpoint against the branch tip and
// asks the helper whether base already holds the matching squash commit. A
// found commit is recorded as the landed event and only cleanup remains; an
// absent one goes through the ordinary land. Any uncertainty stops outside.
func (t *taskState) heldLandedCommit(ctx context.Context, d Deps, note func(kind, line string) error) error {
	verified, ok, err := lastCheckpoint(d.Ledger, t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the verified sha: %v", err), outside(err))
	}
	verifiedSHA := verified.SHA
	emptyVerified := !ok || verifiedSHA == ""
	if emptyVerified {
		verifiedSHA, err = d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
	} else {
		tip, err := d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
		if tip != verifiedSHA {
			err := fmt.Errorf("land refused: branch tip %s differs from the verified sha %s", tip, verifiedSHA)
			return t.fail(ctx, d, err.Error(), outside(err))
		}
	}
	if _, err := d.Git.Head(t.repo, t.base); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the base head: %v", err), outside(err))
	}
	fork, err := d.Git.MergeBase(t.repo, t.base, verifiedSHA)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the merge base: %v", err), outside(err))
	}
	message := fmt.Sprintf("%s (%s)", t.req.Title, t.id)
	found, ok, err := d.Git.LandedCommit(t.repo, t.base, fork, verifiedSHA, message)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("find landed commit: %v", err), outside(err))
	}
	if ok {
		if err := note("merge", fmt.Sprintf("landed %s into %s as %s; verified %s", t.branch, t.base, found, verifiedSHA)); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		return t.finishLanded(ctx, d)
	}
	if err := t.land(ctx, d, note); err != nil {
		return err
	}
	return t.finishLanded(ctx, d)
}

// shaFiller stands in for a full commit id in the line-length bounds: a land
// proof always writes two 40-hex ids, so a name that fits with the filler
// cannot overflow once the ids are real.
const shaFiller = "0123456789abcdef0123456789abcdef01234567"

// landedToBranchLine is the merge event that proves a branch landing.
func landedToBranchLine(branch, toBranch, landedSHA, verifiedSHA string) string {
	return fmt.Sprintf("landed %s onto branch %s as %s; verified %s", branch, toBranch, landedSHA, verifiedSHA)
}

// heldToBranchCommit lands the task's own commits onto a new branch and
// proves it with a landed event. A branch already at the verified tip proves
// an earlier run's landing; any other tip stops outside untouched.
func (t *taskState) heldToBranchCommit(ctx context.Context, d Deps, note func(kind, line string) error) error {
	verified, ok, err := lastCheckpoint(d.Ledger, t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the verified sha: %v", err), outside(err))
	}
	verifiedSHA := verified.SHA
	if !ok || verifiedSHA == "" {
		verifiedSHA, err = d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
	} else {
		tip, err := d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
		if tip != verifiedSHA {
			err := fmt.Errorf("land refused: branch tip %s differs from the verified sha %s", tip, verifiedSHA)
			return t.fail(ctx, d, err.Error(), outside(err))
		}
	}
	exists, err := d.Git.BranchExists(t.repo, t.toBranch)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("look up branch %s: %v", t.toBranch, err), outside(err))
	}
	if exists {
		// Only this task's own dispatch reaches this point with the branch
		// already there, so it is this landing's leftover: it proves the
		// landing exactly when it still holds the verified tip.
		sha, err := d.Git.Head(t.repo, t.toBranch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch %s: %v", t.toBranch, err), outside(err))
		}
		if sha != verifiedSHA {
			err := fmt.Errorf("branch %s is at %s, not the verified sha %s: nothing was moved; remove the branch and run anjir2 continue %s --to-branch %s again, or close it", t.toBranch, sha, verifiedSHA, t.id, t.toBranch)
			return t.fail(ctx, d, err.Error(), outside(err))
		}
		if err := note("merge", fmt.Sprintf("landed %s onto branch %s as %s; verified %s", t.branch, t.toBranch, sha, verifiedSHA)); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		return t.finishLanded(ctx, d)
	}
	fork, err := d.Git.MergeBase(t.repo, t.base, verifiedSHA)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the merge base: %v", err), outside(err))
	}
	head, err := d.Git.Head(t.repo, t.base)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the base head: %v", err), outside(err))
	}
	if fork != head {
		err := fmt.Errorf("the base %s moved to %s after the landing dispatch, past the commit the task forked at: nothing was written, run anjir2 close %s, or re-run the ticket with anjir2 run \"...\" --supersedes %s", t.base, shortSHA(head), t.id, t.id)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if fork == verifiedSHA {
		err := fmt.Errorf("land refused: branch %s holds no commit past %s: nothing to land onto a new branch; run anjir2 close %s, or re-run the ticket with anjir2 run \"...\" --supersedes %s", t.branch, t.base, t.id, t.id)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	// The fresh path bounded this line before its dispatch; the bound holds
	// again here because branch and name are unchanged since.
	if len([]rune(landedToBranchLine(t.branch, t.toBranch, verifiedSHA, verifiedSHA))) > maxEventRunes {
		err := fmt.Errorf("the landing proof of %s does not fit the ledger's line bound: close it, or re-run the task with a shorter branch name", t.id)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if err := d.Git.CreateBranch(t.repo, t.toBranch, verifiedSHA); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("create branch %s: %v", t.toBranch, err), outside(err))
	}
	if err := note("merge", landedToBranchLine(t.branch, t.toBranch, verifiedSHA, verifiedSHA)); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	return t.finishLanded(ctx, d)
}
