package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// Clean closes the panes of finished tasks (status done, stopped or closed) that are
// still open, so keep_panes runs can be tidied up later, removes the scratch
// folders of done and closed tasks that a run left behind, and removes the
// worktrees and branches of those tasks where a close did not (stage 2 of
// GitHub #45, the same rails as the close, after the pane trees stopped). A stopped task keeps
// its scratch folder: it is the agents' TMPDIR, held for a continue. A ready
// task is skipped entirely: its panes, worktree and scratch folder are kept for
// the apply stage. With
// taskID set, only that task's panes are closed; an unknown task ID is an
// error. Panes of tasks that are open, working or in review are never touched,
// and the pane and scratch folder of a hand run that still runs are kept. A pane
// herdr no longer knows about (pane not found) is counted as already gone,
// not an error. After closing, the column of the closed panes is rebalanced
// once on a pane that is still there, when one can be found. It returns how
// many panes it closed.
func (a *App) Clean(ctx context.Context, repo, taskID string) (int, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()

	var tasks []ledger.Task
	if taskID != "" {
		t, err := l.Task(taskID)
		if err != nil {
			return 0, err
		}
		tasks = []ledger.Task{t}
	} else {
		if tasks, err = l.Tasks(); err != nil {
			return 0, err
		}
	}

	closing := map[string]bool{}
	kept := map[string]bool{}
	owner := map[string]string{} // pane -> task, for the reap of its tree
	var panes []string
	var finished []string
	for _, t := range tasks {
		if t.Status != "done" && t.Status != "stopped" && t.Status != "closed" {
			continue
		}
		runs, err := l.Runs(t.ID)
		if err != nil {
			return 0, err
		}
		handRunning := false
		for _, r := range runs {
			if r.Origin == ledger.OriginHand && r.Status == "running" {
				handRunning = true
				if r.Pane != "" {
					kept[r.Pane] = true
					fmt.Fprintf(a.stderr(), "kept pane %s: hand run of %s still running (anjir2 close %s ends it)\n", r.Pane, r.Role, t.ID)
				}
				continue
			}
			if r.Pane != "" && !closing[r.Pane] && !kept[r.Pane] {
				closing[r.Pane] = true
				panes = append(panes, r.Pane)
				owner[r.Pane] = t.ID
			}
		}
		if !handRunning && (t.Status == "done" || t.Status == "closed") {
			finished = append(finished, t.ID)
		}
	}
	// Every done or closed task's orphans are reaped, folder or not: after a
	// crash the marks pass still works without a folder.
	a.reapOrphans(l, repo, finished)
	a.removeFinishedScratch(repo, finished)
	if len(panes) == 0 {
		a.removeFinishedWorktrees(l, repo, finished, nil)
		return 0, nil
	}

	c := a.herdrClient(repo)
	keep := a.remainingPane(ctx, panes, closing)
	// Each pane's tree is read before the close and signalled after it.
	rp := a.reaper(c)
	plans := a.planPanes(ctx, rp, panes, owner)
	closed := 0
	var closedPanes []string
	var errs []error
	live := map[string]bool{} // a failed close leaves its pane tree up
	for _, pn := range panes {
		if err := c.ClosePane(ctx, pn); err == nil {
			closed++
			closedPanes = append(closedPanes, pn)
		} else if !isPaneNotFound(err) {
			errs = append(errs, err)
			live[owner[pn]] = true
		}
	}
	if keep != "" {
		_ = c.Rebalance(ctx, keep) // a failed rebalance must not fail the clean
	}
	a.stopPlans(l, repo, rp, closedPanes, owner, plans)
	a.removeFinishedWorktrees(l, repo, finished, live)
	return closed, errors.Join(errs...)
}

// removeFinishedWorktrees removes the leftover worktrees and branches of the
// finished tasks after their pane trees stopped, so no task process holds a
// removed folder; the rails and warnings are removeTicketWork's.
func (a *App) removeFinishedWorktrees(l *ledger.Ledger, repo string, ids []string, live map[string]bool) {
	for _, id := range ids {
		if !live[id] {
			a.removeTicketWork(l, repo, id)
		}
	}
}

// removeFinishedScratch removes the scratch folders of done and closed tasks
// that were left behind: a run that lands removes its own folder, while a
// stopped run keeps it until close removes it. The watchdog may remove an
// eligible one (stopped_scratch_days). Clean itself leaves the folders of open
// and stopped tasks alone; each removal is limited to its folder (scratch.Remove
// checks it). A failure is one warning on stderr and never fails the clean.
func (a *App) removeFinishedScratch(repo string, ids []string) {
	for _, id := range ids {
		if err := scratch.Remove(repo, id); err != nil {
			fmt.Fprintf(a.stderr(), "anjir2: warning: scratch dir of %s not removed: %v\n", id, err)
		}
	}
}

// isPaneNotFound reports whether err is herdr saying the pane is already
// gone: the close may carry pane_not_found or the plain words.
func isPaneNotFound(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "not_found") || strings.Contains(msg, "not found")
}

// remainingPane reads the tab layout through a pane that is about to close
// and returns a pane of that tab that Clean does not close, for the one
// rebalance afterwards. Any failure, including the pane already being gone,
// returns an empty string and no error.
func (a *App) remainingPane(ctx context.Context, panes []string, closing map[string]bool) string {
	r := a.opts.Herdr
	if r == nil {
		r = herdr.NewRunner(a.opts.HerdrBin)
	}
	out, err := r.Run(ctx, "pane", "layout", "--pane", panes[0])
	if err != nil {
		return ""
	}
	var reply struct {
		Result struct {
			Layout struct {
				Panes []struct {
					ID string `json:"pane_id"`
				} `json:"panes"`
			} `json:"layout"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &reply) != nil {
		return ""
	}
	for _, p := range reply.Result.Layout.Panes {
		if p.ID != "" && !closing[p.ID] {
			return p.ID
		}
	}
	return ""
}
