package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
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
	// task moves the writer of the fix round when its provider stops it; nil
	// means no move.
	task   *taskState
	id     string
	repo   string
	dir    string
	base   string
	branch string
	// req is the request as the round reads it: the brief round overwrites the
	// reviewer lane and seat with its own.
	req Request
	// homeSeat is the seat whose Claude profile the round's reviewer pane runs
	// with. Empty means the seat that reviews the request (d.reviewerSeat); the
	// brief round names the run's reviewer seat here, then overwrites
	// req.ReviewerSeat with briefSeat.
	homeSeat string
	// workerPane is the writer's pane: the fix round prompts it. The writer's
	// run is already closed, so the review only needs the pane.
	workerPane string
	// writerHome is the Claude home the writer's pane was launched with,
	// carried from the task state: the review fix records it beside its new
	// writer run (WATCHHOME).
	writerHome string
	note       func(kind, line string) error
	// runs is the book of the task's open runs: the reviewer and the
	// verification each open their own, and the review fix opens a new
	// code-writer run.
	runs *runBook
	// caps are the project's changed-line caps by model; a lane switch reads them.
	caps map[string]int
	// off reports a model's not_during window at now; nil means no window.
	off func(model string, now time.Time) (window string, ok bool)
	// required is the project's required-tests command and pass line plus the
	// names the ticket requires; the review fix re-gates with it.
	required requiredCheck
	// testGlobs are the project's [files] tests globs for the review round.
	// The brief round leaves them nil and never reaches forTier or outsideTests.
	testGlobs []string
	// kinds decides which changed paths are source and which are tests for
	// the diffstat; the brief round leaves it nil and prints no diffstat.
	kinds gitx.FileKinds
	// split is the split review the cap pick chose: its two parts and the
	// larger one's changed lines; nil means a single read of the whole diff.
	split *reviewSplit
	// readOnly is the state the round started from, shared by the lanes of one
	// reviewLanes round; nil means each reviewer call reads its own.
	readOnly *readOnlyBase
	// noteNamed writes the lane event of a lane the command line named, started
	// inside its stored provider block; reviewLanes sets it for a round. Only a
	// round that calls reviewer without reviewLanes leaves it nil.
	noteNamed func() error
}

// verdict is the reviewer's parsed final line. text is the reviewer's whole
// message, which is the findings sent to the worker on a blocking verdict.
type verdict struct {
	ok   bool
	line string
	text string
}

// reviewRound is one reviewer launch: its prompt, the label of its dispatch
// event, the stage the round judges for StageQuota, and the prefix of its
// verdict event ("verify: " for the verification).
type reviewRound struct {
	prompt        string
	label         string
	stage         string
	verdictPrefix string
	// verdictKind is the event kind of the round's VERDICT line; "" means
	// "verdict", as every round but a split part writes it.
	verdictKind string
	// fallback lets a provider block end the run and move the round to the next
	// reviewer lane; the code review and the brief round set it, the
	// verification only when another lane runs the same model.
	fallback bool
}

// reviewedVerdict is the review step from a known verdict: the "reviewed"
// checkpoint, then on a blocking verdict one fix and its verification.
func (d Deps) reviewedVerdict(ctx context.Context, s reviewStep, testCmd string, v verdict) error {
	if err := d.writeReviewed(ctx, s, v); err != nil {
		return err
	}
	if v.ok {
		return nil
	}
	// The note is chosen before the fix starts and is what the verification
	// receives: the verifier judges against the same text as the fix.
	findings, err := d.fixFindings(ctx, s, v.text)
	if err != nil {
		return d.stopFix(ctx, s, err)
	}
	if err := d.reviewFix(ctx, &s, testCmd, findings); err != nil {
		return d.stopFix(ctx, s, err)
	}
	return d.verifyFix(ctx, s, findings)
}

// lastVerdictID is the id of the task's newest verdict event, or 0 without one.
// It need not be the last event: closing the round can add a warning, and the
// watchdog writes from its own process.
func (d Deps) lastVerdictID(id string) (int64, error) {
	events, err := d.Ledger.Events(id)
	if err != nil {
		return 0, err
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "verdict" {
			return events[i].ID, nil
		}
	}
	return 0, nil
}

