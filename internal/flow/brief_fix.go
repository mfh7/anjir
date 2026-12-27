package flow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/harness"
)

// briefFix corrects a blocked brief once when the request carries corrector
// lanes on another model than the lane that reviewed. It stops the task with
// brief gaps when the correction is not allowed or any step fails.
func (t *taskState) briefFix(ctx context.Context, d Deps, readLane Lane, v verdict) error {
	plain := func() error {
		return t.fail(ctx, d, briefGaps, withCause(causeBrief, errors.New(briefGaps)))
	}
	if t.req.BriefOriginal != "" || len(t.req.BriefFixers) == 0 || t.req.BriefOnly || t.req.tier() == TierSpec || t.req.MergeSHA != "" {
		return plain()
	}
	var lane Lane
	found := false
	for _, l := range t.req.BriefFixers {
		if l.Model != readLane.Model {
			lane, found = l, true
			break
		}
	}
	if !found {
		briefNotice("brief correction skipped: no corrector lane on another model than " + laneName(readLane.Harness, readLane.Model))
		return plain()
	}
	oldText := t.req.Prompt
	oldTrim := trimTrailingNewlines(oldText)
	stop := func(pane, why string, cause error) error {
		reason := briefGaps + ": " + why
		if ctx.Err() != nil {
			return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, pane, reason, runReasonOf(reason, ctx.Err()), ctx.Err())
		}
		if cause == nil {
			cause = errors.New(why)
		}
		return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, pane, reason, runReasonOf(reason, cause), withCause(causeBrief, cause))
	}

	// Discard stale writer reports before the corrector files its own.
	d.discardReports(ctx, t.id, d.roles().Writer)
	scratchDir, err := d.scratchStore().Create(t.repo, t.id)
	if err != nil {
		return stop("", fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	beforePath := filepath.Join(scratchDir, briefBeforeFile)
	findingsPath := filepath.Join(scratchDir, briefFindingsFile)
	draftPath := filepath.Join(scratchDir, briefCorrectedFile)
	if err := os.Remove(draftPath); err != nil && !os.IsNotExist(err) {
		return stop("", fmt.Sprintf("remove old %s: %v", briefCorrectedFile, err), outside(err))
	}
	if err := os.WriteFile(beforePath, []byte(oldText), 0o600); err != nil {
		return stop("", fmt.Sprintf("write %s: %v", beforePath, err), outside(err))
	}
	if err := os.WriteFile(findingsPath, []byte(v.text), 0o600); err != nil {
		return stop("", fmt.Sprintf("write %s: %v", findingsPath, err), outside(err))
	}
	startState, err := d.Git.ReadWorktreeState(t.dir)
	if err != nil {
		return stop("", fmt.Sprintf("read the worktree state: %v", err), outside(err))
	}
	startTip, err := d.Git.Head(t.repo, t.branch)
	if err != nil {
		return stop("", fmt.Sprintf("read the branch tip: %v", err), outside(err))
	}

	// Launch the corrector as one brief-writer run.
	prompt := t.briefFixPrompt(d, beforePath, findingsPath, draftPath)
	argv, err := harness.Build(d.Harnesses[lane.Harness], harness.Opts{Model: lane.Model, Effort: lane.Effort, Prompt: prompt})
	if err != nil {
		return stop("", err.Error(), err)
	}
	home := runClaudeHome(lane.Harness, "")
	argv = withWriterScratch(argv, scratchDir, lane.Harness, home)
	pane, err := d.Herdr.NewPane(ctx, t.dir)
	if err != nil {
		return stop("", fmt.Sprintf("open %s pane: %v", briefWriterSeat, err), outside(err))
	}
	label := paneLabel(t.id, briefWriterSeat)
	note := t.noter(d)
	if err := d.labelPane(ctx, pane, label, note); err != nil {
		return stop(pane, err.Error(), outside(err))
	}
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return stop(pane, fmt.Sprintf("start %s: %v", briefWriterSeat, err), outside(err))
	}
	run, err := t.runs.startHome(t.id, briefWriterSeat, lane.Harness, lane.Model, pane, lane.Actor, home)
	if err != nil {
		return stop(pane, fmt.Sprintf("start the %s run: %v", briefWriterSeat, err), outside(err))
	}
	if err := note("dispatch", reviewerDispatchLine(briefWriterSeat, lane, pane)); err != nil {
		return stop(pane, err.Error(), err)
	}
	pane, exit := d.confirmStart(ctx, t.id, t.dir, argv, pane, label, note)
	if exit != nil {
		return stop(pane, exit.reason, exit.cause)
	}
	rep, err := d.waitReport(ctx, watched{id: t.id, pane: pane, harness: lane.Harness, dir: t.dir, seat: d.roles().Writer, note: note, activity: d.Activity, apiError: d.APIError})
	if err != nil {
		return stop(pane, reportFailure(ctx, d.workerTimeout(), err), err)
	}

	// The report answers the corrector's run; the flow consumes it here.
	if err := t.runs.end(run, "done", ""); err != nil {
		return stop(pane, fmt.Sprintf("end the %s run: %v", briefWriterSeat, err), outside(err))
	}
	if !d.KeepPanes {
		if err := d.Herdr.ClosePane(ctx, pane); err != nil {
			return stop(pane, fmt.Sprintf("close %s pane: %v", briefWriterSeat, err), outside(err))
		}
		pane = ""
	}
	// A corrector files in the writer's empty role; drop any extra report so
	// writerReport cannot read it as the code writer's.
	d.discardReports(ctx, t.id, d.roles().Writer)

	// The worktree and the branch tip must be as the corrector found them.
	if reason, cause := d.checkReadOnly(t.dir, startState); cause != nil {
		return stop(pane, reason, cause)
	}
	tip, err := d.Git.Head(t.repo, t.branch)
	if err != nil {
		return stop(pane, fmt.Sprintf("read the branch tip after the correction: %v", err), outside(err))
	}
	if tip != startTip {
		why := fmt.Sprintf("the branch tip moved from %s to %s", startTip, tip)
		return stop(pane, why, errors.New(why))
	}

	data, err := briefwrite.Draft(draftPath, false, "")
	if err != nil {
		why := err.Error()
		if report := tail(oneLineText(rep), maxTailRunes); report != "" {
			why += "; corrector report: " + report
		}
		return stop(pane, why, err)
	}
	draftText := trimTrailingNewlines(string(data))
	if draftText == oldTrim {
		return stop(pane, "the corrected brief is unchanged from the first brief", errors.New("corrected brief unchanged"))
	}
	if firstLineOf(draftText) != firstLineOf(oldTrim) {
		return stop(pane, "the corrected brief changed the brief's first line", errors.New("corrected brief changed the first line"))
	}

	// Store the correction once in the task's request.
	encoded, _, ok, err := d.Ledger.TaskRequest(t.id)
	if err != nil {
		return stop(pane, fmt.Sprintf("read the stored request: %v", err), outside(err))
	}
	if !ok {
		return stop(pane, "the task has no stored request", errors.New("no stored request"))
	}
	var stored Request
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		return stop(pane, fmt.Sprintf("decode the stored request: %v", err), outside(err))
	}
	oldReviewer := stored.BriefReviewer
	oldAlts := append([]Lane(nil), stored.BriefAlts...)
	stored.Prompt = draftText
	stored.BriefOriginal = oldText
	stored.BriefFindings = v.text
	stored.BriefCorrector = lane
	stored.BriefReviewer = readLane
	alts := make([]Lane, 0, len(oldAlts)+1)
	if laneID(oldReviewer) != laneID(readLane) {
		alts = append(alts, oldReviewer)
	}
	for _, l := range oldAlts {
		if laneID(l) == laneID(readLane) {
			continue
		}
		alts = append(alts, l)
	}
	stored.BriefAlts = alts
	out, err := encodeRequest(stored)
	if err != nil {
		return stop(pane, err.Error(), err)
	}
	if err := d.storeTaskRequest()(t.id, out, t.dir); err != nil {
		return stop(pane, fmt.Sprintf("store the corrected brief: %v", err), outside(err))
	}
	t.req = stored

	// A failed write after the store is an outside stop: the corrected text is
	// stored and a continue checks it.
	line := fmt.Sprintf("brief corrected: sha256 %s, was %s", briefFixSum(draftText), briefFixSum(oldTrim))
	if err := note("dispatch", line); err != nil {
		return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, pane, err.Error(), runReasonOf(err.Error(), err), err)
	}
	return briefReview(ctx, d, t)
}

