package quota

import (
	"errors"
	"fmt"
	"math"
)

// Left is the percent left of one credential, from the highest used percent
// of its windows: 100 minus that percent, rounded up so a partly used window
// never looks fuller than it is. stale reports that a window is a rollout
// reading. A window with an unknown or expired state makes the credential
// unreadable.
func Left(lines []Line) (Reading, bool, error) {
	if len(lines) == 0 {
		return Reading{}, false, errors.New("no quota window")
	}
	stale := false
	maxUsed := 0.0
	best := -1
	for i := range lines {
		l := lines[i]
		if l.State == "unknown" || l.State == "expired" {
			return Reading{}, false, fmt.Errorf("quota window %s is %s", l.Window, l.State)
		}
		if l.State == "stale" {
			stale = true
		}
		used, err := usedPercent(l)
		if err != nil {
			return Reading{}, false, err
		}
		switch {
		case best < 0 || used > maxUsed:
			maxUsed = used
			best = i
		case used == maxUsed:
			best = tieWinner(lines[best], l, best, i)
		}
	}
	percent := int(math.Ceil(100 - maxUsed))
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	r := Reading{Percent: percent, Stale: stale}
	if !lines[best].Resets.IsZero() {
		r.Reset = lines[best].Resets
		r.HasReset = true
	}
	return r, stale, nil
}

// tieWinner picks the tied line that decides the reading's reset time. A
// line with no reset wins, because nothing can promise a refill time;
// otherwise the later reset wins, since a lane is free only when every tied
// window has reset. prevIdx and curIdx index the tied lines.
func tieWinner(prev, cur Line, prevIdx, curIdx int) int {
	if cur.Resets.IsZero() {
		return curIdx
	}
	if prev.Resets.IsZero() {
		return prevIdx
	}
	if cur.Resets.After(prev.Resets) {
		return curIdx
	}
	return prevIdx
}

// usedPercent is the used percent of one line: its own percent when the
// reading has one, else used out of limit.
func usedPercent(l Line) (float64, error) {
	if l.HasUsedPct {
		return l.UsedPct, nil
	}
	if l.HasUsed && l.Limit > 0 {
		return float64(l.Used) * 100 / float64(l.Limit), nil
	}
	return 0, fmt.Errorf("quota window %s has no used percent", l.Window)
}
