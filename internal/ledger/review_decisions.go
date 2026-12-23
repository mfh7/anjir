package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// ReviewDecisionLine returns the review-decision event line "D-12,D-13 by <from>".
func ReviewDecisionLine(ids []int64, from string) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = "D-" + strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",") + " by " + from
}

// ReviewDecisionIDs returns the ids of every review-decision event in event
// order, each once. A line it cannot parse is an error that quotes the line;
// the ids end at the first " by ".
func ReviewDecisionIDs(events []Event) ([]int64, error) {
	var ids []int64
	seen := map[int64]bool{}
	for _, e := range events {
		if e.Kind != "review-decision" {
			continue
		}
		list, _, ok := strings.Cut(e.Line, " by ")
		if !ok {
			return nil, fmt.Errorf("review-decision event %d line %q has no \" by \"", e.ID, e.Line)
		}
		for _, part := range strings.Split(list, ",") {
			num, cut := strings.CutPrefix(part, "D-")
			id, err := strconv.ParseInt(num, 10, 64)
			if !cut || err != nil || id < 1 {
				return nil, fmt.Errorf("review-decision event %d line %q: %q is not a decision id like D-3", e.ID, e.Line, part)
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}
