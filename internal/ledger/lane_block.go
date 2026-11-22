package ledger

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// laneBlockPrefix starts the run reason a provider block leaves behind; the
// block's own label follows it.
const laneBlockPrefix = "provider blocked: "

// LastLaneBlock returns the newest run of a harness and model, in any task and
// role, that a provider block stopped, unless a run of the same harness and
// model with a higher id ended "done". at is when that run ended, in UTC, and
// label is the reason without its prefix; ok is false when no run of the lane
// is blocked.
func (l *Ledger) LastLaneBlock(harness, model string) (at time.Time, label string, ok bool, err error) {
	rows, err := l.db.Query(
		"SELECT status, ended_at, reason FROM runs WHERE harness = ? AND model = ? ORDER BY id DESC",
		harness, model,
	)
	if err != nil {
		return time.Time{}, "", false, fmt.Errorf("read the last lane block: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var status string
		var endedAt, reason sql.NullString
		if err := rows.Scan(&status, &endedAt, &reason); err != nil {
			return time.Time{}, "", false, fmt.Errorf("read the last lane block: %w", err)
		}
		// A done run after the block means the lane works again: the block is
		// cleared, whatever ended before it.
		if status == "done" {
			return time.Time{}, "", false, nil
		}
		if status != "stopped" || !strings.HasPrefix(reason.String, laneBlockPrefix) {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, endedAt.String)
		if err != nil {
			return time.Time{}, "", false, fmt.Errorf("read the last lane block: %w", err)
		}
		return t.UTC(), strings.TrimPrefix(reason.String, laneBlockPrefix), true, nil
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, "", false, fmt.Errorf("read the last lane block: %w", err)
	}
	return time.Time{}, "", false, nil
}
