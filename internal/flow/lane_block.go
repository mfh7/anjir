package flow

import (
	"context"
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

// laneClear is a lane whose stored provider block a fresh quota read cleared:
// the block and the percent that read reported.
type laneClear struct {
	block   laneBlock
	percent int
}

// lastLaneBlock reads the newest provider block of a harness and model; a test
// replaces it, as laneCapNotice is replaced.
var lastLaneBlock = func(l *ledger.Ledger, harness, model string) (time.Time, string, bool, error) {
	return l.LastLaneBlock(harness, model)
}

// laneBlocks returns the lanes of the given set whose provider blocked them
// less than laneBlockTTL ago, keyed by lane id. A lane blocked at exactly the
// TTL is tried again. A ledger read error skips no lane and prints one notice:
// the round then runs as it did before the block existed. The lane named by
// the command line with its decision is never part of the map: its block comes
// back as the second result instead, so the round can say it starts inside it.
// A lane inside its TTL whose fresh quota read (Deps.LaneQuota) reports more
// than 0 percent left comes back in the fourth result instead: the round says
// the block was cleared and uses the lane as free.
//
// A known limit: a provider can refuse while its window reads ok (D-693:
// chatgpt read 1 percent used while it answered "Subscription Sharing"); then
// the lane blocks again, a new block is recorded, and the round moves on as
// after any live block.
func (d Deps) laneBlocks(ctx context.Context, id string, lanes []Lane, named string) (map[string]laneBlock, laneBlock, bool, []laneClear) {
	var out map[string]laneBlock
	var namedBlock laneBlock
	var cleared []laneClear
	namedBlocked := false
	// A lane listed twice, as a stored alternative that is also the primary, is
	// read once: one quota read and one cleared line per lane.
	seen := make(map[string]bool, len(lanes))
	for _, l := range lanes {
		lid := laneID(l)
		if seen[lid] {
			continue
		}
		seen[lid] = true
		at, label, ok, err := lastLaneBlock(d.Ledger, l.Harness, l.Model)
		if err != nil {
			laneCapNotice(fmt.Sprintf("anjir2: read the provider blocks of the reviewer lanes of %s: %v; no lane is skipped", id, err))
			return nil, laneBlock{}, false, nil
		}
		if !ok || d.clock().Sub(at) >= laneBlockTTL {
			continue
		}
		block := laneBlock{lane: l, at: at, label: label}
		if d.LaneQuota != nil {
			if percent, readable := d.LaneQuota(ctx, l); readable {
				cleared = append(cleared, laneClear{block: block, percent: percent})
				continue
			}
		}
		if named != "" && lid == named {
			namedBlock, namedBlocked = block, true
			continue
		}
		if out == nil {
			out = make(map[string]laneBlock)
		}
		out[lid] = block
	}
	return out, namedBlock, namedBlocked, cleared
}

// skipLine is the lane event line of a lane a recent provider block skipped.
func skipLine(kind string, b laneBlock) string {
	return fmt.Sprintf("lane %s %s skipped: provider blocked at %s (%s)",
		kind, laneName(b.lane.Harness, b.lane.Model), b.at.UTC().Format(time.RFC3339), b.label)
}

// clearedLine is the lane event line of a lane whose stored provider block a
// fresh quota read cleared.
func clearedLine(kind string, c laneClear) string {
	return fmt.Sprintf("lane %s %s block of %s cleared: quota reads %d percent left",
		kind, laneName(c.block.lane.Harness, c.block.lane.Model), c.block.at.UTC().Format(time.RFC3339), c.percent)
}

// switchLine is the lane event line of a round that moves to the next lane
// after a provider block.
func switchLine(kind string, from, to Lane, label string) string {
	return fmt.Sprintf("lane %s %s -> %s: provider blocked (%s)",
		kind, laneName(from.Harness, from.Model), laneName(to.Harness, to.Model), label)
}

// namedLine is the lane event line of a lane the command line named with its
// decision, started inside its own provider block.
func namedLine(kind string, b laneBlock, by string) string {
	return fmt.Sprintf("lane %s %s started inside the provider block of %s (%s): named by %s",
		kind, laneName(b.lane.Harness, b.lane.Model), b.at.UTC().Format(time.RFC3339), b.label, by)
}

// noLaneStartedPrefix opens the stop line of a round in which no reviewer lane
// started; the count of used continues leaves such a continue out.
const noLaneStartedPrefix = "no reviewer lane started: "

// noLaneStartedReason is the stop line of a round in which no reviewer lane
// started: one "skipped by" part per blocked lane, in request order, the
// alternatives the cap or a window left unpicked, and the reason no split
// helped when the round weighed one.
func noLaneStartedReason(primary Lane, alts []Lane, blocks map[string]laneBlock, noSplit string) string {
	blocked, free := partitionLanes(append([]Lane{primary}, alts...), blocks)
	parts := make([]string, len(blocked))
	for i, l := range blocked {
		b := blocks[laneID(l)]
		parts[i] = fmt.Sprintf("%s skipped by the provider block of %s (%s)",
			laneName(l.Harness, l.Model), b.at.UTC().Format(time.RFC3339), b.label)
	}
	reason := noLaneStartedPrefix + strings.Join(parts, ", ")
	if len(free) > 0 {
		reason += "; not picked: " + laneNames(free) + " (changed-line cap or not_during)"
	}
	return reason + noSplitPart(noSplit) + "; worktree kept"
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
