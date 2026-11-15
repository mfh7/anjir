package flow

import (
	"context"
	"errors"
)

// verifyFix is the verification of a fix: after the blocking review, its one
// fix, and a passing gate, the same reviewer lane checks once, in a new pane,
// that each blocking finding is really fixed and that the fix broke nothing
// else. Its verdict is final: OK lets the task land, a blocking verdict stops
// it. A failure of the round is final as well, as in the review. Nothing
// follows the verification: no fix and no further review.
func (d Deps) verifyFix(ctx context.Context, s reviewStep, findings string) error {
	prompt := verifyPromptWithRules(s.req.ReviewerProfile, s.req.ReviewerTextRule, s.req.ReviewerUserRules, s.req.Prompt, d.agentPrompt(s.id, s.dir), s.base, s.req.Scope, d.reviewDiffstat(s.dir, s.base), findings)
	v, err := d.reviewer(ctx, s, reviewRound{prompt: prompt, label: "verification reviewer", verdictPrefix: "verify: "})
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
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "verified", ReportID: reportID, Harness: s.req.Reviewer.Harness, Model: s.req.Reviewer.Model, Effort: s.req.Reviewer.Effort, FixUsed: true}); err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	return nil
}
