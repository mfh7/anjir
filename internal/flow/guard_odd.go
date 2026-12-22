package flow

import (
	"context"
	"fmt"
)

// The odd-output rule is the flow half of DEGEN1: the loop watchdog looks at
// WHAT each run pane shows (D-563, "masukkan ke watchdog untuk cek prilaku aneh
// di setiap pane") and writes a mark per odd stretch; this guard reads that mark
// while it waits for the agent's report and acts on it. The loop writes and the
// app reads for the flow through Deps.OddOutput, so this package imports no loop
// code.
//
// The first mark a wait reads is only a baseline, so a mark of an earlier wait
// in the same pane (the fix round reuses the writer's pane) never acts. A mark
// newer than the baseline is one action, the stall action: interrupt the agent
// and ask it to continue. A second action in the same wait stops the task with
// cause outside; the worktree and the scratch folder are kept, so `anjir2
// continue T-n` takes the task again. The check runs before the guard-off check
// (D-617): a harness whose activity cannot be read still has a pane to look at.
//
// Known false positive: a Claude Code agent in a hidden think over five minutes
// shows only a line like "✻ Thinking… (5m 12s · ↓ 3.4k tokens)"; with the
// digits masked that screen does not change, so the observer marks O3 and this
// rule interrupts the agent once with the continue prompt. That is the whole
// cost: a first action never stops the task, and a stop needs a second odd
// stretch or a stall in the same wait (the detector resets after each count).

// OddMark is the newest odd-output mark the loop watchdog wrote for a pane: the
// ledger row id of the mark and its kind, O1 (degenerate output), O2 (cycling
// screen) or O3 (frozen behind a timer).
type OddMark struct {
	ID   int64
	Kind string
}

// checkOdd runs as the first step of a guard tick of a wait that has an odd
// source and a pane. The first readable answer of the wait is the baseline and
// does nothing. After it, a mark with an id above the baseline's sets the
// baseline and takes the odd action (oddAction); acted tells checkStall to
// return its result and skip the rest of the tick. An answer without a mark does
// nothing, and a source error takes no action and is not the baseline, so the
// next readable answer is.
func (d Deps) checkOdd(ctx context.Context, w watched, st *stallState, role string) (text string, got, acted bool, err error) {
	mark, ok, err := d.OddOutput(w.id, w.pane)
	if err != nil {
		return "", false, false, nil
	}
	if !st.oddKnown {
		st.oddKnown = true
		if ok {
			st.oddID = mark.ID
		}
		return "", false, false, nil
	}
	if !ok || mark.ID <= st.oddID {
		return "", false, false, nil
	}
	st.oddID = mark.ID
	if d.paneBlocked(ctx, w) {
		return "", false, false, nil
	}
	text, got, err = d.oddAction(ctx, w, st, role, mark.Kind)
	return text, got, true, err
}

// oddAction acts on a mark newer than the wait's baseline. A filed report wins
// over it, as it wins over every stall action. The first action of the wait
// counts as its stall, interrupts the agent and asks it to continue, and marks
// the wait as an outside one, so a later plain stall still ends outside. A
// second action writes the stop note and returns an outside stallError naming
// the kind; the task stops, the worktree stays.
func (d Deps) oddAction(ctx context.Context, w watched, st *stallState, role, kind string) (text string, got bool, err error) {
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, nil
	}
	if st.stalls > 0 {
		note := fmt.Sprintf("odd output (%s) after the interrupt: stopping", kind)
		if st.oddActed {
			note = "odd output twice: stopping"
		}
		if err := w.note("watchdog", note); err != nil {
			return "", false, err
		}
		if text, ok := d.pendingReport(ctx, w.id, role); ok {
			return text, true, nil
		}
		return "", false, outside(stallError{odd: kind})
	}
	st.stalls++
	st.afterOutside = true
	st.oddActed = true
	if err := w.note("watchdog", fmt.Sprintf("odd output (%s): interrupted the agent and asked it to continue", kind)); err != nil {
		return "", false, err
	}
	return d.interruptAndResume(ctx, w, st, role)
}
