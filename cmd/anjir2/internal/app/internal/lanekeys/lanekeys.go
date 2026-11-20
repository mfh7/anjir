// Package lanekeys holds the ledger settings keys of a seat's lane and the
// rules that read them: the order of a seat's keys, and whether two lanes run
// the same model. The run path and the init report share it.
package lanekeys

import (
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// WriterClaudeHomeKey is the optional ledger setting that names the Claude home
// of the writer seat's pane, for profiles outside ~/.claude*. The flow reads the
// writer's session activity and token usage from it first. Another write seat
// has its own seat.<name>.claude-home, which wins over this one.
func WriterClaudeHomeKey(p config.Project) string {
	return "seat." + p.Role(config.RoleWriter) + ".claude-home"
}

// SeatKeys are the ledger settings keys that default one seat's lane, in the
// order they are read: the seat key, then the legacy key the seat had before
// seats (worker.* for the writer seat, reviewer.* for the reviewer seat).
type SeatKeys struct {
	Harness, Model, Effort, Actor []string
}

// KeysOf returns the settings keys of a seat. For a writer seat and a tier, the
// model keys start with seat.<name>.model.<tier>, which overrides
// seat.<name>.model for a run of that tier. The reviewer seat and an empty tier
// have no tier key. Only the seats of the writer and reviewer roles have the
// legacy worker.* and reviewer.* keys.
func KeysOf(p config.Project, seat, tier string) SeatKeys {
	k := SeatKeys{
		Harness: []string{"seat." + seat + ".harness"},
		Model:   []string{"seat." + seat + ".model"},
		Effort:  []string{"seat." + seat + ".effort"},
		Actor:   []string{"seat." + seat + ".actor"},
	}
	if tier != "" && seat != p.Role(config.RoleReviewer) {
		k.Model = append([]string{"seat." + seat + ".model." + tier}, k.Model...)
	}
	switch seat {
	case p.Role(config.RoleWriter):
		k.Harness = append(k.Harness, "worker.harness")
		k.Model = append(k.Model, "worker.model")
		k.Effort = append(k.Effort, "worker.effort")
	case p.Role(config.RoleReviewer):
		k.Harness = append(k.Harness, "reviewer.harness")
		k.Model = append(k.Model, "reviewer.model")
		k.Effort = append(k.Effort, "reviewer.effort")
	}
	return k
}

// FromSettings returns v when set, else the first of the ledger settings keys
// that is set to a non-empty value.
func FromSettings(l *ledger.Ledger, v string, keys []string) (string, error) {
	if v != "" {
		return v, nil
	}
	for _, key := range keys {
		s, ok, err := l.Setting(key)
		if err != nil {
			return "", err
		}
		if ok && s != "" {
			return s, nil
		}
	}
	return "", nil
}

// FirstSet returns the first non-empty of the values.
func FirstSet(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// OtherLanes are the roster lanes that are reviewer candidates for the worker
// lane, in roster order. A lane is a candidate only when SameModel is false, so
// a lane with the writer's model is never one, even on another harness.
func OtherLanes(roster []config.Lane, worker flow.Lane) []config.Lane {
	var out []config.Lane
	for _, l := range roster {
		if !SameModel(worker, flow.Lane{Harness: l.Harness, Model: l.Model, Effort: l.Effort}) {
			out = append(out, l)
		}
	}
	return out
}

// SameModel reports whether the reviewer lane runs the writer's model, so the
// review is not independent. Effort never matters. The truth table:
//
//	both models set          same when the strings are equal, on any harness
//	same harness, one empty  same: an empty model is the harness's default,
//	                         which may be the writer's model
//	harnesses differ, one    not the same: the model is unknowable here, so the
//	empty or both empty      reviewer is allowed
func SameModel(writer, reviewer flow.Lane) bool {
	if writer.Model != "" && reviewer.Model != "" {
		return writer.Model == reviewer.Model
	}
	return writer.Harness == reviewer.Harness
}
