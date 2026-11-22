package board

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// landedLinePrefix starts the merge event line internal/flow writes when a
// task lands (internal/flow/land_merge.go:144).
const landedLinePrefix = "landed "

// landedToday counts the tasks that landed at or after local midnight of now
// in now's zone: the "merge" events whose line starts "landed ". It reads
// every task's events, not the newest 200 the Activity list keeps.
func landedToday(events map[string][]ledger.Event, now time.Time) int {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	n := 0
	for _, evs := range events {
		for _, ev := range evs {
			if ev.Kind != "merge" || !strings.HasPrefix(ev.Line, landedLinePrefix) {
				continue
			}
			if at := parseTime(ev.Time); !at.Before(midnight) {
				n++
			}
		}
	}
	return n
}
