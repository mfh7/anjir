package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Seat is one role a run is filled by: its position, its duties and its
// profile, which opens the prompt of the runs in that seat. Lane is the
// project's override for the seat; an empty field leaves the choice to the
// settings and the roster.
type Seat struct {
	Name     string
	Position string
	Duties   string
	Profile  string
	Lane     Lane
}

// SeatOverride is one [seats.<name>] table of .anjir2/project.toml. It changes
// only the keys it sets: an empty key is not set.
type SeatOverride struct {
	Harness string `toml:"harness"`
	Model   string `toml:"model"`
	Effort  string `toml:"effort"`
	Profile string `toml:"profile"`
	Actor   string `toml:"actor"`
}

// Seat returns the named seat with the project's override applied, and false
// when no built-in seat has that name. The override changes only the keys it
// sets; position and duties never change.
func (p Project) Seat(name string) (Seat, bool) {
	for _, s := range builtinSeats {
		if s.Name != name {
			continue
		}
		if o, ok := p.Seats[name]; ok {
			s.Lane = Lane{Harness: o.Harness, Model: o.Model, Effort: o.Effort, Actor: o.Actor}
			if o.Profile != "" {
				s.Profile = o.Profile
			}
		}
		return s, true
	}
	return Seat{}, false
}

// checkSeats rejects an override for a seat that is not built, and a key inside
// a [seats.<name>] table that an override does not take. path names the file
// in the error.
func checkSeats(p Project, md toml.MetaData, path string) error {
	names := make([]string, 0, len(p.Seats))
	for name := range p.Seats {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := p.Seat(name); !ok {
			return fmt.Errorf("unknown seat %q in %s: the built-in seats are %s", name, path, builtinSeatNames())
		}
		// Validate actor reference if set
		if o := p.Seats[name]; o.Actor != "" {
			if _, found := p.Actor(o.Actor); !found {
				return fmt.Errorf("seat %q in %s references unknown actor %q", name, path, o.Actor)
			}
		}
	}
	for _, k := range md.Undecoded() {
		if len(k) == 3 && k[0] == "seats" {
			return fmt.Errorf("unknown key %q in seat %q in %s: a seat takes harness, model, effort, profile and actor", k[2], k[1], path)
		}
	}
	return nil
}

// SeatNames lists the built-in seat names, in their built-in order.
func SeatNames() []string {
	names := make([]string, 0, len(builtinSeats))
	for _, s := range builtinSeats {
		names = append(names, s.Name)
	}
	return names
}

// builtinSeatNames lists the built-in seat names for an error message.
func builtinSeatNames() string {
	return strings.Join(SeatNames(), ", ")
}

// Actor returns the named actor, and false when no actor has that name.
// The lookup is case-insensitive.
func (p Project) Actor(name string) (Actor, bool) {
	nameLower := strings.ToLower(name)
	for _, a := range p.Actors {
		if strings.ToLower(a.Name) == nameLower {
			return a, true
		}
	}
	return Actor{}, false
}

// checkActors validates the actors array: names are non-empty and unique
// (case-insensitive), model is non-empty, at least one workstation, and each
// workstation is non-empty. path names the file in the error.
func checkActors(p Project, path string) error {
	seen := make(map[string]string) // lower name -> first name
	for i, a := range p.Actors {
		if a.Name == "" {
			return fmt.Errorf("actor at index %d in %s: name is required", i, path)
		}
		lower := strings.ToLower(a.Name)
		if first, ok := seen[lower]; ok {
			return fmt.Errorf("duplicate actor name %q (also used by %q) in %s", a.Name, first, path)
		}
		seen[lower] = a.Name
		if a.Model == "" {
			return fmt.Errorf("actor %q in %s: model is required", a.Name, path)
		}
		if len(a.Workstations) == 0 {
			return fmt.Errorf("actor %q in %s: at least one workstation is required", a.Name, path)
		}
		for j, w := range a.Workstations {
			if w == "" {
				return fmt.Errorf("actor %q in %s: workstation at index %d is empty", a.Name, path, j)
			}
		}
	}
	return nil
}
