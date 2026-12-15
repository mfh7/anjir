package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
)

// reaper is Opts.Reap, else the real reaper over hc's pane process (hc may be
// nil: no pane tree), else nil when Opts.Herdr is a test fake.
func (a *App) reaper(hc *herdr.Owned) flow.Reaper {
	if a.opts.Reap != nil {
		return a.opts.Reap
	}
	if a.opts.Herdr != nil {
		return nil
	}
	rp := &reap.Reaper{Ops: reap.Real(), Self: os.Getpid()}
	if hc != nil {
		rp.PanePID = func(ctx context.Context, pane string) (int, error) {
			info, err := hc.ProcessInfo(ctx, pane)
			return info.ShellPID, err
		}
	}
	return rp
}

// reapOrphans stops, before their scratch folders go, the orphans of the tasks
// ids (ppid 1, naming the scratch folder or worktree), whether the scratch
// folder is still there: after a crash the next clean reaps by marks with no
// folder. What it did and each failure are lines on stderr; they never fail
// the close or the clean.
func (a *App) reapOrphans(l *ledger.Ledger, repo string, ids []string) {
	rp := a.reaper(nil)
	if rp == nil {
		return
	}
	for _, id := range ids {
		// An unreadable worktree still reaps the orphans of the scratch folder.
		_, worktree, _, reqErr := l.TaskRequest(id)
		marks, warn := flow.ReapMarks(repo, id, worktree)
		targets, err := flow.PlanReap(context.Background(), rp, "", marks)
		a.reapNote(id, reqErr, warn, err, flow.StopReap(context.Background(), rp, targets))
	}
}

// planPanes reads, before clean closes them, the process tree of each pane
// into that pane's own targets. A failure is one warning.
func (a *App) planPanes(ctx context.Context, rp flow.Reaper, panes []string, owner map[string]string) map[string][]proc.Proc {
	plans := map[string][]proc.Proc{}
	if rp == nil {
		return plans
	}
	for _, pn := range panes {
		targets, err := flow.PlanReap(ctx, rp, pn, nil)
		a.reapNote(owner[pn], err)
		plans[pn] = targets
	}
	return plans
}

// stopPlans signals, after clean closed the panes, each closed pane's own
// targets, once per pane. A pane whose close failed is not signalled: it is
// still live with its tree, and its orphans fall to the marks pass at a later
// close or clean.
func (a *App) stopPlans(rp flow.Reaper, closed []string, owner map[string]string, plans map[string][]proc.Proc) {
	for _, pn := range closed {
		a.reapNote(owner[pn], flow.StopReap(context.Background(), rp, plans[pn]))
	}
}

// reapNote prints each of errs of task id on stderr, one line each: a failed
// plan (flow.PlanReap) and what the stop did (flow.StopReap).
func (a *App) reapNote(id string, errs ...error) {
	for _, e := range errs {
		if e != nil {
			fmt.Fprintln(a.stderr(), strings.ReplaceAll("anjir2: "+id+": "+e.Error(), "\n", "\nanjir2: "+id+": "))
		}
	}
}
