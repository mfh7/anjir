package flow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// gate is the outcome of one verify round on a worktree: the test output and
// error, the command that failed, and the changed paths outside the task's
// scope.
type gate struct {
	out     string
	testErr error
	// cmd is the command that failed: the main test command or the extra
	// check. Empty when no command failed.
	cmd string
	off []string
	// held are the paths of off that belong to another write seat, and owners
	// are those seats.
	held, owners []string
	// reviewTests are the existing test files outside the scope that the
	// reviewed tier hands to the reviewer instead of stopping the task.
	reviewTests []string
	// hostLine is the gate-host event line of the round; empty when the
	// tests ran on this computer with no test machines configured.
	hostLine string
}

// failed reports whether the round failed a test or left the scope.
func (g gate) failed() bool { return g.testErr != nil || len(g.off) > 0 }

// forTier hands the existing test files outside the scope to the reviewer in
// the reviewed tier; every other tier keeps them off and stops the task.
func (g gate) forTier(tier string, modified, globs []string) gate {
	if tier != TierReviewed || len(g.off) == 0 {
		return g
	}
	g.reviewTests, g.off = reviewTests(g.off, g.held, modified, globs)
	return g
}

// modifiedFiles lists the paths the branch modified in place. A git failure
// counts as none, so every off path stays off and stops the task.
func (d Deps) modifiedFiles(dir, base string) []string {
	modified, err := d.Git.ModifiedFiles(dir, base)
	if err != nil {
		return nil
	}
	return modified
}

// work is what the gate needs to know about the worker's committed work: the
// task, its worktree and base branch, the writer's pane and lane, the test
// command and scope, the event recorder, and the book of open runs (the fix
// round opens a new code-writer run).
type work struct {
	// task moves the writer of the fix round when its provider stops it; nil
	// means no move.
	task                                                                      *taskState
	id, repo, dir, base, branch, pane, harness, model, effort, actor, testCmd string
	// seat is the writer seat: the ledger role of a fix run.
	seat string
	// extraTestCmd is the ticket's own check, which runs after testCmd passed;
	// empty means none.
	extraTestCmd string
	// required is the project's required-tests command and pass line plus the
	// names the ticket requires; empty names turn it off.
	required requiredCheck
	scope    []string
	reserved []Reserved
	// testGlobs are the project's [files] tests globs, which decide whether an
	// existing test file outside the scope goes to the reviewer.
	testGlobs []string
	note      func(kind, line string) error
	runs      *runBook
	// writerUserRules is the user rules block for the writer seat.
	writerUserRules string
	// tier is the request's tier: the reviewed tier hands the existing test
	// files outside the scope to the reviewer.
	tier string
	// merge is the merge this task replays, the zero value for an ordinary
	// task: a merge task's scope is its resolution set, never every path the
	// branch changed.
	merge mergeIdentity
}

// verify runs the test command in dir, then the extra check when there is one
// and the main command passed, and checks the changed paths against base with
// scope. A merge task is judged by its resolution set, which leaves the base's
// own paths out. The extra check runs only after the main one passed: it can
// add to the gate, never replace, skip or shorten the main command. A failing
// test or an out-of-scope path is a gate result; a git failure is an error,
// and so is an ended context when the gate runs with test machines set.
func (d Deps) verify(ctx context.Context, dir, base, testCmd, extraCmd string, rc requiredCheck, scope []string, reserved []Reserved, m mergeIdentity) (gate, error) {
	runner := d.gateHostRunner()
	tests := d
	if runner != nil {
		tests.TestRunner = runner.run
	}
	g := tests.testsAt(ctx, dir, testCmd, extraCmd, rc)
	if runner != nil {
		if runner.ctxErr != nil {
			return gate{}, withCause(causeUnset, runner.ctxErr)
		}
		if err := ctx.Err(); err != nil {
			return gate{}, withCause(causeUnset, fmt.Errorf("context: %w", err))
		}
		g.hostLine = runner.line()
		if runner.diagnostic != "" && g.testErr != nil && !strings.HasSuffix(strings.TrimRight(g.out, "\n"), runner.diagnostic) {
			g.out = strings.TrimRight(g.out, "\n") + "\n" + runner.diagnostic + "\n"
		}
	}
	changed, err := d.scopedPaths(dir, base, m)
	if err != nil {
		return gate{}, err
	}
	g.off, g.held, g.owners = offLimits(scope, reserved, changed)
	return g, nil
}

