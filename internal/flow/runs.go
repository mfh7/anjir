package flow

import (
	"errors"
	"fmt"
	"sort"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// runBook tracks the runs the flow opened and has not ended yet. Every run is
// ended exactly once: when the flow consumes the report that answers it, or, on
// any failure, by the single finalizer with the exit reason. A run that already
// ended is never rewritten, so a finished writer stays "done" when a later
// review step stops the task, and no run is left running after the task ends.
type runBook struct {
	l    *ledger.Ledger
	open map[int64]bool
}

// newRunBook returns an empty book over l; a nil ledger accepts no run.
func newRunBook(l *ledger.Ledger) *runBook {
	return &runBook{l: l, open: map[int64]bool{}}
}

// start opens a run with the ledger and remembers it as open.
func (b *runBook) start(task, role, harness, model, pane, actor string) (int64, error) {
	id, err := b.l.StartRun(task, role, harness, model, pane, actor)
	if err != nil {
		return 0, err
	}
	b.open[id] = true
	return id, nil
}

// startHome opens a run and records the Claude home its pane runs with, when
// it runs with one: the caller resolves once (runClaudeHome) and injects the
// same value into the pane command, so pane and record agree by construction;
// ledger.EndRun clears the record on every closer's path (WATCHHOME). A
// record failure never fails the flow: the gate misses that run and falls
// back, it never marks it wrongly.
func (b *runBook) startHome(task, role, harness, model, pane, actor, home string) (int64, error) {
	id, err := b.start(task, role, harness, model, pane, actor)
	if err != nil {
		return 0, err
	}
	if home != "" {
		_ = b.l.SetSetting(ledger.RunClaudeHomeKey(id), home)
	}
	return id, nil
}

// adopt remembers a run the flow did not start as open: a resume takes over the
// running run the ledger already holds instead of starting a new one, so the
// run keeps its id, harness, model, actor and start time.
func (b *runBook) adopt(id int64) {
	if id > 0 {
		b.open[id] = true
	}
}

// end ends an open run. An id that already ended, or that never started, is a
// no-op: the flow never ends the same run twice, so a run's status and ended
// time stay the ones of the moment that run finished.
func (b *runBook) end(id int64, status, reason string) error {
	if !b.open[id] {
		return nil
	}
	delete(b.open, id)
	if status == "done" {
		b.removeLoginRefused(id)
	}
	// EndRun clears the run's Claude-home record on every closer's path.
	return b.l.EndRun(id, status, reason)
}

// endAll ends every open run with the same status and reason, lowest id first,
// and joins the failures. It is the failure exit: a stop or a cancel ends every
// open run with its exit reason.
func (b *runBook) endAll(status, reason string) error {
	ids := make([]int64, 0, len(b.open))
	for id := range b.open {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var errs []error
	for _, id := range ids {
		if err := b.end(id, status, reason); err != nil {
			errs = append(errs, fmt.Errorf("end run %d: %w", id, err))
		}
	}
	return errors.Join(errs...)
}