// writeReviewed records the "reviewed" checkpoint of a known verdict; the
// caller decides what follows it.
func (d Deps) writeReviewed(ctx context.Context, s reviewStep, v verdict) error {
	reportID, err := d.lastVerdictID(s.id)
	if err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	if err := d.writeCheckpoint(s.id, s.dir, s.branch, checkpoint{Stage: "reviewed", ReportID: reportID, Harness: s.req.Reviewer.Harness, Model: s.req.Reviewer.Model, Effort: s.req.Reviewer.Effort}); err != nil {
		return d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	return nil
}

// review runs the first review: the reviewer's prompt on the worktree branch.
func (d Deps) review(ctx context.Context, s reviewStep) (verdict, error) {
	prompt := reviewerPromptWithRules(s.req.ReviewerProfile, s.req.ReviewerTextRule, s.req.ReviewerUserRules, s.req.Prompt, d.agentPrompt(s.id, s.dir), s.base, s.req.Scope, d.reviewDiffstat(s.dir, s.base, s.kinds))
	prompt = outsideTestsPrompt(prompt, d.outsideTests(s.dir, s.base, s.req.Scope, s.req.Reserved, s.testGlobs))
	decisions, err := d.reviewDecisions(s.id)
	if err != nil {
		return verdict{}, d.stopReview(ctx, s, seat{}, err.Error(), runReasonOf(err.Error(), err), outside(err))
	}
	prompt += decisions
	if s.split != nil {
		return d.splitReview(ctx, s, prompt)
	}
	return d.reviewer(ctx, s, reviewRound{prompt: prompt, label: "reviewer", stage: "review", fallback: true})
}

// maxReviewTestPaths bounds the paths the review prompt lists; the rest are
// counted.
const maxReviewTestPaths = 20

// outsideTests recomputes the existing test files the ticket changed outside
// the scope from git, so a continue and a resume get the same list.
func (d Deps) outsideTests(dir, base string, scope []string, reserved []Reserved, globs []string) []string {
	changed, err := d.Git.ChangedFiles(dir, base)
	if err != nil {
		return nil
	}
	off, held, _ := offLimits(scope, reserved, changed)
	tests, _ := reviewTests(off, held, d.modifiedFiles(dir, base), globs)
	return tests
}

// outsideTestsBlock is the fixed block the review and verification prompts add
// for the test files outside the scope; an empty list adds nothing.
func outsideTestsBlock(tests []string) string {
	if len(tests) == 0 {
		return ""
	}
	named, more := tests, ""
	if len(named) > maxReviewTestPaths {
		more = fmt.Sprintf(", ... and %d more", len(named)-maxReviewTestPaths)
		named = named[:maxReviewTestPaths]
	}
	return fmt.Sprintf("\n\nTests outside the scope that this ticket changed: %s%s. Judge each one: blocking if it weakens, skips or deletes a check instead of following the ticket's behaviour change; name each file in your numbered list.", strings.Join(named, ", "), more)
}

// outsideTestsPrompt exempts the listed test files from the scope rule, which
// otherwise makes every path outside the scope a blocking finding, and appends
// the fixed judge block. An empty list leaves the prompt as it is.
func outsideTestsPrompt(prompt string, tests []string) string {
	if len(tests) == 0 {
		return prompt
	}
	const rule = "any changed file outside that scope is a blocking finding."
	const qualified = "any changed file outside that scope is a blocking finding, except the test files listed below: their path alone is not a blocking finding."
	if strings.Contains(prompt, rule) {
		prompt = strings.Replace(prompt, rule, qualified, 1)
	} else {
		prompt += "\n\nThe test files listed below are the exception to the scope rule above: their path alone is not a blocking finding."
	}
	return prompt + outsideTestsBlock(tests)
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
	var quotaErr error
	if d.StageQuota != nil {
		quotaErr = d.StageQuota(ctx, s.id, round.stage, s.req.Reviewer)
		if quotaErr != nil && round.fallback && errors.Is(quotaErr, ErrLaneEmpty) {
			return verdict{}, laneOut{lane: s.req.Reviewer, err: quotaErr, quotaEmpty: true}
		}
	}
	if s.noteNamed != nil {
		if err := s.noteNamed(); err != nil {
			return stop(err.Error(), err)
		}
	}
	if quotaErr != nil {
		return stop(noLaneStartedPrefix+"quota: "+quotaErr.Error(), outside(quotaErr))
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
	scratchDir, err := d.roundScratch(s.repo, s.id)
	if err != nil {
		return stop(fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	defer d.removeRoundScratch(s.repo, s.id)
	home, seat, err := d.reviewerHome(s)
	if err != nil {
		return stop(fmt.Sprintf("read the claude home of %s: %v", seat, err), outside(err))
	}
	// A reviewer seat with a Claude profile starts like the writer, so the
	// provider-error read below searches that profile first. The home is
	// resolved once: the same value goes into the command and the record.
	home = runClaudeHome(lane.Harness, home)
	argv = withWriterScratch(argv, scratchDir, lane.Harness, home)
	start, err := d.roundStart(s)
	if err != nil {
		return stop(fmt.Sprintf("check the worktree before the review: %v", err), outside(err))
	}
	pane, err := d.Herdr.NewPane(ctx, s.dir)
	if err != nil {
		return stop(fmt.Sprintf("open reviewer pane: %v", err), outside(err))
	}
	rev.pane = pane
	if err := d.labelPane(ctx, pane, paneLabel(s.id, d.reviewerSeat(s.req)), s.note); err != nil {
		return stop(err.Error(), outside(err))
	}
	// The reviewer's own session is the one that started with this round; the
	// writer's file and an earlier round's are older and never count.
	since := d.clock()
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return stop(fmt.Sprintf("start reviewer: %v", err), outside(err))
	}
	rev.run, err = s.runs.startHome(s.id, d.reviewerSeat(s.req), lane.Harness, lane.Model, pane, s.req.ReviewerActor, home)
	if err != nil {
		return stop(fmt.Sprintf("start reviewer run: %v", err), outside(err))
	}
	if err := s.note("dispatch", reviewerDispatchLine(round.label, lane, pane)); err != nil {
		return stop(err.Error(), err)
	}

	// Same start confirmation as the worker: one relaunch, then the task
	// stops as agent-not-started.
	pane, exit := d.confirmStart(ctx, s.id, s.dir, argv, pane, paneLabel(s.id, d.reviewerSeat(s.req)), s.note)
	rev.pane = pane
	if exit != nil {
		run := exit.runReason
		if run == "" {
			run = exit.reason
		}
		return verdict{}, d.stopReview(ctx, s, rev, exit.reason, run, exit.cause)
	}

	// The reviewer's own activity and provider errors, never the writer's: the
	// API check reads only a session file that started with this round.
	text, err := d.waitReport(ctx, watched{id: s.id, pane: pane, harness: lane.Harness, dir: s.dir, seat: d.roles().Reviewer, note: s.note, activity: d.ReviewerActivity, apiError: d.reviewerAPIError(since, home), paneIdle: d.ReviewerIdleStall && d.ReviewerActivity == nil})
	if err != nil {
		var pb providerBlock
		if round.fallback && errors.As(err, &pb) {
			return verdict{}, d.leaveBlockedLane(ctx, s, rev, pb, err)
		}
		var se stallError
		if round.fallback && errors.As(err, &se) && se.idle {
			return verdict{}, d.leaveIdleLane(ctx, s, rev, se, err)
		}
		return stop(reportFailure(ctx, d.workerTimeout(), err), reportCause(err))
	}
	v, ok := parseVerdict(text)
	if !ok {
		return stop("reviewer report has no valid VERDICT line", errors.New("reviewer report has no valid VERDICT line"))
	}
	// The reviewer is read-only by prompt only, so check it. Whatever it left in
	// the worktree would be committed by the fix round and landed.
	if reason, cause := d.checkReadOnly(s.dir, start); cause != nil {
		if err := keepBriefBlock(s, round, v); err != nil {
			cause = errors.Join(cause, err)
		}
		return stop(reason, cause)
	}
	if err := s.note(round.noteKind(), round.verdictPrefix+v.line); err != nil {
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

// reviewerAPIError is the reviewer wait's API error source, bound to the round's
// start and to the Claude profile its pane runs with; nil when Deps has no
// reviewer source at all. ReviewerAPIErrorIn wins when it is set; a Deps that
// sets only ReviewerAPIError reads as it did without seat homes.
func (d Deps) reviewerAPIError(since time.Time, home string) func(harness, dir string) (APIRecord, bool, error) {
	if d.ReviewerAPIError == nil && d.ReviewerAPIErrorIn == nil {
		return nil
	}
	return func(harness, dir string) (APIRecord, bool, error) {
		if d.ReviewerAPIErrorIn != nil {
			return d.ReviewerAPIErrorIn(home, harness, dir, since)
		}
		return d.ReviewerAPIError(harness, dir, since)
	}
}

// reviewerHome is the Claude profile of the round's reviewer seat, and the seat
// it read, which the caller names in a read error. A nil ReviewerClaudeHome and
// an empty home both leave the pane in its own environment.
func (d Deps) reviewerHome(s reviewStep) (string, string, error) {
	if d.ReviewerClaudeHome == nil {
		return "", "", nil
	}
	seat := s.homeSeat
	if seat == "" {
		seat = d.reviewerSeat(s.req)
	}
	home, err := d.ReviewerClaudeHome(seat)
	if err != nil {
		return "", seat, err
	}
	return home, seat, nil
}

// changedAfterReport is the stop reason when the worktree is not clean after
// the review. It names the dirty paths, up to checkoutNamedFiles of them, and
// not who wrote them: the writer's pane may still be open, and a writer that
// waits on its own background command can write while the reviewer works.
func (d Deps) changedAfterReport(dir string) string {
	files, err := d.Git.DirtyFiles(dir)
	if err != nil {
		return "the worktree changed after the report" + changedRest + " (listing the paths failed: " + err.Error() + ")"
	}
	return changedReason(files)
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
func (d Deps) reviewFix(ctx context.Context, s *reviewStep, testCmd, findings string) error {
	d.discardReports(ctx, s.id, d.roles().Writer)
	// The fix is a NEW code-writer run on the writer's pane: the writer's first
	// run ended with its report, and the watchdog must see the fix as work in
	// progress, not as a finished writer.
	// The fix run joins the writer's already-launched pane: it records the
	// home carried from that pane's start, never a re-resolved value.
	runID, err := s.runs.startHome(s.id, d.writerSeat(s.req), s.req.Harness, s.req.Model, s.workerPane, s.req.WriterActor, s.writerHome)
	if err != nil {
		return outside(fmt.Errorf("start the fix run: %w", err))
	}
	prompt := reviewFixPromptWithRules(s.req.WriterUserRules, d.agentPrompt(s.id, s.dir), findings)
	if err := d.Herdr.Prompt(ctx, s.workerPane, prompt); err != nil {
		return outside(fmt.Errorf("review fix prompt failed: %w", err))
	}
	if err := s.note("dispatch", "fix: re-prompted the worker with the review findings"); err != nil {
		return err
	}
	reportID, err := d.awaitFix(ctx, s, runID, prompt)
	if err != nil {
		return err
	}
	return d.fixDone(ctx, *s, testCmd, reportID, reviewFixTestFailed, "out of scope after the review fix")
}

// reviewerDispatchLine is the dispatch event line for a reviewer round: label
// is "reviewer", "verification reviewer", or the label of a split round,
// "reviewer part A" or "reviewer part B".
func reviewerDispatchLine(label string, l Lane, pane string) string {
	return fmt.Sprintf("%s %s pane %s", label, laneName(l.Harness, l.Model), pane)
}

// parseVerdict reads every line of text that starts with VERDICT: after
// trimming. If any is a well-formed "VERDICT: blocking: <reason>" with a
// non-empty reason, the verdict is blocking, on the last such line, whatever
// the other lines say: a report that contradicts itself must never land as
// OK. Otherwise every VERDICT: line must be exactly "VERDICT: OK", and the
// verdict is OK on the last one. No VERDICT: line, or any other form such as a
// lower-case verdict, an empty reason or a stray word, returns false, and the
// caller never treats it as OK. The prefix is case-sensitive.
func parseVerdict(text string) (verdict, bool) {
	var blockLine, okLine string
	seen, allOK := false, true
	for l := range strings.SplitSeq(text, "\n") {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "VERDICT:") {
			continue
		}
		seen = true
		body := strings.TrimSpace(strings.TrimPrefix(t, "VERDICT:"))
		if body == "OK" {
			okLine = t
			continue
		}
		if reason, ok := strings.CutPrefix(body, "blocking:"); ok && strings.TrimSpace(reason) != "" {
			blockLine = t
			continue
		}
		allOK = false
	}
	if blockLine != "" {
		return verdict{line: blockLine, text: text}, true
	}
	if seen && allOK && okLine != "" {
		return verdict{ok: true, line: okLine, text: text}, true
	}
	return verdict{}, false
}