// briefFixSum is the lowercase hex sha256 of a brief text.
func briefFixSum(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// trimTrailingNewlines removes the trailing newlines of a brief text.
func trimTrailingNewlines(s string) string {
	return strings.TrimRight(s, "\n")
}

// firstLineOf is the first line of a brief text, without its line break.
func firstLineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// oneLineText joins a report's lines with "; " so it fits a stop reason.
func oneLineText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	return strings.Join(lines, "; ")
}

// briefFixPrompt is the launch prompt of the brief-writer run that corrects a
// blocked brief. The profile opens it, the text rule follows, the task names
// its inputs, its draft and the fixed values, and the user rules are appended
// last, as briefPromptWithRules appends them.
func (t *taskState) briefFixPrompt(d Deps, beforePath, findingsPath, draftPath string) string {
	required := "none"
	if len(t.req.RequiredTests) > 0 {
		required = strings.Join(t.req.RequiredTests, ", ")
	}
	scope := "no scope"
	if len(t.req.Scope) > 0 {
		scope = scopeText(t.req.Scope)
	}
	testCmd := strings.TrimSpace(t.req.TestCmd)
	if testCmd == "" {
		testCmd = t.p.TestCmd
	}
	a := d.agentPrompt(t.id, t.dir)
	text := fmt.Sprintf(`%s

the brief review blocked this brief; correct it once.

the brief before the correction is at %s.
the blocking findings are at %s.
write the corrected brief to %s.
write that file and no other; change nothing in the worktree and commit nothing.

what is fixed and cannot change: the first line of the brief byte for byte (%s); the scope (%s); the required test names (%s); the test command (%s); the tier (%s). when a finding needs one of these changed, write no draft and report why. open the source of every claim you correct, and do not drop a required behaviour or a required test.

%s

when done, %s

do not push; do not merge`, t.req.BriefFixTextRule, beforePath, findingsPath, draftPath, firstLineOf(trimTrailingNewlines(t.req.Prompt)), scope, required, testCmd, t.req.tier(), taskRules(a), reportHow(a.exe, a.id, "<short summary>"))
	prompt := seatSpec(t.req.BriefFixProfile, text)
	if t.req.BriefFixUserRules != "" {
		prompt += "\n\nUser rules (they win over this prompt where they apply):\n" + t.req.BriefFixUserRules
	}
	return prompt
}
