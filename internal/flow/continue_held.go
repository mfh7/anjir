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

// heldLandingBase returns the base of the newest landing dispatch newer than
// readyID, whether one exists, and an error when its line names none.
func heldLandingBase(events []ledger.Event, readyID int64) (string, bool, error) {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.ID <= readyID {
			break
		}
		if e.Kind != "dispatch" || !strings.HasPrefix(e.Line, heldLandingPrefix) {
			continue
		}
		base := strings.TrimPrefix(e.Line, heldLandingPrefix)
		if base == "" || strings.ContainsAny(base, " \t\r\n") {
			return "", true, errHeldLandingBase
		}
		return base, true, nil
	}
	return "", false, nil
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
	recordedBase, hasDispatch, err := heldLandingBase(events, ready.ID)
	if err != nil {
		t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
		return id, t.fail(ctx, d, fmt.Sprintf("the landing record of %s is malformed: %v", id, err), outside(err))
	}
	t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
	if hasDispatch && recordedBase != base {
		err := fmt.Errorf("the landing dispatch of %s named base %s, but the base is now %s; worktree and branch kept", id, recordedBase, base)
		return id, t.fail(ctx, d, err.Error(), outside(err))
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
	if !hasDispatch {
		if err := t.noter(d)("dispatch", heldLandingPrefix+base); err != nil {
			return id, t.fail(ctx, d, err.Error(), err)
		}
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
	}
	if err := t.landStage(ctx, d); err != nil {
		return id, err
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
	recordedBase, hasDispatch, err := heldLandingBase(events, ready.ID)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("the landing record of %s is malformed: %v", t.id, err), outside(err))
	}
	if !hasDispatch {
		return t.readyStage(ctx, d, true)
	}
	if recordedBase != t.base {
		err := fmt.Errorf("the landing dispatch of %s named base %s, but the base is now %s; worktree and branch kept", t.id, recordedBase, t.base)
		return t.fail(ctx, d, err.Error(), outside(err))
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
