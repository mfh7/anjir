package app

import (
	"fmt"
	"strings"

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
	return a.closeScratch(repo, taskID)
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

// closeScratch removes a closed task's leftover scratch folder; a failure is a
// warning and never fails the close.
func (a *App) closeScratch(repo, taskID string) error {
	if err := scratch.Remove(repo, taskID); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: warning: scratch dir of %s not removed: %v\n", taskID, err)
	}
	return nil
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

// causeSuffix is the cause note a stopped ticket's line ends with.
func causeSuffix(t ledger.Task, causes map[string]string) string {
	if t.Status != "stopped" {
		return ""
	}
	if c := causes[t.ID]; c != "" && c != "unset" {
		return " (cause: " + c + ")"
	}
	return " (cause not set)"
}
