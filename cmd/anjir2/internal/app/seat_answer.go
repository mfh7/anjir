package app

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/permcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/permprompt"
)

// SeatAnswerRequest is one `anjir2 seat answer`: the task and whether the
// prompt is allowed once or denied.
type SeatAnswerRequest struct {
	Task  string
	Allow bool
}

// SeatAnswer answers the permission prompt of the task's one running claude
// run: Allow sends Yes after the command passes the repository's permission
// list, otherwise No is sent. It returns the command the prompt names.
func (a *App) SeatAnswer(ctx context.Context, repo string, req SeatAnswerRequest) (string, error) {
	p, err := config.Load(repo)
	if err != nil {
		return "", fmt.Errorf("seat answer: %w", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", fmt.Errorf("seat answer: %w", err)
	}
	defer l.Close()
	if _, err := l.Task(req.Task); err != nil {
		return "", fmt.Errorf("seat answer: %w", err)
	}
	run, err := seatAnswerRun(l, a, req.Task)
	if err != nil {
		return "", err
	}
	c := a.herdrClient(repo)
	if err := c.Owns(ctx, run.Pane); err != nil {
		return "", fmt.Errorf("seat answer: %w", err)
	}
	prompt, err := seatAnswerRead(ctx, c, run.Pane)
	if err != nil {
		return "", err
	}
	if prompt.Cursor != 1 || prompt.Yes < 1 || prompt.Yes > 9 || prompt.No < 1 || prompt.No > 9 {
		return "", fmt.Errorf("seat answer: the prompt has cursor %d, Yes %d and No %d; want cursor 1 and option numbers 1 to 9", prompt.Cursor, prompt.Yes, prompt.No)
	}
	if req.Allow {
		if err := seatAnswerCheck(l, p, repo, req.Task, run, prompt); err != nil {
			return "", err
		}
	}
	again, err := seatAnswerRead(ctx, c, run.Pane)
	if err != nil || again != prompt {
		return "", fmt.Errorf("seat answer: the prompt changed while it was checked; run the command again")
	}
	verb, key := "denied", prompt.No
	if req.Allow {
		verb, key = "allowed once", prompt.Yes
	}
	line := "permission " + verb + ": " + cutRunes(prompt.Command, 600) + watchdog.RunMarker(run.ID)
	if err := l.AddEvent(req.Task, "watchdog", line); err != nil {
		return "", fmt.Errorf("seat answer: record the answer: %w", err)
	}
	if err := c.SendKeys(ctx, run.Pane, strconv.Itoa(key)); err != nil {
		_ = l.AddEvent(req.Task, "watchdog", "permission answer failed: "+err.Error()+watchdog.RunMarker(run.ID))
		return "", fmt.Errorf("seat answer: send the answer key: %w", err)
	}
	return prompt.Command, nil
}

// seatAnswerRun returns the task's one running run when it is a claude run.
func seatAnswerRun(l *ledger.Ledger, a *App, task string) (ledger.Run, error) {
	runs, err := l.Runs(task)
	if err != nil {
		return ledger.Run{}, fmt.Errorf("seat answer: %w", err)
	}
	var running []ledger.Run
	for _, r := range runs {
		if r.Status == "running" {
			running = append(running, r)
		}
	}
	if len(running) != 1 {
		return ledger.Run{}, fmt.Errorf("seat answer: %s has %d running runs, want exactly 1", task, len(running))
	}
	run := running[0]
	table, err := a.harnessTable()
	if err != nil {
		return ledger.Run{}, fmt.Errorf("seat answer: %w", err)
	}
	if kind := harnessKind(table)(run.Harness); kind != "claude" {
		return ledger.Run{}, fmt.Errorf("seat answer: run %d of %s is harness %q, not claude", run.ID, task, run.Harness)
	}
	return run, nil
}

// seatAnswerRead reads the pane and parses its permission prompt.
func seatAnswerRead(ctx context.Context, c herdrReader, pane string) (permprompt.Prompt, error) {
	screen, err := c.Read(ctx, pane, 0)
	if err != nil {
		return permprompt.Prompt{}, fmt.Errorf("seat answer: read pane %s: %v; ask the user to answer in the pane", pane, err)
	}
	prompt, err := permprompt.Read(screen)
	if err != nil {
		return permprompt.Prompt{}, fmt.Errorf("seat answer: read the permission prompt: %v; ask the user to answer in the pane", err)
	}
	return prompt, nil
}

// herdrReader is the read half of the herdr client SeatAnswer needs.
type herdrReader interface {
	Read(ctx context.Context, pane string, lines int) (string, error)
}

// seatAnswerCheck proves for --allow-once that the session's pending Bash call
// is the command on the screen, runs in the worktree, is sandboxed and passes
// the repository's permission list.
func seatAnswerCheck(l *ledger.Ledger, p config.Project, repo, task string, run ledger.Run, prompt permprompt.Prompt) error {
	_, worktree, ok, err := l.TaskRequest(task)
	if err != nil {
		return fmt.Errorf("seat answer: %w", err)
	}
	if !ok || worktree == "" {
		return fmt.Errorf("seat answer: %s has no stored worktree", task)
	}
	started, err := time.Parse(time.RFC3339Nano, run.StartedAt)
	if err != nil {
		return fmt.Errorf("seat answer: run %d start time %q does not parse as RFC3339Nano: %v", run.ID, run.StartedAt, err)
	}
	pending, ok, err := runLocator(l, p, run.Role, run.ID).PendingCommandSince(worktree, started)
	if err != nil {
		return fmt.Errorf("seat answer: read the pending command of run %d: %v", run.ID, err)
	}
	if !ok {
		return fmt.Errorf("seat answer: no single pending Bash call was read from the session of run %d; ask the user, or use --deny", run.ID)
	}
	if pending.Command != prompt.Command {
		return fmt.Errorf("seat answer: the session's pending command %q is not the screen's %q", pending.Command, prompt.Command)
	}
	if pending.Unsandboxed {
		return fmt.Errorf("seat answer: the pending command of run %d asks to run unsandboxed", run.ID)
	}
	if err := permcheck.Check(prompt.Command, p.Permissions.Allow, permcheck.Paths{Repo: repo, Worktree: worktree, Cwd: pending.Cwd, Ignored: permcheck.GitIgnored}); err != nil {
		return fmt.Errorf("seat answer: %v; ask the user, or use --deny", err)
	}
	return nil
}
