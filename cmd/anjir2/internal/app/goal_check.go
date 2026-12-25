package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// goalCheckTimeout is how long the evidence command of a goal may run.
const goalCheckTimeout = 10 * time.Minute

// goalCheckOutcome is one run of a goal check. Check.Result is
// ledger.GoalUnmeasurable, and nothing is stored, when the goal names no evidence.
type goalCheckOutcome struct {
	Goal    ledger.Goal
	Check   ledger.GoalCheck
	Prev    ledger.GoalCheck
	HasPrev bool
}

// checkGoal runs the active goal's evidence command once and stores the result,
// unless the goal is ended before the store. ok is false when no goal is active.
func checkGoal(ctx context.Context, repo, task string) (out goalCheckOutcome, ok bool, err error) {
	if err := guardRepo(repo); err != nil {
		return out, false, err
	}
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return out, false, nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return out, false, fmt.Errorf("goal check: %w", err)
	}
	g, ok, err := l.ActiveGoal()
	l.Close()
	if err != nil {
		return out, false, fmt.Errorf("goal check: %w", err)
	}
	if !ok {
		return out, false, nil
	}
	out.Goal = g
	if g.Evidence == "" {
		out.Check.Result = ledger.GoalUnmeasurable
		return out, true, nil
	}
	branch, err := gitx.CurrentBranch(repo)
	if err != nil {
		return out, true, fmt.Errorf("goal check: %w", err)
	}
	head, err := gitx.Head(repo, branch)
	if err != nil {
		return out, true, fmt.Errorf("goal check: %w", err)
	}
	stdout, failure, err := runGoalEvidence(ctx, repo, g.Evidence, goalCheckTimeout)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return out, true, fmt.Errorf("goal check: stopped, nothing is stored: %w", err)
		}
		return out, true, err
	}
	check := ledger.GoalCheck{Goal: g.ID, Task: task, SHA: head}
	if failure != "" {
		check.Result = ledger.GoalCheckError
		check.Detail = clampFailure(failure)
	} else {
		accept, err := ledger.ParseGoalAccept(g.Accept)
		if err != nil {
			return out, true, fmt.Errorf("goal check: %w", err)
		}
		result, value, detail := ledger.JudgeGoal(accept, stdout)
		check.Result = result
		check.Value = value
		check.Detail = clampFailure(detail)
	}
	out.Check = check
	lw, err := ledgerFor(repo)
	if err != nil {
		return out, true, fmt.Errorf("goal check: %w", err)
	}
	defer lw.Close()
	prev, hasPrev, err := lw.AddGoalCheck(check)
	if err != nil {
		if errors.Is(err, ledger.ErrGoalNotActive) {
			return out, true, fmt.Errorf("goal check: goal %s ended while its check ran; nothing is stored", ledger.GoalName(g.ID))
		}
		return out, true, fmt.Errorf("goal check: %w", err)
	}
	out.Prev = prev
	out.HasPrev = hasPrev
	return out, true, nil
}

// GoalCheck runs the active goal's evidence command once, stores the check and
// returns the line to print.
func (a *App) GoalCheck(ctx context.Context, repo string) (string, error) {
	out, ok, err := checkGoal(ctx, repo, "")
	if err != nil {
		return "", err
	}
	return goalCheckLineText(out, ok, ""), nil
}

// GoalCheckAfter runs the active goal's evidence command once for the landing
// of task, stores the check, tells the manager the result when it is the first
// check or changed, and returns the line to print.
func (a *App) GoalCheckAfter(ctx context.Context, repo, task string) (string, error) {
	out, ok, err := checkGoal(ctx, repo, task)
	if err != nil {
		return "", err
	}
	line := goalCheckLineText(out, ok, task)
	if !ok || out.Check.Result == ledger.GoalUnmeasurable {
		return line, nil
	}
	if out.HasPrev && out.Prev.Result == out.Check.Result {
		return line, nil
	}
	text := line
	if out.HasPrev {
		text += "; before: " + out.Prev.Result
	}
	if _, err := a.Say(ctx, repo, "manager", "goal", text); err != nil {
		return "", err
	}
	return line, nil
}

// goalCheckLineText formats the check result line; after is the landed task
// id, empty for a check by hand.
func goalCheckLineText(out goalCheckOutcome, ok bool, after string) string {
	if !ok {
		return "no goal is set"
	}
	name := ledger.GoalName(out.Goal.ID)
	lead := fmt.Sprintf("goal %s check", name)
	if after != "" {
		lead += " after " + after
	}
	c := out.Check
	switch c.Result {
	case ledger.GoalUnmeasurable:
		return fmt.Sprintf("%s: unmeasurable: %s", lead, goalUnmeasurableReason)
	case ledger.GoalCheckError:
		return fmt.Sprintf("%s: error: %s (accept: %s) at %s", lead, c.Detail, out.Goal.Accept, gateShortSHA(c.SHA))
	default:
		return fmt.Sprintf("%s: %s: %s (accept: %s) at %s", lead, c.Result, c.Value, out.Goal.Accept, gateShortSHA(c.SHA))
	}
}
