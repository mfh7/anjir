package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// checkSeatModels refuses a lane whose model the seat does not take. A seat
// without a models list takes any model. The match is the exact model string,
// as sameModel compares; a lane with no model cannot prove its model, so a seat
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
	return fmt.Errorf("seat %s takes only the models %s; the lane gives %s", seat, strings.Join(s.Models, ", "), given)
}
