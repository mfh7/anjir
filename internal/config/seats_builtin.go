package config

import (
	"github.com/BurntSushi/toml"
	"github.com/mfh7/anjir/v2/assets"
)

// embeddedSeats returns the built-in seats, read from assets/seats.toml, in
// that file's order. The file is embedded and tested, so a read error is a
// build defect: it makes the list empty and TestBuiltinSeatsLoad fails.
func embeddedSeats() []Seat {
	all, err := assets.BuiltinSeats()
	if err != nil {
		return nil
	}
	seats := make([]Seat, 0, len(all))
	for _, b := range all {
		var order []Lane
		for _, o := range b.Lanes {
			order = append(order, Lane{Harness: o.Harness, Model: o.Model, Effort: o.Effort})
		}
		seats = append(seats, Seat{
			Name:         b.Name,
			Position:     b.Position,
			Duties:       b.Duties,
			Profile:      b.Profile,
			Does:         b.Does,
			Paths:        b.Paths,
			Tier:         b.Tier,
			Reviewer:     b.Reviewer,
			Skill:        b.Skill,
			SkillBuiltin: b.Skill != "",
			TextRule:     b.TextRule,
			Models:       b.Models,
			Lane:         Lane{Harness: b.Harness, Model: b.Model, Effort: b.Effort, Actor: b.Actor},
			Order:        order,
		})
	}
	return seats
}

// builtinSeat returns the built-in seat with the name, and false when there
// is none.
func builtinSeat(name string) (Seat, bool) {
	for _, s := range embeddedSeats() {
		if s.Name == name {
			return s, true
		}
	}
	return Seat{}, false
}

// BuiltinLoadError reports why the embedded seats cannot be read, or nil.
func BuiltinLoadError() error {
	if _, err := assets.BuiltinData(); err != nil {
		return err
	}
	return checkRoles(Project{}, toml.MetaData{}, "", nil)
}
