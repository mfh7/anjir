package app

import (
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// oddOutputSource is the flow's source of a pane's newest odd-output mark: the
// loop watchdog writes the mark under the task, and the loop's reader picks the
// newest mark of the exact pane (DEGEN1). A ledger read error reaches the guard,
// which acts on no tick it cannot read. A nil ledger answers no mark, so a
// caller without one leaves the flow's odd check off.
func oddOutputSource(l *ledger.Ledger) func(task, pane string) (flow.OddMark, bool, error) {
	return func(task, pane string) (flow.OddMark, bool, error) {
		if l == nil {
			return flow.OddMark{}, false, nil
		}
		events, err := l.Events(task)
		if err != nil {
			return flow.OddMark{}, false, err
		}
		id, kind, ok := loop.NewestOddMark(events, pane)
		if !ok {
			return flow.OddMark{}, false, nil
		}
		return flow.OddMark{ID: id, Kind: kind}, true, nil
	}
}
