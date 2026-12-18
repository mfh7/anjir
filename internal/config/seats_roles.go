package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/mfh7/anjir/v2/assets"
)

// The roles of a run. [roles] names the seat that fills each one.
const (
	RoleWriter    = assets.RoleWriter
	RoleReviewer  = assets.RoleReviewer
	RoleSpec      = assets.RoleSpec
	RolePlan      = assets.RolePlan
	RoleManager   = assets.RoleManager
	RoleArchitect = assets.RoleArchitect
)

// builtinData returns the built-in roles and defaults. The file is embedded
// and tested, so a read error is a build defect: it makes both empty and
// TestBuiltinSeatsLoad fails.
func builtinData() assets.Data {
	d, err := assets.BuiltinData()
	if err != nil {
		return assets.Data{}
	}
	return d
}

// Role returns the name of the seat that fills the role: the project's [roles]
// key, else the built-in one. It returns "" for a name that is no role.
func (p Project) Role(role string) string {
	return firstSet(p.Roles.Lookup(role), builtinData().Roles.Lookup(role))
}

// RoleSeat returns the seat that fills the role, and false when the role has no
// seat.
func (p Project) RoleSeat(role string) (Seat, bool) {
	name := p.Role(role)
	if name == "" {
		return Seat{}, false
	}
	return p.Seat(name)
}

// IsRoleSeat reports whether the seat name fills the role.
func (p Project) IsRoleSeat(name, role string) bool {
	return name != "" && name == p.Role(role)
}

// LaneKeys are the lane keys of a seat, in its table and in seat.<name>.*.
var LaneKeys = []string{"harness", "model", "effort", "actor"}

// briefRoundSeat is the built-in seat whose lane the brief round reads by
// name, whatever roles it fills.
const briefRoundSeat = "brief-reviewer"

// PlanLaneUnread reports whether name is the plan seat and no lane reads its
// LaneKeys: the plan phase runs on the lane of the spec seat
// (flow.Request.SpecLane). A seat that also fills the writer, reviewer or spec
// role, sets does (a seat that writes or reviews can run a task or be opened
// by hand), or is the brief round's seat has its lane read.
func (p Project) PlanLaneUnread(name string) bool {
	if !p.IsRoleSeat(name, RolePlan) || name == briefRoundSeat {
		return false
	}
	for _, role := range []string{RoleWriter, RoleReviewer, RoleSpec} {
		if p.IsRoleSeat(name, role) {
			return false
		}
	}
	s, ok := p.Seat(name)
	return ok && s.Does == ""
}

// applyDefaults fills the keys s leaves unset from seat_defaults. For each key
// the order is: the project's table for the seat's does, the project's table,
// the built-in table for the seat's does, the built-in table. A seat that
// reviews takes the review tables, every other seat the write tables.
func (p Project) applyDefaults(s Seat) Seat {
	b := builtinData().Defaults
	layers := []assets.DefaultKeys{p.SeatDefaults.Write, p.SeatDefaults.DefaultKeys, b.Write, b.DefaultKeys}
	if s.Does == DoesReview {
		layers[0], layers[2] = p.SeatDefaults.Review, b.Review
	}
	for _, l := range layers {
		s.Tier = firstSet(s.Tier, l.Tier)
		s.TextRule = firstSet(s.TextRule, l.TextRule)
		if len(s.Models) == 0 && len(l.Models) > 0 {
			s.Models = slices.Clone(l.Models)
		}
	}
	return s
}

// checkRoles validates the [roles] and [seat_defaults] tables of a project
// file and, with path empty, of the built-in data: unknown keys, a role that
// names an unknown seat, a writer role that does not write, a reviewer role
// that does not review, a bad tier or an empty models entry.
func checkRoles(p Project, md toml.MetaData, path string, uk *unknownKeys) error {
	where := "the built-in data"
	if path != "" {
		where = path
	}
	for _, k := range md.Undecoded() {
		switch {
		case len(k) >= 2 && k[0] == "roles":
			if err := uk.note(fmt.Sprintf("unknown key %q in [roles] in %s: a role is one of %v", k[1], where, assets.RoleNames())); err != nil {
				return err
			}
		case len(k) >= 2 && k[0] == "seat_defaults":
			if err := uk.note(fmt.Sprintf("unknown key %q in [%s] in %s: it takes tier, models and text_rule, and the tables write and review", k[len(k)-1], joinKey(k[:len(k)-1]), where)); err != nil {
				return err
			}
		}
	}
	for _, role := range assets.RoleNames() {
		name := p.Role(role)
		s, ok := p.Seat(name)
		switch {
		case !ok:
			return fmt.Errorf("[roles] key %q in %s names unknown seat %q", role, where, name)
		case role == RoleWriter && s.Does != DoesWrite:
			return fmt.Errorf("[roles] key %q in %s names seat %q, which does not write (does is %q)", role, where, name, s.Does)
		case role == RoleReviewer && s.Does != DoesReview:
			return fmt.Errorf("[roles] key %q in %s names seat %q, which does not review (does is %q)", role, where, name, s.Does)
		}
	}
	for _, t := range []struct {
		table string
		keys  assets.DefaultKeys
	}{{"seat_defaults", p.SeatDefaults.DefaultKeys}, {"seat_defaults.write", p.SeatDefaults.Write}, {"seat_defaults.review", p.SeatDefaults.Review}} {
		if t.keys.Tier != "" && TierRank(t.keys.Tier) < 0 {
			return fmt.Errorf("[%s] key \"tier\" in %s: unknown tier %q; use %s, %s or %s", t.table, where, t.keys.Tier, TierOneShot, TierReviewed, TierSpec)
		}
		if slices.Contains(t.keys.Models, "") {
			return fmt.Errorf("[%s] key \"models\" in %s has an empty entry", t.table, where)
		}
	}
	return nil
}

// joinKey is a TOML key path as a dotted name.
func joinKey(k []string) string { return strings.Join(k, ".") }

// TextRules are the text rules of the seats of a run.
type TextRules struct {
	Writer, Reviewer, Spec, Plan string
}

// TextRules returns the text rule of the writer seat, of the seat that reviews
// it (its reviewer key, else the reviewer role), and of the spec and plan
// seats. A name that is no seat gives an empty rule.
func (p Project) TextRules(writer string) TextRules {
	var out TextRules
	if s, ok := p.Seat(writer); ok {
		out.Writer = s.TextRule
		if r, ok := p.Seat(p.ReviewerName(s)); ok {
			out.Reviewer = r.TextRule
		}
	}
	if s, ok := p.RoleSeat(RoleSpec); ok {
		out.Spec = s.TextRule
	}
	if s, ok := p.RoleSeat(RolePlan); ok {
		out.Plan = s.TextRule
	}
	return out
}
