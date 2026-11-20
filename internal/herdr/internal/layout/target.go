package layout

// MinOtherRows is the least height every pane of a column keeps when the top
// pane asks for its floor: above that, the top pane's floor is reduced.
const MinOtherRows = 5

// paneTargets returns the height target of each pane of one column, top pane
// first, rounded to the nearest row, and the least height the first pane must
// keep (zero when no floor applies). topFloor is a least height for the first
// pane: when the equal share is smaller, the first pane's target becomes
// min(topFloor, total-MinOtherRows*(n-1)), so every other pane keeps at least
// MinOtherRows rows, and the rest of the column is shared equally. A zero
// floor, a single pane and a column too short for the floor all give the equal
// share.
func paneTargets(heights []int, topFloor int) (targets []int, topMin int) {
	n := len(heights)
	if n == 0 {
		return nil, 0
	}
	total := 0
	for _, h := range heights {
		total += h
	}
	if topFloor > 0 && n > 1 {
		floor := min(topFloor, total-MinOtherRows*(n-1))
		if floor > total/n {
			topMin = floor
		}
	}
	targets = make([]int, n)
	if topMin > 0 {
		targets[0] = topMin
		rest, m := total-topMin, n-1
		prev := topMin
		for i := 1; i < n; i++ {
			cum := topMin + (rest*i+m/2)/m
			targets[i], prev = cum-prev, cum
		}
		return targets, topMin
	}
	prev := 0
	for i := 0; i < n; i++ {
		cum := (total*(i+1) + n/2) / n
		targets[i], prev = cum-prev, cum
	}
	return targets, 0
}

// heightsSettled reports whether heights may stop moving toward targets. The
// one-row tolerance is rounding: targets within one row of each other are an
// equal share, and an equal column keeps every pair of panes within one row, as
// Rebalance always did. A column with a floor keeps two hard minima that the
// tolerance never crosses: the first pane keeps topMin rows and every other
// pane keeps MinOtherRows rows.
func heightsSettled(heights, targets []int, topMin int) bool {
	if len(heights) == 0 || len(targets) == 0 {
		return true
	}
	if topMin > 0 {
		if heights[0] < topMin {
			return false
		}
		for _, h := range heights[1:] {
			if h < MinOtherRows {
				return false
			}
		}
	}
	loT, hiT := targets[0], targets[0]
	for _, t := range targets {
		loT, hiT = min(loT, t), max(hiT, t)
	}
	if hiT-loT <= 1 {
		lo, hi := heights[0], heights[0]
		for _, h := range heights {
			lo, hi = min(lo, h), max(hi, h)
		}
		return hi-lo <= 1
	}
	for i, h := range heights {
		if abs(h-targets[i]) > 1 {
			return false
		}
	}
	return true
}