// scopedPaths is the path set the scope gate judges: the merge's resolution
// paths on a merge task, every path the branch changed otherwise. A missing
// merge and any read failure are errors, never an empty set: an empty set
// would pass every scope.
func (d Deps) scopedPaths(dir, base string, m mergeIdentity) ([]string, error) {
	if m.sha != "" {
		paths, err := d.Git.ResolutionPaths(dir, m.base, m.sha)
		if err != nil {
			return nil, fmt.Errorf("list resolution paths: %w", err)
		}
		return paths, nil
	}
	changed, err := d.Git.ChangedFiles(dir, base)
	if err != nil {
		return nil, fmt.Errorf("list changed files: %w", err)
	}
	return changed, nil
}

// testsAt runs the test command, then the extra check, then the required
// check: the test half of verify, without the scope check.
func (d Deps) testsAt(ctx context.Context, dir, testCmd, extraCmd string, rc requiredCheck) gate {
	out, testErr := d.runTests(ctx, dir, testCmd)
	failed := testCmd
	if testErr == nil && extraCmd != "" {
		extraOut, extraErr := d.runTests(ctx, dir, extraCmd)
		if extraOut != "" {
			out = strings.TrimRight(out, "\n") + "\n" + extraOut
		}
		if extraErr != nil {
			testErr, failed = extraErr, extraCmd
		}
	}
	if testErr == nil && rc.enabled() {
		r := d.requiredGate(ctx, dir, rc, out)
		out, testErr, failed = r.out, r.err, r.cmd
	}
	if testErr == nil {
		failed = ""
	}
	return gate{out: out, testErr: testErr, cmd: failed}
}

// maxGateLine bounds the test event line of a failing gate. The ledger keeps
// 200 runes of a stop reason, and the line must survive whole: the output path
// is kept and the command is cut.
const maxGateLine = 200

// noteGate records each failed part of g as a test event: the failing test
// with the path of its full output, and the out-of-scope files on one line. A
// passing part records nothing, and a passing gate writes no file. The test
// line names the command that failed, so the main command and the ticket's
// extra check are never confused.
func noteGate(g gate, reportDir, id string, note func(kind, line string) error) error {
	if g.hostLine != "" {
		if err := note("gate-host", g.hostLine); err != nil {
			return err
		}
	}
	if g.testErr != nil {
		path, saveErr := writeGateLog(reportDir, id, g.out)
		if err := note("test", gateFailLineFor(g, path, reportDir, saveErr)); err != nil {
			return err
		}
	}
	if len(g.off) > 0 {
		if err := note("test", "scope: fail: "+strings.Join(g.off, ", ")); err != nil {
			return err
		}
	}
	if len(g.reviewTests) > 0 {
		return note("test", reviewTestsLine(g.reviewTests))
	}
	return nil
}

// reviewTestsLine is the test event line that hands the existing test files
// outside the scope to the reviewer, cut at maxGateLine with "... and N more".
func reviewTestsLine(paths []string) string {
	const prefix = "scope: tests for the reviewer: "
	if line := prefix + strings.Join(paths, ", "); len([]rune(line)) <= maxGateLine {
		return line
	}
	n := 0
	for n < len(paths) {
		more := fmt.Sprintf(", ... and %d more", len(paths)-n-1)
		if len([]rune(prefix+strings.Join(paths[:n+1], ", ")+more)) > maxGateLine {
			break
		}
		n++
	}
	more := fmt.Sprintf(", ... and %d more", len(paths)-n)
	if n == 0 {
		return prefix + strings.TrimPrefix(more, ", ")
	}
	return prefix + strings.Join(paths[:n], ", ") + more
}

// gateFailLine is the test event line for a failing test command: the prefix
// "fail: ", the command, the error, and where the full output was kept. A
// write failure of the log does not hide the test failure: the line then says
// the output was not saved and why. The line stays within maxGateLine runes:
// the output path is kept whole (shortened to the task inbox when the absolute
// path does not fit), and the error text and the command are cut.
func gateFailLine(testCmd string, testErr error, saved, inbox string, saveErr error) string {
	return gateFailLineReserve(testCmd, testErr, saved, inbox, saveErr, 0)
}

