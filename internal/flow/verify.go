package flow

import (
	"context"
	"errors"
	"fmt"
)

// verifyFix is the verification of a fix: after the blocking review, its one
// fix, and a passing gate, the same reviewer checks once, in a new pane, that
// each blocking finding is really fixed and that the fix broke nothing else. It
// may run on another lane of the same model (verifyLanes), never on another
// model. Its verdict is final: OK lets the task land, a blocking verdict stops
// it. A failure of the round is final as well, as in the review. Nothing
// follows the verification: no fix and no further review.
func (d Deps) verifyFix(ctx context.Context, s reviewStep, findings string) error {
	prompt := verifyPromptWithRules(s.req.ReviewerProfile, s.req.ReviewerTextRule, s.req.ReviewerUserRules, s.req.Prompt, d.agentPrompt(s.id, s.dir), s.base, s.req.Scope, d.reviewDiffstat(s.dir, s.base, s.kinds), findings)
	prompt = outsideTestsPrompt(prompt, d.outsideTests(s.dir, s.base, s.req.Scope, s.req.Reserved, s.testGlobs))
	decisions, err := d.reviewDecisions(s.id)
	if err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	prompt += decisions
	round := reviewRound{prompt: prompt, label: "verification reviewer", stage: "verification", verdictPrefix: "verify: "}
	round.fallback, err = d.verifyLanes(ctx, &s)
	if err != nil {
		reason := fmt.Sprintf("read the lanes of the verification: %v", err)
		return d.stopReview(ctx, s, seat{}, reason, reason, outside(err))
	}
	run := func(s reviewStep) (verdict, error) { return d.reviewer(ctx, s, round) }
	var v verdict
	if round.fallback {
		v, err = d.reviewLanes(ctx, &s, run, "verification")
	} else {
		v, err = run(s)
	}
	if err != nil {
		return err
	}
	if !v.ok {
		reason := "verification: " + v.line
		return d.stopReview(ctx, s, seat{}, reason, reason, errors.New(reason))
	}
	reportID, err := d.Ledger.LastEventID(s.id)
	if err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "verified", ReportID: reportID, Harness: s.req.Reviewer.Harness, Model: s.req.Reviewer.Model, Effort: s.req.Reviewer.Effort}); err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	return nil
}

// awaitFix waits for the report of a fix run, ends the run when the flow
// consumes the report, records the report and returns its event id. A writer its
// provider stops may move (waitFix) and gets prompt again; s then names its lane
// and pane.
func (d Deps) awaitFix(ctx context.Context, s *reviewStep, runID int64, prompt string) (int64, error) {
	rep, runID, err := d.waitFix(ctx, s.task, watched{id: s.id, pane: s.workerPane, harness: s.req.Harness, dir: s.dir, seat: d.roles().Writer, note: s.note, activity: d.Activity, apiError: d.APIError}, runID, prompt)
	if alreadyStopped(err) {
		return 0, err
	}
	if s.task != nil {
		s.task.syncWriter(s)
	}
	if err != nil {
		return 0, reportCause(fmt.Errorf("%s: %w", reportFailure(ctx, d.workerTimeout(), err), err))
	}
	if err := s.runs.end(runID, "done", ""); err != nil {
		return 0, outside(fmt.Errorf("end the fix run: %w", err))
	}
	if err := s.note("report", rep); err != nil {
		return 0, err
	}
	reportID, err := d.Ledger.LastEventID(s.id)
	if err != nil {
		return 0, outside(fmt.Errorf("read the fix report id: %w", err))
	}
	return reportID, nil
}

// fixDone commits a fix, runs the tests and the scope gate, and writes the
// "fixed" checkpoint when the gate passed; testWhen and scopeWhen name it.
func (d Deps) fixDone(ctx context.Context, s reviewStep, testCmd string, reportID int64, testWhen, scopeWhen string) error {
	if err := d.guardCheckout(ctx, s.id, s.repo, s.dir); err != nil {
		return outside(err)
	}
	if err := d.commitWork(s.dir, s.id, s.req.mergeIdentity()); err != nil {
		return outside(err)
	}
	g, err := d.verify(ctx, s.dir, s.base, testCmd, s.req.ExtraTestCmd, s.required, s.req.Scope, s.req.Reserved, s.req.mergeIdentity())
	if err != nil {
		return outside(err)
	}
	g = g.forTier(s.req.tier(), d.modifiedFiles(s.dir, s.base), s.testGlobs)
	if err := noteGate(g, d.ReportDir, s.id, s.note); err != nil {
		return err
	}
	if err := finalGateErr(testWhen, scopeWhen, g); err != nil {
		return err
	}
	if err := s.note("test", "pass: "+testCmd); err != nil {
		return err
	}
	// The fix finished and its gate passed: one checkpoint follows the gate.
	cp := checkpoint{Stage: "fixed", ReportID: reportID, Harness: s.req.Harness, Model: s.req.Model, Effort: s.req.Effort}
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, cp); err != nil {
		return outside(err)
	}
	return nil
}

// stopFix is the failure exit of a fix round: it refreshes the checkpoint on
// the stop, then stops the review step. A task a move stopped stays as it is.
func (d Deps) stopFix(ctx context.Context, s reviewStep, err error) error {
	if alreadyStopped(err) {
		return err
	}
	err = d.refreshOnStop(s.id, err)
	reason := stopReason(err)
	return d.stopReview(ctx, s, seat{}, reason, runReasonOf(reason, err), err)
}
