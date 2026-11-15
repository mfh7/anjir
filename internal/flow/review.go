package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
)

// TierReviewed is the reviewed tier: the one-shot steps, then one read-only
// review by a different model, one fix by the worker, and no second review.
const TierReviewed = "reviewed"

// TierSpec is the spec tier: the spec phase writes a plan, then its tickets run
// one after the other, each as a task of its own.
const TierSpec = "spec"

// Lane is one seat's harness, model and effort: the same type as a roster
// lane in the project config. Request.Reviewer is the reviewer's lane; it is
// used only by the reviewed tier.
type Lane = config.Lane

// tier is the request's tier, one-shot when it names none.
func (r Request) tier() string {
	if r.Tier == "" {
		return TierOneShot
	}
	return r.Tier
}

// tierLine is the tier event line: the request's reason, or the default
// reason when the request gives none.
func (r Request) tierLine() string {
	if r.TierReason == "" {
		return tierReason
	}
	return r.TierReason
}

// validateTier rejects a tier flow does not run, and for the reviewed tier a
// reviewer that is missing, unknown, or the same harness and model as the
// worker. A spec ticket cannot nest, so the spec tier itself is the only level
// that takes it; the plan refuses a ticket that asks for spec. It runs before
// any side effect.
func (d Deps) validateTier(r Request) error {
	switch r.tier() {
	case TierOneShot, TierSpec:
		return nil
	case TierReviewed:
	default:
		return fmt.Errorf("flow: unknown tier %q", r.Tier)
	}
	rv := r.Reviewer
	if rv.Harness == "" {
		return errors.New("flow: reviewed tier needs a reviewer lane")
	}
	if _, ok := d.Harnesses[rv.Harness]; !ok {
		return fmt.Errorf("flow: unknown reviewer harness %q", rv.Harness)
	}
	if rv.Harness == r.Harness && rv.Model == r.Model {
		return fmt.Errorf("flow: reviewer %s must differ from worker %s",
			laneName(rv.Harness, rv.Model), laneName(r.Harness, r.Model))
	}
	return nil
}

// laneName is "harness/model", or just the harness when no model is set.
func laneName(harness, model string) string {
	if model == "" {
		return harness
	}
	return harness + "/" + model
}

// seat is one run and the pane it runs in; zero values mean none is open.
type seat struct {
	run  int64
	pane string
}

// reviewStep is what the review needs from Run: the task, its worktree and
// base branch, the request, the worker's seat, and the event recorder.
type reviewStep struct {
	id     string
	repo   string
	dir    string
	base   string
	branch string
	req    Request
	// workerPane is the writer's pane: the fix round prompts it. The writer's
	// run is already closed, so the review only needs the pane.
	workerPane string
	note       func(kind, line string) error
	// runs is the book of the task's open runs: the reviewer and the
	// verification each open their own, and the review fix opens a new
	// code-writer run.
	runs *runBook
	// required is the project's required-tests command and pass line plus the
	// names the ticket requires; the review fix re-gates with it.
	required requiredCheck
}

// verdict is the reviewer's parsed final line. text is the reviewer's whole
// message, which is the findings sent to the worker on a blocking verdict.
type verdict struct {
	ok   bool
	line string
	text string
}

// reviewRound is one reviewer launch: its prompt, the label of its dispatch
// event, and the prefix of its verdict event ("verify: " for the verification).
type reviewRound struct {
	prompt        string
	label         string
	verdictPrefix string
}

// reviewed is the reviewed tier after the gate: one review, and on a blocking
// verdict one fix and one verification of the fix by the same reviewer lane.
// Every failure is final: it stops the task through stopReview, as the review
// does, and the returned error is returned as is.
func (d Deps) reviewed(ctx context.Context, s reviewStep, testCmd string) error {
	v, err := d.review(ctx, s)
	if err != nil {
		return err
	}
	reportID, err := d.Ledger.LastEventID(s.id)
	if err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "reviewed", ReportID: reportID, Harness: s.req.Reviewer.Harness, Model: s.req.Reviewer.Model, Effort: s.req.Reviewer.Effort}); err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	if v.ok {
		return nil
	}
	if err := d.reviewFix(ctx, s, s.workerPane, testCmd, v.text); err != nil {
		reason := stopReason(err)
		return d.stopReview(ctx, s, seat{}, reason, runReasonOf(reason, err), err)
	}
	return d.verifyFix(ctx, s, v.text)
}