// gatePath returns the path of a saved gate log in the shortest whole
// representation that fits room runes: the absolute path when it fits, else
// the path relative to the report inbox, else the bare file name. It never
// slices a path, so the event always names a file the user can open.
func gatePath(path, inbox string, room int) string {
	cands := []string{path}
	if rel, err := filepath.Rel(inbox, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		cands = append(cands, filepath.Join("inbox", rel))
	}
	cands = append(cands, filepath.Base(path))
	for _, cand := range cands {
		if len([]rune(cand)) <= room {
			return cand
		}
	}
	return cands[len(cands)-1]
}

// writeGateLog stores the full output of a failing test command as
// <dir>/<id>/gate-<unix nanoseconds>.log with mode 0600, and returns its path.
// The name never ends in .txt or .read, so report.Wait and report.Filed never
// take it for a report. The output is not clipped.
func writeGateLog(dir, id, out string) (string, error) {
	folder := filepath.Join(dir, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", fmt.Errorf("create gate log directory: %w", err)
	}
	stamp := time.Now().UnixNano()
	for {
		path := filepath.Join(folder, fmt.Sprintf("gate-%d.log", stamp))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if os.IsExist(err) {
				stamp++
				continue
			}
			return "", fmt.Errorf("create gate log: %w", err)
		}
		_, writeErr := io.WriteString(f, out)
		closeErr := f.Close()
		if writeErr != nil {
			os.Remove(path)
			return "", fmt.Errorf("write gate log: %w", writeErr)
		}
		if closeErr != nil {
			os.Remove(path)
			return "", fmt.Errorf("close gate log: %w", closeErr)
		}
		return path, nil
	}
}

// fixLine is the dispatch event line for the fix round over g.
func fixLine(g gate) string {
	switch {
	case g.testErr != nil && len(g.off) > 0:
		return "fix: re-prompted the worker with the failing test output and the out-of-scope files"
	case len(g.off) > 0:
		return "fix: re-prompted the worker to restore the out-of-scope files"
	}
	return "fix: re-prompted the worker with the failing test output"
}

// scopeErr is the error for paths that stay outside the scope after a fix. It
// also names the seat that owns the paths held back for it.
func scopeErr(when string, g gate) error {
	msg := fmt.Sprintf("%s: outside the scope: %s", when, strings.Join(g.off, ", "))
	if len(g.held) > 0 {
		msg += fmt.Sprintf("; %s belong to the %s seat", strings.Join(g.held, ", "), strings.Join(g.owners, " and "))
	}
	return errors.New(msg)
}

// gateWork checks the worker's committed work: the tests and the scope. A
// failing round gets the one fix round, and a second failing round is final.
// It reports whether the fix round was used, and returns nil when the work
// passes; otherwise the error is the cause the task stops with. Nothing loops
// after the fix round.
func (d Deps) gateWork(ctx context.Context, w work) (bool, error) {
	g, err := d.verify(ctx, w.dir, w.base, w.testCmd, w.extraTestCmd, w.required, w.scope, w.reserved, w.merge)
	if err != nil {
		return false, outside(err)
	}
	g = g.forTier(w.tier, d.modifiedFiles(w.dir, w.base), w.testGlobs)
	if err := noteGate(g, d.ReportDir, w.id, w.note); err != nil {
		return false, err
	}
	if !g.failed() {
		return false, nil
	}
	fixed, reportID, err := d.fixOnce(ctx, &w, g)
	if err != nil {
		return fixed, d.refreshOnStop(w.id, err)
	}
	g, err = d.verify(ctx, w.dir, w.base, w.testCmd, w.extraTestCmd, w.required, w.scope, w.reserved, w.merge)
	if err != nil {
		return true, d.refreshOnStop(w.id, outside(err))
	}
	g = g.forTier(w.tier, d.modifiedFiles(w.dir, w.base), w.testGlobs)
	if err := noteGate(g, d.ReportDir, w.id, w.note); err != nil {
		return true, d.refreshOnStop(w.id, err)
	}
	if err := finalGateErr(fmt.Sprintf("test failed twice: %s", failedCmd(w.testCmd, g)), "out of scope after the fix", g); err != nil {
		return true, d.refreshOnStop(w.id, err)
	}
	// The fix finished and its gate passed: one checkpoint follows the gate.
	cp := checkpoint{Stage: "fixed", ReportID: reportID, Harness: w.harness, Model: w.model, Effort: w.effort}
	if err := d.writeCheckpoint(w.id, w.dir, w.branch, cp); err != nil {
		return true, outside(err)
	}
	return true, nil
}

