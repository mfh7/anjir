package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// handPaneCloseTimeout bounds one herdr close of a hand pane, with the layout
// read and the rebalance that ClosePane does around it: a herdr that hangs
// costs one close at most this long, then one warning. A variable so a test
// shortens it.
var handPaneCloseTimeout = 10 * time.Second

// closeHandPane closes one hand pane under handPaneCloseTimeout.
func closeHandPane(hc *herdr.Owned, pane string) error {
	ctx, cancel := context.WithTimeout(context.Background(), handPaneCloseTimeout)
	defer cancel()
	return hc.ClosePane(ctx, pane)
}

// handPaneGone reports whether a close failed because herdr no longer knows
// the pane: herdr's error code pane_not_found, the marker PaneState reads. A
// missing herdr binary ("executable file not found") or a herdr that does not
// answer carries no such code, so it stays a warning.
func handPaneGone(err error) bool {
	return strings.Contains(err.Error(), "pane_not_found")
}

// closeHandPanes closes the panes of the ended hand runs of task once the task
// is closed or landed (GitHub #11): a hand run that reported or stopped leaves
// its pane open until then. A run still running keeps its pane, and a run a
// close ended as "closed" had its pane closed by endHandRuns. A pane herdr no
// longer knows is skipped; any other herdr failure, a timeout included, and a
// failed run read is one warning and never fails the command.
func (a *App) closeHandPanes(l *ledger.Ledger, repo, task string) {
	runs, err := l.Runs(task)
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: warning: hand panes of %s not closed: %v\n", task, err)
		return
	}
	var hc *herdr.Owned
	seen := map[string]bool{}
	for _, r := range runs {
		if r.Origin != ledger.OriginHand || r.Pane == "" || seen[r.Pane] ||
			r.Status == "running" || r.Status == "closed" {
			continue
		}
		seen[r.Pane] = true
		if hc == nil {
			hc = a.herdrClient(repo)
		}
		if err := closeHandPane(hc, r.Pane); err != nil && !handPaneGone(err) {
			fmt.Fprintf(a.stderr(), "anjir2: warning: close pane %s (hand run of %s): %v\n", r.Pane, task, err)
		}
	}
}

// closeLandedHandPanes closes the hand panes of task when a continue or a
// resume left it done.
func (a *App) closeLandedHandPanes(l *ledger.Ledger, repo, task string) {
	t, err := l.Task(task)
	if err != nil || t.Status != "done" {
		return
	}
	a.closeHandPanes(l, repo, task)
}
