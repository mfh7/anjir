package flow

import "context"

// timedOut reports whether the worker timeout of the wait has passed. Time the
// pane is blocked on a dialog does not count: it moves the deadline. The pane is
// read once per idleSample and when the deadline has passed, and the state read
// at the end of a stretch counts for all of it: a dialog that opens or closes
// between two reads is off by less than one stretch. A failed read, or one longer
// than idleSample, is not blocked. The deadline moves by at least one idleSample,
// which bounds the reads.
func (d Deps) timedOut(ctx context.Context, w watched, st *stallState) bool {
	now := d.clock()
	gap, expired := now.Sub(st.blockedRead), !now.Before(st.deadline)
	if w.pane == "" || !expired && gap < d.idleSample() {
		return expired
	}
	st.blockedRead = now
	ctx, cancel := context.WithTimeout(ctx, d.idleSample())
	defer cancel()
	if !d.paneBlocked(ctx, w) {
		return expired
	}
	st.deadline = st.deadline.Add(max(gap, d.idleSample()))
	return false
}
