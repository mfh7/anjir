package app

import (
	"context"
	"errors"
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

// planTask reads the marks of task id and plans its targets; the joined error
// carries the request read, the marks warning and the plan.
func planTask(l *ledger.Ledger, rp flow.Reaper, repo, id string) ([]proc.Proc, []string, error) {
	// An unreadable worktree still reaps the orphans of the scratch folder.
	_, worktree, _, reqErr := l.TaskRequest(id)
	marks, warn := flow.ReapMarks(repo, id, worktree)
	targets, err := flow.PlanReap(context.Background(), rp, "", marks)
	return targets, marks, errors.Join(reqErr, warn, err)
}

// stopAndLook stops the targets and looks again, returning the watchdog line.
func stopAndLook(rp flow.Reaper, targets []proc.Proc, marks []string, prior error) string {
	did := flow.StopReap(context.Background(), rp, targets)
	return flow.LookAgain(context.Background(), rp, targets, marks, prior, did)
}

// reapOrphans stops, before their scratch folders go, the orphans of the tasks
// ids (processes whose parent is gone, naming the scratch folder or worktree
// in their command line, or standing in that folder with a mark in their tree),
// whether the scratch folder is still there: after a crash the next clean reaps
// by marks with no folder. With more than one task one joint plan comes first: when it finds
// nothing to stop, the folders are not read again for each task. A task with
// targets is stopped, looked at again and its LookAgain line is printed; a task
// with no target is not looked at again and prints only what went wrong. It
// writes no event: clean and gc end no task. A failure never fails the close
// or the clean.
func (a *App) reapOrphans(l *ledger.Ledger, repo string, ids []string) {
	rp := a.reaper(nil)
	if rp == nil {
		return
	}
	if len(ids) > 1 {
		var all []string
		var notes [][]error
		for _, id := range ids {
			_, worktree, _, reqErr := l.TaskRequest(id)
			marks, warn := flow.ReapMarks(repo, id, worktree)
			all = append(all, marks...)
			notes = append(notes, []error{reqErr, warn})
		}
		targets, err := flow.PlanReap(context.Background(), rp, "", all)
		if len(targets) == 0 && (err == nil || reap.OnlyLeftAlone(err)) {
			for i, id := range ids {
				a.reapNote(id, notes[i]...)
			}
			a.reapNote("", err)
			return
		}
	}
	for _, id := range ids {
		targets, marks, prior := planTask(l, rp, repo, id)
		if len(targets) == 0 {
			a.reapNote(id, prior)
			continue
		}
		a.reapNote(id, errors.New(stopAndLook(rp, targets, marks, prior)))
	}
}

// reapEnded reaps at the end of one task: it plans, stops, looks again also
// when there was no target, writes the line as a watchdog event of the task
// and returns it. With no reaper it returns "" and writes no event. A failure
// of any step never fails the end; the line carries it.
func (a *App) reapEnded(l *ledger.Ledger, repo, id string) string {
	rp := a.reaper(nil)
	if rp == nil {
		return ""
	}
	targets, marks, prior := planTask(l, rp, repo, id)
	line := stopAndLook(rp, targets, marks, prior)
	_ = l.AddEvent(id, "watchdog", line)
	return line
}

// panePlan is one pane's plan before its close: its targets and the plan's
// error, kept as the prior of the look after the stop.
type panePlan struct {
	targets []proc.Proc
	err     error
}

// planPanes reads, before clean closes them, the process tree of each pane
// into that pane's own targets and keeps the plan's error beside them. A
// failure is one warning and is also the prior of the pane's look.
func (a *App) planPanes(ctx context.Context, rp flow.Reaper, panes []string, owner map[string]string) map[string]panePlan {
	plans := map[string]panePlan{}
	if rp == nil {
		return plans
	}
	for _, pn := range panes {
		targets, err := flow.PlanReap(ctx, rp, pn, nil)
		a.reapNote(owner[pn], err)
		plans[pn] = panePlan{targets: targets, err: err}
	}
	return plans
}

// stopPlans signals, after clean closed the panes, each closed pane's own
// targets once per pane, then looks again for each closed pane that had
// targets. All stops come before the looks because one task can have two
// panes: a look after the first stop would name the second pane's tree as
// still running although it is stopped next. A pane whose close failed is not
// signalled and not looked at: it is still live with its tree, and its orphans
// fall to the marks pass at a later close or clean.
func (a *App) stopPlans(l *ledger.Ledger, repo string, rp flow.Reaper, closed []string, owner map[string]string, plans map[string]panePlan) {
	did := make(map[string]error, len(closed))
	for _, pn := range closed {
		did[pn] = flow.StopReap(context.Background(), rp, plans[pn].targets)
	}
	for _, pn := range closed {
		if len(plans[pn].targets) == 0 {
			continue
		}
		id := owner[pn]
		_, worktree, _, reqErr := l.TaskRequest(id)
		marks, warn := flow.ReapMarks(repo, id, worktree)
		prior := errors.Join(plans[pn].err, reqErr, warn)
		line := flow.LookAgain(context.Background(), rp, plans[pn].targets, marks, prior, did[pn])
		a.reapNote(id, errors.New(line))
	}
}

// reapNote prints each of errs on stderr, one line each, starting with id
// when there is one; a plan over all tasks has none.
func (a *App) reapNote(id string, errs ...error) {
	prefix := "anjir2: "
	if id != "" {
		prefix = "anjir2: " + id + ": "
	}
	for _, e := range errs {
		if e != nil {
			fmt.Fprintln(a.stderr(), strings.ReplaceAll(prefix+e.Error(), "\n", "\n"+prefix))
		}
	}
}
