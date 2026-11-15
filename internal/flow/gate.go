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
}

// failed reports whether the round failed a test or left the scope.
func (g gate) failed() bool { return g.testErr != nil || len(g.off) > 0 }

// work is what the gate needs to know about the worker's committed work: the
// task, its worktree and base branch, the writer's pane and lane, the test
// command and scope, the event recorder, and the book of open runs (the fix
// round opens a new code-writer run).
type work struct {
	id, repo, dir, base, pane, harness, model, actor, testCmd string
	// seat is the writer seat: the ledger role of a fix run.
	seat string
	// extraTestCmd is the ticket's own check, which runs after testCmd passed;
	// empty means none.
	extraTestCmd string
	scope        []string
	reserved     []Reserved
	note         func(kind, line string) error
	runs         *runBook
	// writerUserRules is the user rules block for the writer seat.
	writerUserRules string
}

// verify runs the test command in dir, then the extra check when there is one
// and the main command passed, and checks the files the branch changes against
// base with scope. The extra check runs only after the main one passed: it can
// add to the gate, never replace, skip or shorten the main command. A failing
// test or an out-of-scope path is a gate result; only a git failure is an
// error.
func (d Deps) verify(ctx context.Context, dir, base, testCmd, extraCmd string, scope []string, reserved []Reserved) (gate, error) {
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
	if testErr == nil {
		failed = ""
	}
	changed, err := d.Git.ChangedFiles(dir, base)
	if err != nil {
		return gate{}, fmt.Errorf("list changed files: %w", err)
	}
	off, held, owners := offLimits(scope, reserved, changed)
	return gate{out: out, testErr: testErr, cmd: failed, off: off, held: held, owners: owners}, nil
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
	if g.testErr != nil {
		path, saveErr := writeGateLog(reportDir, id, g.out)
		if err := note("test", gateFailLine(g.cmd, g.testErr, path, reportDir, saveErr)); err != nil {
			return err
		}
	}
	if len(g.off) > 0 {
		return note("test", "scope: fail: "+strings.Join(g.off, ", "))
	}
	return nil
}

// gateFailLine is the test event line for a failing test command: the prefix
// "fail: ", the command, the error, and where the full output was kept. A
// write failure of the log does not hide the test failure: the line then says
// the output was not saved and why. The line stays within maxGateLine runes:
// the output path is kept whole (shortened to the task inbox when the absolute
// path does not fit), and the error text and the command are cut.
func gateFailLine(testCmd string, testErr error, saved, inbox string, saveErr error) string {
	const prefix = "fail: "
	const sep = ": "
	note := " (output: " + gatePath(saved, inbox, maxGateLine-len([]rune(prefix))-len([]rune(sep))-len([]rune(" (output: )"))-1) + ")"
	if saveErr != nil {
		note = " (output not saved: " + saveErr.Error() + ")"
	}
	budget := maxGateLine - len([]rune(prefix)) - len([]rune(note)) - len([]rune(sep))
	if budget < 0 {
		// Only a long "not saved" reason can get here: cut it, keeping its
		// opening and its closing paren.
		keep := maxGateLine - len([]rune(prefix)) - 1
		if keep < 0 {
			keep = 0
		}
		if len([]rune(note)) > keep {
			note = string([]rune(note)[:keep]) + ")"
		}
		budget = 0
	}
	// The test runner wraps its error with the command, which the line already
	// names: keep the cause, not the repetition.
	text := testErr.Error()
	if rest, ok := strings.CutPrefix(text, fmt.Sprintf("test command %q: ", testCmd)); ok {
		text = rest
	}
	msg := []rune(text)
	if len(msg) > budget {
		msg = msg[:budget]
	}
	budget -= len(msg)
	cmd := []rune(testCmd)
	if len(cmd) > budget {
		cmd = cmd[:budget]
	}
	if len(cmd) == 0 {
		return prefix + string(msg) + note
	}
	return prefix + string(cmd) + ": " + string(msg) + note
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
// It returns nil when the work passes; otherwise the error is the cause the
// task stops with. Nothing loops after the fix round.
func (d Deps) gateWork(ctx context.Context, w work) error {
	g, err := d.verify(ctx, w.dir, w.base, w.testCmd, w.extraTestCmd, w.scope, w.reserved)
	if err != nil {
		return err
	}
	if !g.failed() {
		return nil
	}
	if err := noteGate(g, d.ReportDir, w.id, w.note); err != nil {
		return err
	}
	if err := d.fixOnce(ctx, w, g); err != nil {
		return err
	}
	g, err = d.verify(ctx, w.dir, w.base, w.testCmd, w.extraTestCmd, w.scope, w.reserved)
	if err != nil {
		return err
	}
	if err := noteGate(g, d.ReportDir, w.id, w.note); err != nil {
		return err
	}
	return finalGateErr(fmt.Sprintf("test failed twice: %s", failedCmd(w.testCmd, g)), "out of scope after the fix", g)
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
		return scopeErr(scopeWhen, g)
	}
	return nil
}

// fixOnce sends the fix prompt for g to the worker pane, waits for the
// worker's next report, and commits what the worker left. Reports filed
// before the prompt are dropped first, so the wait is answered only by the
// fix round. The fix round is a NEW code-writer run on the same pane, harness,
// model and actor: the writer's first run ended with its report, and the
// watchdog must see the fix as work in progress, not as a finished writer.
func (d Deps) fixOnce(ctx context.Context, w work, g gate) error {
	d.discardReports(ctx, w.id, d.roles().Writer)
	runID, err := w.runs.start(w.id, w.seat, w.harness, w.model, w.pane, w.actor)
	if err != nil {
		return fmt.Errorf("start the fix run: %w", err)
	}
	if err := d.Herdr.Prompt(ctx, w.pane, fixPromptWithRules(w.writerUserRules, d.agentPrompt(w.id, w.dir), w.base, w.scope, g)); err != nil {
		return fmt.Errorf("fix prompt failed: %w", err)
	}
	if err := w.note("dispatch", fixLine(g)); err != nil {
		return err
	}
	rep, err := d.waitReport(ctx, watched{id: w.id, pane: w.pane, harness: w.harness, dir: w.dir, seat: d.roles().Writer, note: w.note, activity: d.Activity, apiError: d.APIError})
	if err != nil {
		return fmt.Errorf("%s: %w", reportFailure(ctx, d.workerTimeout(), err), err)
	}
	// The fix report answers the fix run: it ends here, before the tests and
	// the commit that follow it.
	if err := w.runs.end(runID, "done", ""); err != nil {
		return fmt.Errorf("end the fix run: %w", err)
	}
	if err := w.note("report", rep); err != nil {
		return err
	}
	if err := d.guardCheckout(ctx, w.repo, w.dir); err != nil {
		return err
	}
	return d.commitWork(w.dir, w.id)
}
