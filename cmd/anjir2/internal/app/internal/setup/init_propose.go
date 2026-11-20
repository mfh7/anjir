package setup

import (
	"fmt"
	"slices"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// SeatProposal is one lane that init offers for an unset seat.
type SeatProposal struct {
	Seat    string
	Harness string
	Model   string
}

// Lane is the proposal as a lane.
func (p SeatProposal) Lane() flow.Lane { return flow.Lane{Harness: p.Harness, Model: p.Model} }

// Note is the text that tells the user the model is empty, or "".
func (p SeatProposal) Note() string {
	if p.Model != "" {
		return ""
	}
	return fmt.Sprintf("no suggested model for %s: set seat.%s.model yourself", p.Harness, p.Seat)
}

// Commands are the anjir2 set commands that apply the proposal.
func (p SeatProposal) Commands() []string {
	cmds := []string{fmt.Sprintf("anjir2 set seat.%s.harness %s", p.Seat, p.Harness)}
	if p.Model != "" {
		cmds = append(cmds, fmt.Sprintf("anjir2 set seat.%s.model %s", p.Seat, p.Model))
	}
	return cmds
}

// Question is the question that init asks, with the commands in the brackets.
func (p SeatProposal) Question() string {
	name := p.Harness
	if p.Model != "" {
		name += "/" + p.Model
	}
	cmds := p.Commands()
	list := cmds[0]
	if len(cmds) > 1 {
		list += " && " + cmds[1]
	}
	return fmt.Sprintf("Set the %s to %s (%s)? [y/N] ", p.Seat, name, list)
}

// ProposeWriter picks the first found harness that has a suggested model, with
// its first model. When none has one, it picks the first found harness with an
// empty model. It reports false when nothing is found.
func ProposeWriter(found []FoundHarness, seat string) (SeatProposal, bool) {
	for _, h := range found {
		if len(h.SuggestedModels) > 0 {
			return SeatProposal{Seat: seat, Harness: h.Name, Model: h.SuggestedModels[0]}, true
		}
	}
	if len(found) > 0 {
		return SeatProposal{Seat: seat, Harness: found[0].Name}, true
	}
	return SeatProposal{}, false
}

// ProposeReviewer walks the found harnesses in order and each one's suggested
// models in order, and takes the first candidate that lanekeys.SameModel does
// not match to the writer's lane. A found harness without a suggested model is
// one more candidate with an empty model, after all the others. It reports
// false when no candidate is left.
func ProposeReviewer(found []FoundHarness, writer flow.Lane, seat string) (SeatProposal, bool) {
	var cands []SeatProposal
	for _, h := range found {
		for _, m := range h.SuggestedModels {
			cands = append(cands, SeatProposal{Seat: seat, Harness: h.Name, Model: m})
		}
	}
	for _, h := range found {
		if len(h.SuggestedModels) == 0 {
			cands = append(cands, SeatProposal{Seat: seat, Harness: h.Name})
		}
	}
	for _, c := range cands {
		if !lanekeys.SameModel(writer, c.Lane()) {
			return c, true
		}
	}
	return SeatProposal{}, false
}

// NoSecondModelText is printed when no second model exists for the reviewer.
func NoSecondModelText(writer flow.Lane) string {
	name := writer.Harness + " (default model)"
	if writer.Model != "" {
		name = writer.Harness + "/" + writer.Model
	}
	return fmt.Sprintf("reviewed needs a second model: only %s is available; one-shot runs work, a reviewed run is refused", name)
}

// SeatUnset reports whether the init report lists the harness key of seat.
func (rep InitReport) SeatUnset(seat string) bool {
	return slices.ContainsFunc(rep.Unset, func(u UnsetKey) bool { return u.Key == "seat."+seat+".harness" })
}