// failedCmd is the command a failing gate names: the one that failed, else the
// main test command when only the scope failed.
func failedCmd(testCmd string, g gate) string {
	if g.cmd != "" {
		return g.cmd
	}
	return testCmd
}

// finalGateErr is the error a gate that still fails after its fix round stops
// the task with. When the tests and the scope both fail it keeps both reasons,
// so the escalate event names the offending files as well as the test failure;
// the test error stays the wrapped cause.
func finalGateErr(testWhen, scopeWhen string, g gate) error {
	var testPart error
	if g.testErr != nil {
		testPart = fmt.Errorf("%s: %w", testWhen, g.testErr)
	}
	switch {
	case testPart != nil && len(g.off) > 0:
		return fmt.Errorf("%w; %w", testPart, scopeErr(scopeWhen, g))
	case testPart != nil:
		return testPart
	case len(g.off) > 0:
		return withCause(causeScope, scopeErr(scopeWhen, g))
	}
	return nil
}

// fixOnce sends the fix prompt for g to the worker pane, waits for the
// worker's next report, and commits what the worker left. Reports filed
// before the prompt are dropped first, so the wait is answered only by the
// fix round. The fix round is a NEW code-writer run on the same pane, harness,
// model and actor: the writer's first run ended with its report, and the
// watchdog must see the fix as work in progress, not as a finished writer.
// It reports whether the fix round was used and the id of its report, so the
// checkpoints can mark the finished fix and the round as used. A writer its
// provider stops may move (waitFix); w then names the lane that fixed.
func (d Deps) fixOnce(ctx context.Context, w *work, g gate) (bool, int64, error) {
	d.discardReports(ctx, w.id, d.roles().Writer)
	runID, err := w.runs.start(w.id, w.seat, w.harness, w.model, w.pane, w.actor)
	if err != nil {
		return false, 0, outside(fmt.Errorf("start the fix run: %w", err))
	}
	prompt := fixPromptWithRules(w.writerUserRules, d.agentPrompt(w.id, w.dir), w.base, w.scope, g)
	if err := d.Herdr.Prompt(ctx, w.pane, prompt); err != nil {
		return true, 0, outside(fmt.Errorf("fix prompt failed: %w", err))
	}
	if err := w.note("dispatch", fixLine(g)); err != nil {
		return true, 0, err
	}
	rep, runID, err := d.waitFix(ctx, w.task, watched{id: w.id, pane: w.pane, harness: w.harness, dir: w.dir, seat: d.roles().Writer, note: w.note, activity: d.Activity, apiError: d.APIError}, runID, prompt)
	if alreadyStopped(err) {
		return true, 0, err
	}
	if w.task != nil {
		w.harness, w.model, w.effort = w.task.req.Harness, w.task.req.Model, w.task.req.Effort
	}
	if err != nil {
		return true, 0, reportCause(fmt.Errorf("%s: %w", reportFailure(ctx, d.workerTimeout(), err), err))
	}
	// The fix report answers the fix run: it ends here, before the tests and
	// the commit that follow it.
	if err := w.runs.end(runID, "done", ""); err != nil {
		return true, 0, outside(fmt.Errorf("end the fix run: %w", err))
	}
	if err := w.note("report", rep); err != nil {
		return true, 0, err
	}
	reportID, err := d.Ledger.LastEventID(w.id)
	if err != nil {
		return true, 0, outside(fmt.Errorf("read the fix report id: %w", err))
	}
	if err := d.guardCheckout(ctx, w.id, w.repo, w.dir); err != nil {
		return true, 0, outside(err)
	}
	if err := d.commitWork(w.dir, w.id, w.merge); err != nil {
		return true, 0, outside(err)
	}
	return true, reportID, nil
}