// review runs the first review: the reviewer's prompt on the worktree branch.
func (d Deps) review(ctx context.Context, s reviewStep) (verdict, error) {
	prompt := reviewerPromptWithRules(s.req.ReviewerProfile, s.req.ReviewerTextRule, s.req.ReviewerUserRules, s.req.Prompt, d.agentPrompt(s.id, s.dir), s.base, s.req.Scope, d.reviewDiffstat(s.dir, s.base))
	return d.reviewer(ctx, s, reviewRound{prompt: prompt, label: "reviewer"})
}

// reviewer launches the reviewer of round in a new pane on the worktree, waits
// for its report, and parses the verdict. It returns a verdict only when the
// reviewer answered with a well-formed VERDICT line. Every failure leaves
// through stopReview, which closes the reviewer pane and ends both runs; the
// returned error is then final and Run must return it as is. The reviewer pane
// and run are closed and ended before a verdict is returned.
func (d Deps) reviewer(ctx context.Context, s reviewStep, round reviewRound) (verdict, error) {
	var rev seat
	stop := func(reason string, cause error) (verdict, error) {
		return verdict{}, d.stopReview(ctx, s, rev, reason, runReasonOf(reason, cause), cause)
	}
	if err := d.Ledger.SetStatus(s.id, "review"); err != nil {
		return stop(fmt.Sprintf("set status review: %v", err), outside(err))
	}
	d.discardReports(ctx, s.id, d.roles().Reviewer)

	lane := s.req.Reviewer
	argv, err := harness.Build(d.Harnesses[lane.Harness], harness.Opts{
		Model:  lane.Model,
		Effort: lane.Effort,
		Prompt: round.prompt,
	})
	if err != nil {
		return stop(err.Error(), err)
	}
	scratchDir, err := d.scratchStore().Create(s.repo, s.id)
	if err != nil {
		return stop(fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	argv = withScratch(argv, scratchDir)
	pane, err := d.Herdr.NewPane(ctx, s.dir)
	if err != nil {
		return stop(fmt.Sprintf("open reviewer pane: %v", err), outside(err))
	}
	rev.pane = pane
	if err := d.labelPane(ctx, pane, paneLabel(s.id, d.reviewerSeat(s.req)), s.note); err != nil {
		return stop(err.Error(), outside(err))
	}
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return stop(fmt.Sprintf("start reviewer: %v", err), outside(err))
	}
	rev.run, err = s.runs.start(s.id, d.reviewerSeat(s.req), lane.Harness, lane.Model, pane, s.req.ReviewerActor)
	if err != nil {
		return stop(fmt.Sprintf("start reviewer run: %v", err), outside(err))
	}
	if err := s.note("dispatch", reviewerDispatchLine(round.label, lane, pane)); err != nil {
		return stop(err.Error(), err)
	}

	// Same start confirmation as the worker: one relaunch, then the task
	// stops as agent-not-started.
	pane, exit := d.confirmStart(ctx, s.dir, argv, pane, paneLabel(s.id, d.reviewerSeat(s.req)), s.note)
	rev.pane = pane
	if exit != nil {
		run := exit.runReason
		if run == "" {
			run = exit.reason
		}
		return verdict{}, d.stopReview(ctx, s, rev, exit.reason, run, exit.cause)
	}

	// The reviewer's own activity, never the writer's: the worktree's session
	// files belong to the writer, and the reviewer works in a temporary copy.
	text, err := d.waitReport(ctx, watched{id: s.id, pane: pane, harness: lane.Harness, dir: s.dir, seat: d.roles().Reviewer, note: s.note, activity: d.ReviewerActivity})
	if err != nil {
		return stop(reportFailure(ctx, d.workerTimeout(), err), reportCause(err))
	}
	v, ok := parseVerdict(text)
	if !ok {
		return stop("reviewer report has no valid VERDICT line", errors.New("reviewer report has no valid VERDICT line"))
	}
	// The reviewer is read-only by prompt only, so check it. Whatever it left in
	// the worktree would be committed by the fix round and landed.
	clean, cerr := d.Git.Clean(s.dir)
	if cerr != nil {
		return stop(fmt.Sprintf("check the worktree after the review: %v", cerr), outside(cerr))
	}
	if !clean {
		err := errors.New(d.changedAfterReport(s.dir))
		return stop(err.Error(), err)
	}
	if err := s.note("verdict", round.verdictPrefix+v.line); err != nil {
		return stop(err.Error(), err)
	}
	// The verdict answers the reviewer's run: it ends here, when the flow has
	// consumed it, whatever happens to the pane next.
	if err := s.runs.end(rev.run, "done", ""); err != nil {
		return stop(fmt.Sprintf("end reviewer run: %v", err), outside(err))
	}
	// With KeepPanes the reviewer pane stays open with its session in it.
	if !d.KeepPanes {
		if err := d.Herdr.ClosePane(ctx, pane); err != nil {
			return stop(fmt.Sprintf("close reviewer pane: %v", err), outside(err))
		}
		rev.pane = ""
	}
	return v, nil
}

// changedAfterReport is the stop reason when the worktree is not clean after
// the review. It names the dirty paths, up to checkoutNamedFiles of them, and
// not who wrote them: the writer's pane may still be open, and a writer that
// waits on its own background command can write while the reviewer works.
func (d Deps) changedAfterReport(dir string) string {
	const rest = "; the flow cannot tell the writer from the reviewer, and a review must be read-only"
	files, err := d.Git.DirtyFiles(dir)
	if err != nil {
		return "the worktree changed after the report" + rest + " (listing the paths failed: " + err.Error() + ")"
	}
	if len(files) == 0 {
		return "the worktree changed after the report (no path listed)" + rest
	}
	named := files
	more := ""
	if len(named) > checkoutNamedFiles {
		more = fmt.Sprintf(", and %d more", len(named)-checkoutNamedFiles)
		named = named[:checkoutNamedFiles]
	}
	return "the worktree changed after the report (" + strings.Join(named, ", ") + more + ")" + rest
}

// stopReview is the failure exit of the review step. It finalizes the
// reviewer seat through the single finalizer, which escalates, stops the task,
// keeps the worktree and closes the reviewer pane; then it ends the worker run
// and closes the worker pane, which the review step does not own. Every error
// is joined, and the cause is kept.
func (d Deps) stopReview(ctx context.Context, s reviewStep, rev seat, reason, runReason string, cause error) error {
	err := d.finalize(ctx, s.repo, s.id, s.runs, s.dir, rev.pane, reason, runReason, cause)
	ctx = context.WithoutCancel(ctx)
	if s.workerPane != "" && !d.KeepPanes { // KeepPanes leaves it for anjir2 clean
		if e := d.Herdr.ClosePane(ctx, s.workerPane); e != nil {
			err = errors.Join(err, outside(fmt.Errorf("close worker pane: %w", e)))
		}
	}
	return err
}

// reviewFix is the one fix round for a blocking review: it drops stale
// reports, sends the reviewer's message to the worker pane with the report
// instruction, waits for the new report, commits, and runs the tests and the
// scope check. Any failure is returned for the caller's finalizer; a failing
// test or an out-of-scope file is not retried and no second review follows.
func (d Deps) reviewFix(ctx context.Context, s reviewStep, pane, testCmd, findings string) error {
	d.discardReports(ctx, s.id, d.roles().Writer)
	// The fix is a NEW code-writer run on the writer's pane: the writer's first
	// run ended with its report, and the watchdog must see the fix as work in
	// progress, not as a finished writer.
	runID, err := s.runs.start(s.id, d.writerSeat(s.req), s.req.Harness, s.req.Model, pane, s.req.WriterActor)
	if err != nil {
		return outside(fmt.Errorf("start the fix run: %w", err))
	}
	// The round is used from here on, even if the fix stops midway.
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "fixed", Harness: s.req.Harness, Model: s.req.Model, Effort: s.req.Effort, FixUsed: true}); err != nil {
		return outside(err)
	}
	if err := d.Herdr.Prompt(ctx, pane, reviewFixPromptWithRules(s.req.WriterUserRules, d.agentPrompt(s.id, s.dir), findings)); err != nil {
		return outside(fmt.Errorf("review fix prompt failed: %w", err))
	}
	if err := s.note("dispatch", "fix: re-prompted the worker with the review findings"); err != nil {
		return err
	}
	rep, err := d.waitReport(ctx, watched{id: s.id, pane: pane, harness: s.req.Harness, dir: s.dir, seat: d.roles().Writer, note: s.note, activity: d.Activity, apiError: d.APIError})
	if err != nil {
		return reportCause(fmt.Errorf("%s: %w", reportFailure(ctx, d.workerTimeout(), err), err))
	}
	// The fix report answers the fix run: it ends here, before the tests and
	// the verification that follow it.
	if err := s.runs.end(runID, "done", ""); err != nil {
		return outside(fmt.Errorf("end the fix run: %w", err))
	}
	if err := s.note("report", rep); err != nil {
		return err
	}
	reportID, err := d.Ledger.LastEventID(s.id)
	if err != nil {
		return outside(fmt.Errorf("read the fix report id: %w", err))
	}
	if err := d.guardCheckout(ctx, s.repo, s.dir); err != nil {
		return outside(err)
	}
	if err := d.commitWork(s.dir, s.id); err != nil {
		return outside(err)
	}
	g, err := d.verify(ctx, s.dir, s.base, testCmd, s.req.ExtraTestCmd, s.required, s.req.Scope, s.req.Reserved)
	if err != nil {
		return outside(err)
	}
	if err := noteGate(g, d.ReportDir, s.id, s.note); err != nil {
		return err
	}
	if err := finalGateErr("test failed after the review fix", "out of scope after the review fix", g); err != nil {
		return err
	}
	if err := s.note("test", "pass: "+testCmd); err != nil {
		return err
	}
	return d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "fixed", ReportID: reportID, Harness: s.req.Harness, Model: s.req.Model, Effort: s.req.Effort, FixUsed: true})
}

// reviewerDispatchLine is the dispatch event line for a reviewer round: label
// is "reviewer" or "verification reviewer".
func reviewerDispatchLine(label string, l Lane, pane string) string {
	return fmt.Sprintf("%s %s pane %s", label, laneName(l.Harness, l.Model), pane)
}

// parseVerdict reads the last line of text that starts with VERDICT:. Only
// "VERDICT: OK" and "VERDICT: blocking: <reason>" with a non-empty reason are
// verdicts; the prefix is case-sensitive, so a lower-case verdict is not one.
// Anything else returns false, and the caller never treats it as OK.
func parseVerdict(text string) (verdict, bool) {
	var line string
	for l := range strings.SplitSeq(text, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "VERDICT:") {
			line = t
		}
	}
	if line == "" {
		return verdict{}, false
	}
	body := strings.TrimSpace(strings.TrimPrefix(line, "VERDICT:"))
	if body == "OK" {
		return verdict{ok: true, line: line, text: text}, true
	}
	if reason, ok := strings.CutPrefix(body, "blocking:"); ok && strings.TrimSpace(reason) != "" {
		return verdict{line: line, text: text}, true
	}
	return verdict{}, false
}
