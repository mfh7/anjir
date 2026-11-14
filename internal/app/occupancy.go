package app

import (
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/occupancy"
)

// Occupancy returns the occupancy data for a repository: one row per (seat, model)
// pair, aggregated from the ledger's tasks, runs and events.
func (a *App) Occupancy(repo string) ([]occupancy.Row, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return occupancyOf(l)
}

// occupancyOf aggregates the tasks, runs and events of an open ledger.
func occupancyOf(l *ledger.Ledger) ([]occupancy.Row, error) {
	tasks, err := l.Tasks()
	if err != nil {
		return nil, err
	}

	// Collect all runs and events
	var allRuns []ledger.Run
	var allEvents []ledger.Event
	for _, t := range tasks {
		runs, err := l.Runs(t.ID)
		if err != nil {
			return nil, err
		}
		allRuns = append(allRuns, runs...)

		events, err := l.Events(t.ID)
		if err != nil {
			return nil, err
		}
		allEvents = append(allEvents, events...)
	}

	return occupancy.Compute(tasks, allRuns, allEvents), nil
}
