package flow

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// laneBlockTTL is how long a lane whose provider blocked it is skipped before
// the flow tries it again.
const laneBlockTTL = 6 * time.Hour

// laneBlock is a lane skipped because its provider blocked it less than
// laneBlockTTL ago: the lane, when the block ended and its label.
type laneBlock struct {
	lane  Lane
	at    time.Time
	label string
}

// lastLaneBlock reads the newest provider block of a harness and model; a test
// replaces it, as laneCapNotice is replaced.
var lastLaneBlock = func(l *ledger.Ledger, harness, model string) (time.Time, string, bool, error) {
	return l.LastLaneBlock(harness, model)
}

// laneBlocks returns the lanes of the given set whose provider blocked them
// less than laneBlockTTL ago, keyed by lane id. A lane blocked at exactly the
// TTL is tried again. A ledger read error skips no lane and prints one notice:
// the round then runs as it did before the block existed.
func (d Deps) laneBlocks(id string, lanes []Lane) map[string]laneBlock {
	var out map[string]laneBlock
	for _, l := range lanes {
		at, label, ok, err := lastLaneBlock(d.Ledger, l.Harness, l.Model)
		if err != nil {
			laneCapNotice(fmt.Sprintf("anjir2: read the provider blocks of the reviewer lanes of %s: %v; no lane is skipped", id, err))
			return nil
		}
		if !ok || d.clock().Sub(at) >= laneBlockTTL {
			continue
		}
		if out == nil {
			out = make(map[string]laneBlock)
		}
		out[laneID(l)] = laneBlock{lane: l, at: at, label: label}
	}
	return out
}

// skipLine is the lane event line of a lane a recent provider block skipped.
func skipLine(kind string, b laneBlock) string {
	return fmt.Sprintf("lane %s %s skipped: provider blocked at %s (%s)",
		kind, laneName(b.lane.Harness, b.lane.Model), b.at.UTC().Format(time.RFC3339), b.label)
}

// switchLine is the lane event line of a round that moves to the next lane
// after a provider block.
func switchLine(kind string, from, to Lane, label string) string {
	return fmt.Sprintf("lane %s %s -> %s: provider blocked (%s)",
		kind, laneName(from.Harness, from.Model), laneName(to.Harness, to.Model), label)
}

// partitionLanes splits the given lanes, in order, into the ones a recent
// provider block covers and the ones it leaves free.
func partitionLanes(lanes []Lane, blocks map[string]laneBlock) (blocked, free []Lane) {
	for _, l := range lanes {
		if _, ok := blocks[laneID(l)]; ok {
			blocked = append(blocked, l)
			continue
		}
		free = append(free, l)
	}
	return blocked, free
}

// skippedSuffix names the lanes a recent provider block skipped, for a stop
// line; "" when no lane was skipped.
func skippedSuffix(skipped []Lane) string {
	if len(skipped) == 0 {
		return ""
	}
	return "; skipped: " + laneNames(skipped)
}

// noteSkipsBetween writes one skip line for every blocked alternative that
// lies after index from and before index to of the request's alternatives, so
// a lane passed over gets one line per round and no more.
func noteSkipsBetween(alts []Lane, from, to int, blocks map[string]laneBlock, noteSkip func(laneBlock) error) error {
	if to < 0 {
		return nil
	}
	for i := from + 1; i < to && i < len(alts); i++ {
		b, blocked := blocks[laneID(alts[i])]
		if !blocked {
			continue
		}
		if err := noteSkip(b); err != nil {
			return err
		}
	}
	return nil
}

// laneIndexOf returns a lane's position in alts, or -1 when it is not one of
// them (the primary, or a lane the request does not list).
func laneIndexOf(alts []Lane, l Lane) int {
	for i, alt := range alts {
		if laneID(alt) == laneID(l) {
			return i
		}
	}
	return -1
}

// laneNames renders lanes as harness/model, comma separated.
func laneNames(lanes []Lane) string {
	names := make([]string, len(lanes))
	for i, l := range lanes {
		names[i] = laneName(l.Harness, l.Model)
	}
	return strings.Join(names, ", ")
}
