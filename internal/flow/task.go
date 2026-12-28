package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// taskState is one task from its creation to its end: what the finalizer and
// the tail after the writer's report need. Run builds it as it creates the
// worktree and the pane; Resume builds it from the ledger and the stored
// request. Both leave through fail and continue through finish, so the steps
// after the writer's report are written once.
type taskState struct {
	id     string
	repo   string
	base   string
	branch string
	// dir is the worktree; empty once it no longer exists.
	dir string
	// toBranch is the branch a held landing created instead of the base, or
	// the existing branch an --onto-branch landing joins its commits to;
	// empty means the ordinary landing onto the base.
	toBranch string
	// onto marks an --onto-branch landing: its target branch exists before
	// the landing and is joined, never created; a plain to-branch landing's
	// existing target of another tip is its own leftover only.
	onto bool
	// pane is the pane the task continues on; empty once it is closed.
	pane string
	// run is the open writer run: the writer's first run, or, on a resume, the
	// run the writer still fills.
	run  int64
	req  Request
	p    config.Project
	runs *runBook
	// split is the split review the cap pick chose; nil means a single read of
	// the whole diff.
	split *reviewSplit
	// writerHome is the Claude home the writer's pane was launched with,
	// resolved once at its start (runClaudeHome). The review fix opens a new
	// code-writer run on that same pane and records this carried value, so a
	// record never re-resolves to a home the running pane does not use.
	writerHome string

	// session is the id the writer's session was launched with, empty when its
	// harness takes none. A fix in the same pane works in the same session.
	session string
}

// noter returns the event recorder of the task.
func (t *taskState) noter(d Deps) func(kind, line string) error {
	return func(kind, line string) error {
		if err := d.Ledger.AddEvent(t.id, kind, line); err != nil {
			return outside(fmt.Errorf("record %s event: %w", kind, err))
		}
		return nil
	}
}

// fail is the failure exit of the task: finalize escalates, stops the task,
// ends every open run, closes the pane and keeps the worktree, all over the
// state as it is now.
func (t *taskState) fail(ctx context.Context, d Deps, reason string, cause error) error {
	return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, reason, runReasonOf(reason, cause), cause)
}

// finish waits for the writer's report and drives the rest of the task: the
// commit, the checkout guard, the test and scope gate, the review of the
// reviewed tier, the diffstat, the land and the cleanup. It returns the task
// ID, also on handled failures.
func (t *taskState) finish(ctx context.Context, d Deps) (string, error) {
	if err := t.writerReport(ctx, d); err != nil {
		return t.id, err
	}
	if err := t.gateStage(ctx, d); err != nil {
		return t.id, err
	}
	if err := t.sizeCheck(ctx, d); err != nil {
		return t.id, err
	}
	if t.req.tier() == TierReviewed {
		if err := t.reviewStage(ctx, d); err != nil {
			return t.id, err
		}
	}
	if err := t.landStage(ctx, d); err != nil {
		return t.id, err
	}
	return t.id, nil
}

// writerReport waits for the writer's report, commits the work, writes the
// "written" checkpoint and guards the main checkout.
func (t *taskState) writerReport(ctx context.Context, d Deps) error {
	note := t.noter(d)
	for {
		events, err := d.Ledger.Events(t.id)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the events: %v", err), outside(err))
		}
		w := watched{id: t.id, pane: t.pane, harness: t.req.Harness, dir: t.dir, seat: d.roles().Writer, note: note, activity: d.Activity}
		w.apiError = d.APIError
		// Past the first writing, or after a move, the worktree holds sessions of
		// other agents.
		own := (writerMoveEvent(events) || hasCheckpointEvent(events)) && t.watchSession(d, &w)
		if !own && writerMoveEvent(events) && d.WriterAPIErrorSince != nil {
			since, err := t.writerRunStart(d)
			if err != nil {
				return t.fail(ctx, d, fmt.Sprintf("read the writer run start: %v", err), outside(err))
			}
			w.apiError = func(harness, dir string) (APIRecord, bool, error) {
				return d.WriterAPIErrorSince(t.writerHome, harness, dir, since)
			}
		}
		rep, waitErr := d.waitReport(ctx, w)
		if waitErr != nil {
			if kind, label, ok := movableStop(waitErr); ok && d.FailoverPick != nil && ctx.Err() == nil && !hasCheckpointEvent(events) && !writerMoveEvent(events) {
				moved, err := t.writerMove(ctx, d, waitErr, kind, label, func(scratchDir, note string) error {
					return t.launchWriter(ctx, d, scratchDir, note)
				})
				if err != nil {
					return err
				}
				if moved {
					continue
				}
			}
			return t.fail(ctx, d, reportFailure(ctx, d.workerTimeout(), waitErr), reportCause(waitErr))
		}
		return t.finishWriterReport(ctx, d, note, rep)
	}
}

