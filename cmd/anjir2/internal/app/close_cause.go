package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// closeCauses are the cause words a manager may record on a stopped task.
var closeCauses = []string{"brief", "scope", "design", "writer", "outside"}

// CloseWithCause closes a stopped task and records its cause in one transaction:
// a crash leaves it stopped with no new event, a retry is safe, a second call is refused.
func (a *App) CloseWithCause(repo, taskID, cause, reason string) error {
	if !validCloseCause(cause) {
		return fmt.Errorf("close: unknown cause %q; use one of %s", cause, strings.Join(closeCauses, ", "))
	}
	if reason == "" {
		return fmt.Errorf("close: reason is empty")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	t, err := l.Task(taskID)
	if err != nil {
		return err
	}
	if t.Status == "stopped" {
		if _, err := a.endHandRuns(l, repo, taskID); err != nil {
			return err
		}
	}
	if err := l.CloseStoppedWithCause(taskID, cause, reason); err != nil {
		return err
	}
	a.closeHandPanes(l, repo, taskID)
	if err := a.closeScratch(l, repo, taskID); err != nil {
		return err
	}
	a.removeTicketWork(l, repo, taskID)
	return nil
}

// validCloseCause reports whether cause is one of the five cause words.
func validCloseCause(cause string) bool {
	for _, c := range closeCauses {
		if cause == c {
			return true
		}
	}
	return false
}

// closeScratch reaps a closed task's orphans (reapEnded), records the line as
// a watchdog event and prints it, then removes its leftover scratch folder; a
// failure is a warning and never fails the close.
func (a *App) closeScratch(l *ledger.Ledger, repo, taskID string) error {
	if line := a.reapEnded(l, repo, taskID); line != "" {
		a.reapNote(taskID, errors.New(line))
	}
	if err := scratch.Remove(repo, taskID); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: warning: scratch dir of %s not removed: %v\n", taskID, err)
	}
	return nil
}

// removeTicketWork removes the worktree and branch of a finished ticket whose
// ledger row proves the ownership (D-2856(a)); it reports whether a removal or
// a branch cleanup ran. Proved means physically: a relative worktrees_dir
// resolves against the repository; an existing stored path must resolve (links
// included) to exactly the resolved worktrees dir plus its own name, so a
// symlinked, deeper or ../-escaping path is refused with one warning, never
// touched (config.Load expands ~ only — resolution lives here); a missing
// directory retries only its leftover branch, silently. A failure is one
// warning and never fails the close or the clean.
func (a *App) removeTicketWork(l *ledger.Ledger, repo, taskID string) bool {
	_, worktree, ok, err := l.TaskRequest(taskID)
	if err != nil || !ok || strings.TrimSpace(worktree) == "" {
		return false
	}
	p, err := config.Load(repo)
	if err != nil {
		return false
	}
	root := p.WorktreesDir
	if !filepath.IsAbs(root) {
		root = filepath.Join(repo, root)
	}
	root = filepath.Clean(root)
	rroot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	target := filepath.Clean(worktree)
	if !filepath.IsAbs(target) {
		target = filepath.Join(repo, target)
	}
	present := false
	if info, serr := os.Lstat(target); serr == nil {
		present = true
		resolved, rerr := filepath.EvalSymlinks(target)
		if info.Mode()&os.ModeSymlink != 0 || rerr != nil || resolved != filepath.Join(rroot, filepath.Base(target)) {
			fmt.Fprintf(a.stderr(), "anjir2: warning: %s: worktree %s is outside %s; left in place\n", taskID, worktree, root)
			return false
		}
	} else if !errors.Is(serr, os.ErrNotExist) || filepath.Dir(target) != root {
		return false
	}
	t, err := l.Task(taskID)
	if err != nil {
		return false
	}
	if err := gitx.RemoveWorktree(repo, target, t.Branch); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: warning: %s: worktree %s not removed: %v\n", taskID, worktree, err)
		return false
	}
	if present {
		fmt.Fprintf(a.stderr(), "anjir2: %s: worktree and branch %s removed\n", taskID, t.Branch)
	}
	return true
}

// stoppedCauses reads the last cause event of every stopped task.
func stoppedCauses(l *ledger.Ledger, tasks []ledger.Task) (map[string]string, error) {
	causes := make(map[string]string)
	for _, t := range tasks {
		if t.Status != "stopped" {
			continue
		}
		events, err := l.Events(t.ID)
		if err != nil {
			return nil, err
		}
		causes[t.ID] = lastCause(events)
	}
	return causes, nil
}

// stoppedCausesFor opens the ledger read-only and reads the stopped tasks' causes.
func stoppedCausesFor(repo string, tasks []ledger.Task) (map[string]string, error) {
	l, err := openTurnLedger(repo)
	if err != nil || l == nil {
		return nil, err
	}
	defer l.Close()
	return stoppedCauses(l, tasks)
}

// lastCause is the text of the last cause event, empty when there is none.
func lastCause(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "cause" {
			return events[i].Line
		}
	}
	return ""
}
