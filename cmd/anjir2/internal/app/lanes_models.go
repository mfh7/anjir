package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// seatModelError is a lane its seat's models list refuses.
type seatModelError string

func (e seatModelError) Error() string { return string(e) }

// checkSeatModels refuses a lane whose model the seat does not take. A seat
// without a models list takes any model. The match is the exact model string,
// as SameModel compares; a lane with no model cannot prove its model, so a seat
// with a list refuses it too.
func checkSeatModels(p config.Project, seat string, lane flow.Lane) error {
	s, ok := p.Seat(seat)
	if !ok || len(s.Models) == 0 {
		return nil
	}
	if lane.Model != "" && slices.Contains(s.Models, lane.Model) {
		return nil
	}
	given := laneName(lane)
	if lane.Model == "" {
		given = lane.Harness + " with no model"
	}
	return seatModelError(fmt.Sprintf("seat %s takes only the models %s; the lane gives %s", seat, strings.Join(s.Models, ", "), given))
}

// checkModelTime refuses a lane whose model is inside a not_during window at
// now. A lane with no model cannot be matched, so it passes.
func checkModelTime(p config.Project, lane flow.Lane, now time.Time) error {
	if lane.Model == "" {
		return nil
	}
	if window, ok := p.ModelOff(lane.Model, now); ok {
		return fmt.Errorf("model %s is not used during %s (project.toml [models.%q] not_during)", lane.Model, window, lane.Model)
	}
	return nil
}