// finishWriterReport commits the work after the writer's report, writes the
// "written" checkpoint and guards the main checkout.
func (t *taskState) finishWriterReport(ctx context.Context, d Deps, note func(kind, line string) error, rep string) error {
	// The writer's run is over when the flow consumes its report. The flow
	// moves on (tests, review, land) while the watchdog would still read a
	// running run as a writer that never reported.
	if err := t.runs.end(t.run, "done", ""); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("end the writer run: %v", err), outside(err))
	}
	if err := note("report", rep); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	reportID, err := d.Ledger.LastEventID(t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the report id: %v", err), outside(err))
	}

	if err := d.commitWork(t.dir, t.id, t.req.mergeIdentity()); err != nil {
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	if err := d.writeCheckpoint(t.id, t.dir, t.branch, checkpoint{Stage: "written", ReportID: reportID, Harness: t.req.Harness, Model: t.req.Model, Effort: t.req.Effort}); err != nil {
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	// The main checkout must not have changed underneath the run; the check
	// runs again right before the land.
	if err := d.guardCheckout(ctx, t.id, t.repo, t.dir); err != nil {
		return t.fail(ctx, d, stopReason(err), outside(err))
	}
	return nil
}

// gateStage runs the tests and the path scope gate, with their one fix round,
// and writes the "tested" checkpoint.
func (t *taskState) gateStage(ctx context.Context, d Deps) error {
	note := t.noter(d)
	w := work{task: t, id: t.id, repo: t.repo, dir: t.dir, base: t.base, branch: t.branch, pane: t.pane, harness: t.req.Harness, model: t.req.Model, effort: t.req.Effort, actor: t.req.WriterActor, seat: d.writerSeat(t.req), testCmd: t.p.TestCmd, extraTestCmd: t.req.ExtraTestCmd, required: requiredCheck{cmd: t.p.RequiredTests.Cmd, pass: t.p.RequiredTests.Pass, names: t.req.RequiredTests}, scope: t.req.Scope, reserved: t.req.Reserved, testGlobs: t.p.TestFileGlobs(), note: note, runs: t.runs, writerUserRules: t.req.WriterUserRules, tier: t.req.tier(), merge: t.req.mergeIdentity()}
	if _, err := d.gateWork(ctx, w); err != nil {
		if alreadyStopped(err) {
			return err
		}
		return t.fail(ctx, d, stopReason(err), err)
	}
	return t.testedStage(ctx, d, note)
}

// testedStage notes the passing test command and writes the "tested"
// checkpoint.
func (t *taskState) testedStage(ctx context.Context, d Deps, note func(kind, line string) error) error {
	if err := note("test", "pass: "+t.p.TestCmd); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	if err := d.writeCheckpoint(t.id, t.dir, t.branch, checkpoint{Stage: "tested", Harness: t.req.Harness, Model: t.req.Model, Effort: t.req.Effort}); err != nil {
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	return nil
}

// reviewStage runs the reviewed tier after the gate: one review, and on a
// blocking verdict one fix and its verification. The cap pick runs before the
// review step is built, so every later round of this run keeps the picked lane.
func (t *taskState) reviewStage(ctx context.Context, d Deps) error {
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
	return d.reviewedVerdict(ctx, s, t.p.TestCmd, v)
}

// keepReviewLane copies the lane a review round ended on back into the task's
// request, so a later stage and a restart read the lane that reviewed.
func (t *taskState) keepReviewLane(s reviewStep) {
	t.req.Reviewer, t.req.ReviewerActor = s.req.Reviewer, s.req.ReviewerActor
}

// reviewStepOf builds the review step of the task: its writer pane, request,
// required tests and open runs.
func (t *taskState) reviewStepOf(d Deps) reviewStep {
	return reviewStep{task: t, id: t.id, repo: t.repo, dir: t.dir, base: t.base, branch: t.branch, req: t.req, workerPane: t.pane, writerHome: t.writerHome, note: t.noter(d), runs: t.runs, caps: t.p.ModelCaps(), off: t.p.ModelOff, required: requiredCheck{cmd: t.p.RequiredTests.Cmd, pass: t.p.RequiredTests.Pass, names: t.req.RequiredTests}, testGlobs: t.p.TestFileGlobs(), split: t.split, kinds: t.p}
}

const emptyDiffReason = "empty diff: the worker changed no file"

// emptyDiffCheck stops an ordinary task whose branch holds no change against
// its base. A merge or adopt task is skipped: its landing carries the merge's
// ancestry, not only its text, and the squash style's record-only commit for
// an unchanged tree is part of that landing contract.
func (t *taskState) emptyDiffCheck(ctx context.Context, d Deps) error {
	if t.req.mergeIdentity() != (mergeIdentity{}) {
		return nil
	}
	stat, err := d.Git.DiffStat(t.repo, t.base, t.branch)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("the empty-diff read failed: %v", err), outside(err))
	}
	if strings.TrimSpace(stat) == "" {
		return t.fail(ctx, d, emptyDiffReason, nil)
	}
	return nil
}

