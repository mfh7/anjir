package app

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// specLane is the lane of the spec seat and the plan seat: the
// seat.<spec seat>.* settings, each field falling back to the writer's lane.
// It reads no roster; the caller checks its quota (specQuota). A model name
// belongs to the harness that knows it, so a spec harness that differs from
// the writer's is refused while seat.<spec seat>.model is unset: inheriting
// another harness's model would launch an agent with a model its harness
// cannot resolve.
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

// specSeatLane is the spec phase's lane. Only with seat.<spec seat>.actor set
// is it filled as an actor seat's lane, falling back only in the spec seat's
// own lanes (D-2634 a, D-2648); otherwise it is specLane checked by specQuota.
func (a *App) specSeatLane(ctx context.Context, l *ledger.Ledger, p config.Project, worker flow.Lane, specSeat string) (flow.Lane, error) {
	actor, err := lanekeys.FromSettings(l, "", lanekeys.KeysOf(p, specSeat, "").Actor)
	if err != nil {
		return flow.Lane{}, err
	}
	if actor == "" {
		spec, err := specLane(l, p, worker)
		if err != nil {
			return spec, err
		}
		return a.specQuota(ctx, l, p, spec, worker, specSeat)
	}
	lane, _, err := a.fillFrom(true, func() (flow.Lane, string, error) {
		return a.fillSeatLane(ctx, l, p, flow.Lane{}, specSeat, "", nil, specFallbacks(p, specSeat, worker), "", func() error {
			return fmt.Errorf("seat %q has no lane", specSeat)
		}, true)
	})
	return lane, err
}

// specFallbacks are the lanes a spec lane falls back to: the spec seat's own
// lanes that its models list takes, never one on the writer's model.
func specFallbacks(p config.Project, specSeat string, worker flow.Lane) []config.Lane {
	seat, _ := p.Seat(specSeat)
	var out []config.Lane
	for _, lane := range lanekeys.OtherLanes(seat.Order, worker) {
		if checkSeatModels(p, specSeat, lane) == nil {
			out = append(out, lane)
		}
	}
	return out
}
