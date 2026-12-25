package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// closeLandedStatuses are the statuses a hand landing may mark done: the ones
// CloseTask accepts. A working or review task belongs to the flow, and a done
// or closed task is already finished.
var closeLandedStatuses = []string{"open", "stopped", "ready"}

// CloseLanded marks a task done whose work was landed on the base branch by
// hand, at rev, and returns the full sha rev resolves to. It checks that rev is
// a sha and that the commit is the tip of the base branch or an ancestor of it,
// reading local refs only, so it never fetches. It ends the task's hand runs,
// records one merge event in the landed form plus " (by hand)" and sets the
// status done; a retry after a crash between the event and the status finds
// that event and writes no second one. Every refusal comes before any write.
func (a *App) CloseLanded(repo, taskID, rev, reason string) (string, error) {
	if reason == "" {
		return "", errors.New("close: reason is empty")
	}
	if !commitRev(rev) {
		return "", fmt.Errorf("close: --landed %q is not a commit sha (7 to 40 hex digits)", rev)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	t, err := l.Task(taskID)
	if err != nil {
		return "", err
	}
	if !closeLandedStatus(t.Status) {
		return "", fmt.Errorf("close: --landed %s: the task is %s; only an open, stopped or ready task can be marked landed", taskID, t.Status)
	}
	p, err := config.Load(repo)
	if err != nil {
		return "", err
	}
	base := p.BaseBranch
	if base == "" {
		if base, err = gitx.CurrentBranch(repo); err != nil {
			return "", err
		}
	}
	sha, ok, err := gitx.CommitSHA(repo, rev)
	if err != nil {
		return "", fmt.Errorf("close: --landed %s: %w", rev, err)
	}
	if !ok {
		return "", fmt.Errorf("close: --landed %s: no such commit", rev)
	}
	onBase, err := gitx.IsAncestor(repo, sha, base)
	if err != nil {
		return "", fmt.Errorf("close: --landed %s: %w", rev, err)
	}
	if !onBase {
		return "", fmt.Errorf("close: --landed %s: the commit is not on %s", rev, base)
	}
	if _, err := a.endHandRuns(l, repo, taskID); err != nil {
		return "", err
	}
	branch := t.Branch
	if branch == "" {
		branch = t.ID
	}
	line := fmt.Sprintf("landed %s into %s as %s (by hand): %s", branch, base, sha, cutRunes(reason, 200))
	written, err := landedEventWritten(l, taskID, sha)
	if err != nil {
		return "", err
	}
	if !written {
		if err := l.AddEvent(taskID, "merge", line); err != nil {
			return "", err
		}
	}
	if err := l.SetStatus(taskID, "done"); err != nil {
		return "", err
	}
	a.closeHandPanes(l, repo, taskID)
	a.closeSuperseded(l, repo, taskID)
	a.startGoalCheck(l, repo, taskID)
	if err := a.closeScratch(l, repo, taskID); err != nil {
		return "", err
	}
	a.removeTicketWork(l, repo, taskID)
	return sha, nil
}

// commitRev reports whether rev looks like a commit sha: 7 to 40 hex digits.
// `main` and `HEAD` are refused, since they are on the base branch whatever
// the work did.
func commitRev(rev string) bool {
	if len(rev) < 7 || len(rev) > 40 {
		return false
	}
	for _, r := range rev {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F') {
			return false
		}
	}
	return true
}

// closeLandedStatus reports whether a task with this status may be marked done
// by a hand landing.
func closeLandedStatus(status string) bool {
	for _, s := range closeLandedStatuses {
		if status == s {
			return true
		}
	}
	return false
}

// landedEventWritten reports whether the task already holds the hand-landed
// merge line of sha, from an earlier call that crashed before the status write.
func landedEventWritten(l *ledger.Ledger, task, sha string) (bool, error) {
	events, err := l.Events(task)
	if err != nil {
		return false, err
	}
	marker := " as " + sha + " (by hand)"
	for _, e := range events {
		if e.Kind == "merge" && strings.HasPrefix(e.Line, "landed ") && strings.Contains(e.Line, marker) {
			return true, nil
		}
	}
	return false, nil
}
