package app

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// specLane is the lane of the spec seat and the plan seat: each field is the
// seat.<spec seat>.* setting, then the [seats.<spec seat>] file field, then
// the writer's lane, the order the other seats read them in (fillLane). It
// reads no roster; the caller checks its quota (specQuota). A model name
// belongs to the harness that knows it, so a spec harness that differs from
// the writer's is refused while the spec seat has no model: inheriting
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
	seat, _ := p.Seat(specSeat)
	model = lanekeys.FirstSet(model, seat.Lane.Model)
	specHarness := lanekeys.FirstSet(harness, seat.Lane.Harness, worker.Harness)
	if specHarness != worker.Harness && model == "" {
		if harness == "" {
			// The cure is the file's own model key: when the plan seat is the
			// spec seat, seat.<spec seat>.model is refused (checkSeatSetting).
			return flow.Lane{}, fmt.Errorf("harness in [seats.%s] is %q but the seat has no model: a spec lane on another harness needs its own model; %q is a model of %q, so set model in [seats.%s] in .anjir2/project.toml",
				specSeat, specHarness, worker.Model, worker.Harness, specSeat)
		}
		return flow.Lane{}, fmt.Errorf("seat.%s.harness is %q but seat.%s.model is unset: a spec lane on another harness needs its own model; %q is a model of %q, so set %q",
			specSeat, specHarness, specSeat, worker.Model, worker.Harness, "anjir2 set seat."+specSeat+".model <name>")
	}
	return flow.Lane{
		Harness: specHarness,
		Model:   lanekeys.FirstSet(model, worker.Model),
		Effort:  lanekeys.FirstSet(effort, seat.Lane.Effort, worker.Effort),
	}, nil
}

// specSeatLane is the spec phase's lane. Only with an actor, from
// seat.<spec seat>.actor or else from actor in [seats.<spec seat>], is it
// filled as an actor seat's lane, falling back only in the spec seat's own
// lanes (D-2634 a, D-2648, D-2666); otherwise it is specLane checked by
// specQuota. It also returns the lane's actor, as fillSeatLane does for the
// other seats; "" without one.
func (a *App) specSeatLane(ctx context.Context, l *ledger.Ledger, p config.Project, worker flow.Lane, specSeat string) (flow.Lane, string, error) {
	actor, err := lanekeys.FromSettings(l, "", lanekeys.KeysOf(p, specSeat, "").Actor)
	if err != nil {
		return flow.Lane{}, "", err
	}
	if seat, _ := p.Seat(specSeat); actor == "" && seat.Lane.Actor == "" {
		spec, err := specLane(l, p, worker)
		if err != nil {
			return spec, "", err
		}
		spec, err = a.specQuota(ctx, l, p, spec, worker, specSeat)
		return spec, "", err
	}
	return a.fillFrom(true, func() (flow.Lane, string, error) {
		return a.fillSeatLane(ctx, l, p, flow.Lane{}, specSeat, "", nil, specFallbacks(p, specSeat, worker), "", func() error {
			return fmt.Errorf("seat %q has no lane", specSeat)
		}, true)
	})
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