// landStage lands the verified SHA under the land lock and cleans up: the
// worktree, the pane and the scratch folder. An apply-mode task goes ready
// before the lock instead: it ends ready with its work kept. A held task also
// ends ready, and only in squash mode. An ordinary task whose branch holds no
// change against its base stops here before it goes ready or lands.
func (t *taskState) landStage(ctx context.Context, d Deps) error {
	if t.req.Hold {
		return t.heldLandStage(ctx, d)
	}
	if d.landApply {
		if err := t.emptyDiffCheck(ctx, d); err != nil {
			return err
		}
		return t.readyStage(ctx, d, false)
	}
	if err := t.emptyDiffCheck(ctx, d); err != nil {
		return err
	}
	if err := t.land(ctx, d, t.noter(d)); err != nil {
		return err
	}
	return t.finishLanded(ctx, d)
}

// finishLanded removes the worktree and its named branch, closes the pane when
// it may be closed, ends the task done and removes the scratch folder. It
// plans by its marks before the worktree goes, stops the targets after the
// pane close, looks again and records the result as one watchdog line; that
// never fails the end. The branch cleanup runs even when the worktree
// directory is already gone, so a branch left by a crash is removed too.
func (t *taskState) finishLanded(ctx context.Context, d Deps) error {
	pane := t.pane
	if d.KeepPanes {
		pane = ""
	}
	p := d.planEnd(ctx, t.repo, t.id, t.dir, pane)
	var cleanup error
	if t.dir != "" || t.branch != "" {
		if err := d.Git.RemoveWorktree(t.repo, t.dir, t.branch); err != nil {
			cleanup = errors.Join(cleanup, outside(fmt.Errorf("remove worktree: %w", err)))
		} else {
			t.dir = "" // gone; finalize must not claim it is kept
		}
	}
	// With KeepPanes the pane stays open with the finished sessions in it;
	// anjir2 clean closes it.
	if t.pane != "" && !d.KeepPanes {
		if err := d.Herdr.ClosePane(ctx, t.pane); err != nil {
			cleanup = errors.Join(cleanup, outside(fmt.Errorf("close pane: %w", err)))
			// The close failed, so finalize plans the open pane by itself; here
			// the first plan's marks are kept, since t.dir is already gone.
			p.targets, p.planErr = PlanReap(context.WithoutCancel(ctx), d.Reap, "", p.marks)
		} else {
			t.pane = ""
		}
	}
	_ = d.reapEnd(ctx, t.id, p)
	if err := d.Ledger.SetStatus(t.id, "done"); err != nil {
		cleanup = errors.Join(cleanup, outside(fmt.Errorf("set status done: %w", err)))
	}
	if cleanup != nil {
		return t.fail(ctx, d, fmt.Sprintf("cleanup after landing failed: %v", cleanup), cleanup)
	}
	d.removeScratch(t.repo, t.id)
	return nil
}
