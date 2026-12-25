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
	if !ok {
		return "no goal is set", nil
	}
	name := ledger.GoalName(out.Goal.ID)
	c := out.Check
	switch c.Result {
	case ledger.GoalUnmeasurable:
		return fmt.Sprintf("goal %s check: unmeasurable: %s", name, goalUnmeasurableReason), nil
	case ledger.GoalCheckError:
		return fmt.Sprintf("goal %s check: error: %s (accept: %s) at %s", name, c.Detail, out.Goal.Accept, shortGoalSHA(c.SHA)), nil
	default:
		return fmt.Sprintf("goal %s check: %s: %s (accept: %s) at %s", name, c.Result, c.Value, out.Goal.Accept, shortGoalSHA(c.SHA)), nil
	}
}

// shortGoalSHA returns the first 7 characters of a commit sha.
func shortGoalSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
