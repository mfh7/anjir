package app

import (
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// handNoticeRunes is the longest first line a hand notice keeps.
const handNoticeRunes = 120

// queueHandNotice queues one notice for the manager pane about the hand run a
// report just ended. It queues the message and never types into a pane: report
// runs in the agent's own shell.
//
// The notice is best effort, and two limits are accepted. A crash between
// EndRun and this call leaves the run done and no notice queued; a later report
// of the same task finds no running hand run, so it queues nothing either. The
// run's end is still in the ledger and in `anjir2 show`, and the notice is a
// shortcut, not the record. Two report processes for the same task at the same
// moment can both end the same run and both queue a row: the rows carry the
// same text and the manager reads it twice.
func (a *App) queueHandNotice(l *ledger.Ledger, task, seat, role, text string) {
	if err := a.enqueueHandNotice(l, task, seat, role, text); err != nil {
		fmt.Fprintf(a.stderr(), "report: manager notice not queued: %v\n", err)
	}
}

// enqueueHandNotice reads the manager pane and queues the hand notice there.
// No manager pane is set: it queues nothing.
func (a *App) enqueueHandNotice(l *ledger.Ledger, task, seat, role, text string) error {
	pane, _, err := l.Setting(managerPaneKey)
	if err != nil {
		return err
	}
	if pane == "" {
		return nil
	}
	return l.EnqueuePaneMessage(pane, "manager", handNoticeText(task, seat, role, text), time.Now())
}

// handNoticeText is the notice one hand run's report queues: the writer's
// report names the next step, the reviewer's the details.
func handNoticeText(task, seat, role, text string) string {
	next := "Next: anjir2 continue " + task
	if role == "reviewer" {
		next = "Details: anjir2 show " + task
	}
	return fmt.Sprintf("anjir2: %s hand %s reported: %s. %s", task, seat, handNoticeLine(text), next)
}

// handNoticeLine is the first non-empty line of the report, cut to
// handNoticeRunes runes and marked with a trailing "…" when it is cut.
func handNoticeLine(text string) string {
	line := firstLine(text)
	cut := cutRunes(line, handNoticeRunes)
	if cut != line {
		cut += "…"
	}
	return cut
}
