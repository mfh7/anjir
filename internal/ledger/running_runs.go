package ledger

import (
	"fmt"
	"time"
)

// RunningRun is one run the ledger still records as running: the run's id,
// the task it belongs to, its seat, harness and pane, and when it started.
type RunningRun struct {
	ID      int64
	Task    string
	Role    string
	Harness string
	Pane    string
	Started time.Time
}

// RunningRuns returns every run whose status is still "running", ordered by
// run id. A run that ended, whatever its status, is not returned: the watchdog
// only watches live runs. A run whose started_at does not parse as RFC3339Nano
// is returned with Started set to the zero time; other runs are returned
// normally. Query, scan, and iteration errors are still returned as errors.
func (l *Ledger) RunningRuns() ([]RunningRun, error) {
	rows, err := l.db.Query(
		"SELECT id, task, role, harness, pane, started_at FROM runs WHERE status = 'running' ORDER BY id",
	)
	if err != nil {
		return nil, fmt.Errorf("query running runs: %w", err)
	}
	defer rows.Close()

	var runs []RunningRun
	for rows.Next() {
		var r RunningRun
		var started string
		if err := rows.Scan(&r.ID, &r.Task, &r.Role, &r.Harness, &r.Pane, &started); err != nil {
			return nil, fmt.Errorf("scan running run: %w", err)
		}
		t, err := time.Parse(time.RFC3339Nano, started)
		if err != nil {
			// started_at does not parse: return this run with a zero Started
			// time. The watchdog treats a zero StartedAt as unknown and fails
			// closed (row a never relaunches that run).
			t = time.Time{}
		}
		r.Started = t
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate running runs: %w", err)
	}
	return runs, nil
}
