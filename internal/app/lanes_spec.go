package app

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// specLane is the lane of the spec-writer and the plan-writer: the
// seat.spec-writer settings, each field falling back to the code-writer lane.
// It reads no roster and runs no quota check: the code-writer lane already
// passed the quota check. A model name belongs to the harness that knows it, so
// a spec harness that differs from the code-writer's is refused while
// seat.spec-writer.model is unset: inheriting another harness's model would
// launch an agent with a model its harness cannot resolve.
func specLane(l *ledger.Ledger, worker flow.Lane) (flow.Lane, error) {
	keys := keysOf(seatSpecWriter, "")
	harness, err := fromSettings(l, "", keys.harness)
	if err != nil {
		return flow.Lane{}, err
	}
	model, err := fromSettings(l, "", keys.model)
	if err != nil {
		return flow.Lane{}, err
	}
	effort, err := fromSettings(l, "", keys.effort)
	if err != nil {
		return flow.Lane{}, err
	}
	specHarness := firstSet(harness, worker.Harness)
	if specHarness != worker.Harness && model == "" {
		return flow.Lane{}, fmt.Errorf("seat.spec-writer.harness is %q but seat.spec-writer.model is unset: a spec lane on another harness needs its own model; %q is a model of %q, so set %q",
			specHarness, worker.Model, worker.Harness, "anjir2 set seat.spec-writer.model <name>")
	}
	return flow.Lane{
		Harness: specHarness,
		Model:   firstSet(model, worker.Model),
		Effort:  firstSet(effort, worker.Effort),
	}, nil
}
