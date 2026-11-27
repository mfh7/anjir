package loop

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/odd"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The odd mark is the hand-off of the design's "Run panes": the loop watchdog
// holds the pane tail and finds the odd behaviour, the flow guard owns the
// interrupt and the stop, so the loop writes a per-run mark the guard reads on
// its next tick (D-563, D-565):
//
//	odd-output <pane> <O1|O2|O3>: <what> [run:<id>] [dry-run]
//
// A mark is not a decision, a count or the end of an escalate episode. DEGEN1b2's
// flow guard reads it through the app with NewestOddMark; nothing here acts on it.

// oddWhat is the text a mark carries for a kind, as the design names it.
func oddWhat(kind string) (string, bool) {
	switch kind {
	case odd.Degenerate:
		return "degenerate output", true
	case odd.Cycling:
		return "cycling screen", true
	case odd.Frozen:
		return "frozen behind a timer", true
	}
	return "", false
}

// OddApplier is the executor side of the odd mark. The loop calls it once per
// tick with the sightings the observer reported on that tick.
type OddApplier interface {
	ApplyOdd(ctx context.Context, odd []OddSighting) error
}

var _ OddApplier = (*Executor)(nil)

// ApplyOdd writes one watchdog row per sighting, in the order the observer
// reported them, and nothing else: no prompt, key, notify, setting or decider
// call, in any mode. A sighting without a task or pane, or with an unknown kind,
// writes no row, so no row exists that the reader could not match. A failed
// write does not stop the later sightings; the errors come back joined.
func (e *Executor) ApplyOdd(_ context.Context, odd []OddSighting) error {
	var errs []error
	for _, sighting := range odd {
		what, known := oddWhat(sighting.Kind)
		if sighting.Task == "" || sighting.Pane == "" || !known {
			continue
		}
		line := withMarkers(fmt.Sprintf("%s %s %s: %s", watchdog.EventOdd, sighting.Pane, sighting.Kind, what), sighting.RunID, e.DryRun)
		if err := e.Recorder.AddEvent(sighting.Task, "watchdog", line); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", sighting.Task, sighting.Pane, err))
		}
	}
	return errors.Join(errs...)
}

// NewestOddMark returns the ID and kind of the newest odd mark of the pane, and
// false when the task has none. events is one task's rows in ledger order, as
// ledger.Events returns them. A row counts only when it is a watchdog row, has no
// dry-run marker, and its stripped line names exactly this pane and exactly one
// of the three kinds; any other row is passed over and older rows are still read.
// The dry-run skip is what keeps a dry-run mark from making DEGEN1b2's flow act.
func NewestOddMark(events []ledger.Event, pane string) (id int64, kind string, ok bool) {
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		if ev.Kind != "watchdog" || strings.Contains(ev.Line, watchdog.DryRunMarker) {
			continue
		}
		line := watchdog.StripMarkers(ev.Line)
		if got, found := eventPane(line, watchdog.EventOdd); !found || got != pane {
			continue
		}
		if k, found := oddMarkKind(line); found {
			return ev.ID, k, true
		}
	}
	return 0, "", false
}

// oddMarkKind reads the kind field of a mark line: the second field after the
// prefix, less its one trailing ":", and only when it is one of the three kinds.
func oddMarkKind(line string) (string, bool) {
	fields := strings.Fields(strings.TrimPrefix(line, watchdog.EventOdd))
	if len(fields) < 2 {
		return "", false
	}
	kind := strings.TrimSuffix(fields[1], ":")
	if _, known := oddWhat(kind); !known {
		return "", false
	}
	return kind, true
}
