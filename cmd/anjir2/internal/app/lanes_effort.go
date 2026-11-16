package app

import (
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// rosterEffort returns the effort of the first roster lane with the lane's
// harness and model. It is the last source, after the flag, the settings, the
// actor and the seat override. A set effort, an empty model or no matching
// lane leaves the lane's own effort.
func rosterEffort(roster []config.Lane, lane flow.Lane) string {
	if lane.Effort != "" {
		return lane.Effort
	}
	if lane.Harness == "" || lane.Model == "" {
		return ""
	}
	for _, r := range roster {
		if r.Harness == lane.Harness && r.Model == lane.Model {
			return r.Effort
		}
	}
	return ""
}
