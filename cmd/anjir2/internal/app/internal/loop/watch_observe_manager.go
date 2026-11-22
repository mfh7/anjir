package loop

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/dialog"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// managerRead is what observeManager read about the manager pane this tick: ok
// is set when the pane is configured, exists and was read, and status is its
// herdr status then. The all-idle row (watch_allidle.go) reuses it, so the
// manager pane is not read a second time.
type managerRead struct {
	ok      bool
	status  string
	focused bool
}

// observeManager updates the manager idle row and returns whether the manager
// is idle now. The idle start is the first tick that saw it idle and is reset
// as soon as it is not idle.
func (o *Observer) observeManager(ctx context.Context, now time.Time, warnings *[]string) bool {
	if o.manager == nil {
		return false
	}
	o.managerRead = managerRead{}
	ps, configured, err := o.manager.State(ctx)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager pane: %v", err))
		o.managerIdleSince = time.Time{}
		return false
	}
	o.managerRead = managerRead{ok: configured && ps.Exists, status: ps.Status, focused: ps.Focused}
	if !configured || !ps.Exists || !herdr.WaitsForInput(ps.Status) {
		o.managerIdleSince = time.Time{}
		return false
	}
	if o.managerIdleSince.IsZero() {
		o.managerIdleSince = now
	}
	return true
}

// observeManagerDialog reads the dialog of the MANAGER pane (D-98). Nothing is
// read unless the manager pane is blocked: the screen tail is taken only then,
// the way a run is observed, and turned into a question with dialog.FromTail and
// no worktree. The manager dialog step never asks the architect pane for its
// state or its tail; the seat odd check (watch_odd_seat.go) reads both. A
// state error is a warning and reads as "not blocked"; an unreadable tail is
// reported to the executor, which fails closed.
func (o *Observer) observeManagerDialog(ctx context.Context, warnings *[]string) *ManagerDialog {
	if o.manager == nil || o.panes == nil {
		return nil
	}
	ps, configured, err := o.manager.State(ctx)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager dialog: %v", err))
		return nil
	}
	if !configured || !ps.Exists || ps.Status != "blocked" {
		return nil
	}
	pane, ok, err := o.manager.Pane()
	if err != nil || !ok || pane == "" {
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("manager dialog pane: %v", err))
		}
		return nil
	}
	tail, err := o.panes.Tail(ctx, pane, tailLines)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager dialog pane %s: %v", pane, err))
		return &ManagerDialog{Pane: pane, ReadErr: err.Error()}
	}
	q := dialog.FromTail(tail, "")
	return &ManagerDialog{Pane: pane, Question: q, TooLong: dialog.LastLines(tail, math.MaxInt32) != q.Text}
}

// observeOpenTasks counts the open tasks, warning instead of failing. The bool
// is false when the count is unknown (no source, or the read failed).
func (o *Observer) observeOpenTasks(warnings *[]string) (int, bool) {
	if o.tasks == nil {
		return 0, false
	}
	n, err := o.tasks.OpenTasks()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("open tasks: %v", err))
		return 0, false
	}
	return n, true
}

// observeFinished reads the newest finished task, the tasks still stopped and
// the finished task the manager was last nudged after (D-10). It fails closed:
// when the open-task count is unknown, or any read fails, the finished facts
// are empty so row (f) with no open task cannot nudge on a guess.
func (o *Observer) observeFinished(openOK bool, warnings *[]string) (FinishedTasks, string) {
	if o.tasks == nil {
		return FinishedTasks{}, ""
	}
	fin, err := o.tasks.Finished()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("newest finished task: %v", err))
		return FinishedTasks{}, ""
	}
	nudged, err := o.tasks.NudgedAfter()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-after: %v", err))
		return FinishedTasks{}, ""
	}
	if !openOK {
		return FinishedTasks{}, nudged
	}
	return fin, nudged
}
