package app

import (
	"fmt"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// specLane is the lane of the spec seat and the plan seat: the
// seat.<spec seat>.* settings, each field falling back to the writer's lane.
// It reads no roster and runs no quota check: the writer's lane already
// passed the quota check. A model name belongs to the harness that knows it, so
// a spec harness that differs from the writer's is refused while
// seat.<spec seat>.model is unset: inheriting another harness's model would
// launch an agent with a model its harness cannot resolve.
func specLane(l *ledger.Ledger, p config.Project, worker flow.Lane) (flow.Lane, error) {
	specSeat := p.Role(config.RoleSpec)
	keys := lanekeys.KeysOf(p, specSeat, "")
	harness, err := lanekeys.FromSettings(l, "", keys.Harness)
	if err != nil {
		return flow.Lane{}, err
	}
	model, err := lanekeys.FromSettings(l, "", keys.Model)
	if err != nil {
		return flow.Lane{}, err
	}
	effort, err := lanekeys.FromSettings(l, "", keys.Effort)
	if err != nil {
		return flow.Lane{}, err
	}
	specHarness := lanekeys.FirstSet(harness, worker.Harness)
	if specHarness != worker.Harness && model == "" {
		return flow.Lane{}, fmt.Errorf("seat.%s.harness is %q but seat.%s.model is unset: a spec lane on another harness needs its own model; %q is a model of %q, so set %q",
			specSeat, specHarness, specSeat, worker.Model, worker.Harness, "anjir2 set seat."+specSeat+".model <name>")
	}
	return flow.Lane{
		Harness: specHarness,
		Model:   lanekeys.FirstSet(model, worker.Model),
		Effort:  lanekeys.FirstSet(effort, worker.Effort),
	}, nil
}
