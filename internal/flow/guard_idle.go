package flow

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// The idle rule is the pane rule of a reviewer wait with no activity source
// (Deps.ReviewerIdleStall): a pane that waits for input with no report is a
// stall, a pane that runs a command is working and is never cut. A pane herdr
// does not know, a pane with no agent (the empty shell a crash leaves) and an
// unreadable pane take no action.

// idleSample bounds how often the idle rule reads the reviewer pane: a tenth of
// the stall bound, at most 30 seconds.
func (d Deps) idleSample() time.Duration {
	return min(30*time.Second, d.stallAfter()/10)
}

// checkIdle reads the reviewer pane at most once per idleSample and acts only on
// the tick that read it: between samples the wait holds no fresh pane state and
// takes no action, and an invalid read keeps the idle stretch without acting on
// it. The stretch starts at the first idle sample and counts from the later of
// idleSince and the wait's mark, so the interrupt restarts it.
func (d Deps) checkIdle(ctx context.Context, w watched, st *stallState, role string) (text string, got bool, err error) {
	now := d.clock()
	if !st.idleRead.IsZero() && now.Sub(st.idleRead) < d.idleSample() {
		return "", false, nil
	}
	st.idleRead = now
	ps, psErr := d.Herdr.PaneState(ctx, w.pane)
	if psErr != nil || !ps.Exists || !ps.HasAgent {
		return "", false, nil // the pane says nothing: the stretch is kept, nothing acts
	}
	if !herdr.WaitsForInput(ps.Status) {
		st.idleSince = time.Time{}
		return "", false, nil
	}
	if st.idleSince.IsZero() {
		st.idleSince = now
	}
	from := st.idleSince
	if st.mark.After(from) {
		from = st.mark
	}
	if now.Sub(from) <= d.stallAfter() {
		return "", false, nil
	}
	return d.idleAction(ctx, w, st, role)
}

// idleAction acts on an idle stretch past the stall bound. A filed report wins.
// The first action of the wait is the stall action; a later one, whatever the
// wait spent its first one on, writes the stop note and returns an outside
// stallError: a lane that goes quiet is the lane's problem, not the change's.
func (d Deps) idleAction(ctx context.Context, w watched, st *stallState, role string) (text string, got bool, err error) {
	if st.stalls == 0 {
		return d.stallAction(ctx, w, st, role, d.stallAfter(), "")
	}
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, nil
	}
	if err := w.note("watchdog", "reviewer idle twice: ending the round"); err != nil {
		return "", false, err
	}
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, nil
	}
	return "", false, outside(stallError{after: d.stallAfter(), idle: true})
}
