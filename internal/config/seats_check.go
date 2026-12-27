package config

import (
	"fmt"
	"regexp"
	"slices"
	"sort"

	"github.com/BurntSushi/toml"
)

// seatNameRE is what a seat name looks like.
var seatNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// TierRank orders the tiers: one-shot is 0, reviewed 1, spec 2. It returns -1
// for a name that is not a tier.
func TierRank(tier string) int {
	return slices.Index([]string{TierOneShot, TierReviewed, TierSpec}, tier)
}

// checkSeats validates the [seats.<name>] tables and the seats they produce:
// unknown keys, bad names, a new seat without its required keys, and every
// seat's does, paths, tier, reviewer, actor and skill. path names the file in
// the error and repoRoot is the repository the skill paths stay inside.
func checkSeats(p Project, md toml.MetaData, path, repoRoot string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) == 3 && k[0] == "seats" {
			if err := uk.note(fmt.Sprintf("unknown key %q in seat %q in %s: a seat takes %s", k[2], k[1], path, seatKeys)); err != nil {
				return err
			}
		}
		if len(k) >= 4 && k[0] == "seats" && (k[2] == "lanes" || k[2] == "failover") {
			if err := uk.note(fmt.Sprintf("unknown key %q in a %s entry of seat %q in %s: an entry takes harness, model and effort", joinKey(k[3:]), k[2], k[1], path)); err != nil {
				return err
			}
		}
	}
	tables := make([]string, 0, len(p.Seats))
	for name := range p.Seats {
		tables = append(tables, name)
	}
	sort.Strings(tables)
	for _, name := range tables {
		if !seatNameRE.MatchString(name) {
			return fmt.Errorf("bad seat name %q in %s: a seat name starts with a lowercase letter and holds lowercase letters, digits and hyphens", name, path)
		}
		if _, builtin := builtinSeat(name); builtin {
			continue
		}
		o := p.Seats[name]
		for _, need := range []struct{ key, val string }{{"position", o.Position}, {"duties", o.Duties}, {"does", o.Does}} {
			if need.val == "" {
				return fmt.Errorf("unknown seat %q in %s: it is not a built-in seat, so the table defines a new one and must set position, duties and does (missing %s)", name, path, need.key)
			}
		}
	}
	for _, name := range tables {
		if err := checkPlanLane(p, md, name, path); err != nil {
			return err
		}
	}
	for _, name := range p.SeatNames() {
		s, _ := p.Seat(name)
		if err := checkSeat(p, s, path, repoRoot); err != nil {
			return err
		}
	}
	return nil
}

// PlanLaneError is the refusal of a lane key in the plan seat's table. anjir2
// set refuses every seat key while it stands, since without the file it would
// check the key against the built-in roles.
type PlanLaneError struct{ msg string }

func (e *PlanLaneError) Error() string { return e.msg }

// checkPlanLane refuses a lane key in the table of the plan seat while nothing
// reads it (Project.PlanLaneUnread), naming the spec seat's table. A key that
// is present is refused even when empty, as anjir2 set refuses an empty value.
func checkPlanLane(p Project, md toml.MetaData, name, path string) error {
	if !p.PlanLaneUnread(name) {
		return nil
	}
	for _, key := range LaneKeys {
		if md.IsDefined("seats", name, key) {
			spec := p.Role(RoleSpec)
			return &PlanLaneError{fmt.Sprintf("seat %q in %s sets %s, which nothing reads: the plan phase runs on the lane of the spec seat %s, so set %s under [seats.%s] instead", name, path, key, spec, key, spec)}
		}
	}
	return nil
}

// checkSeat validates the keys of one merged seat.
func checkSeat(p Project, s Seat, path, repoRoot string) error {
	switch s.Does {
	case "", DoesWrite, DoesReview:
	default:
		return fmt.Errorf("seat %q in %s: does is %q; use %q or %q", s.Name, path, s.Does, DoesWrite, DoesReview)
	}
	if s.Tier != "" && TierRank(s.Tier) < 0 {
		return fmt.Errorf("seat %q in %s: unknown tier %q; use %s, %s or %s", s.Name, path, s.Tier, TierOneShot, TierReviewed, TierSpec)
	}
	for _, g := range s.Paths {
		if err := checkGlob(g); err != nil {
			return fmt.Errorf("seat %q in %s: paths entry %q: %w", s.Name, path, g, err)
		}
	}
	for i, m := range s.Models {
		if m == "" {
			return fmt.Errorf("seat %q in %s: models entry at index %d is empty", s.Name, path, i)
		}
	}
	for i, l := range s.Order {
		if l.Harness == "" || l.Model == "" {
			return fmt.Errorf("seat %q in %s: lanes entry at index %d needs a harness and a model", s.Name, path, i)
		}
	}
	if err := checkFailover(s, path); err != nil {
		return err
	}
	if s.Reviewer != "" {
		r, ok := p.Seat(s.Reviewer)
		switch {
		case !ok:
			return fmt.Errorf("seat %q in %s references unknown reviewer %q", s.Name, path, s.Reviewer)
		case r.Does != DoesReview:
			return fmt.Errorf("seat %q in %s: reviewer %q does not review (does is %q); a reviewer seat sets does = %q", s.Name, path, s.Reviewer, r.Does, DoesReview)
		}
	}
	if s.Lane.Actor != "" {
		if _, found := p.Actor(s.Lane.Actor); !found {
			return fmt.Errorf("seat %q in %s references unknown actor %q", s.Name, path, s.Lane.Actor)
		}
	}
	if s.Skill != "" && !s.SkillBuiltin {
		if err := checkSkillPath(repoRoot, s.Skill); err != nil {
			return fmt.Errorf("seat %q in %s: skill %q: %w", s.Name, path, s.Skill, err)
		}
	}
	return nil
}

// checkFailover validates a seat's failover list at load, not mid-task. s is the
// merged seat, so its models list may come from seat_defaults.
func checkFailover(s Seat, path string) error {
	if len(s.Failover) > 0 && s.Does != DoesWrite {
		return fmt.Errorf("seat %q in %s: failover is only for a seat that writes (does = %q)", s.Name, path, DoesWrite)
	}
	for i, l := range s.Failover {
		if l.Harness == "" || l.Model == "" {
			return fmt.Errorf("seat %q in %s: failover entry at index %d needs a harness and a model", s.Name, path, i)
		}
		if len(s.Models) > 0 && !slices.Contains(s.Models, l.Model) {
			return fmt.Errorf("seat %q in %s: failover entry at index %d has the model %s, which the seat's models list does not allow", s.Name, path, i, l.Model)
		}
	}
	return nil
}
