package flow

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Roles names the seats that fill the roles of a run. Run and Resume fill it
// from the project's [roles] data; the flow holds no seat name of its own.
type Roles struct {
	Writer, Reviewer, Spec, Plan string
}

// rolesOf reads the four roles from the project.
func rolesOf(p config.Project) Roles {
	return Roles{
		Writer:   p.Role(config.RoleWriter),
		Reviewer: p.Role(config.RoleReviewer),
		Spec:     p.Role(config.RoleSpec),
		Plan:     p.Role(config.RolePlan),
	}
}

// roles returns the seats of d's roles. A Deps that no entry point filled
// (an internal step called alone) reads the built-in data.
func (d Deps) roles() Roles {
	if d.Roles != (Roles{}) {
		return d.Roles
	}
	return rolesOf(config.Project{})
}

// writerSeat is the seat that writes the request: its Seat, else the seat of
// the writer role.
func (d Deps) writerSeat(r Request) string {
	if r.Seat == "" {
		return d.roles().Writer
	}
	return r.Seat
}

// reviewerSeat is the seat that reviews the request: its ReviewerSeat, else the
// seat of the reviewer role.
func (d Deps) reviewerSeat(r Request) string {
	if r.ReviewerSeat == "" {
		return d.roles().Reviewer
	}
	return r.ReviewerSeat
}

// reportRole is the role a report of the seat is filed under: worker reports
// use the empty role, reviewer reports the reviewer role, any other seat its
// own name.
func (d Deps) reportRole(seat string) string {
	switch seat {
	case d.roles().Writer:
		return ""
	case d.roles().Reviewer:
		return reviewerReportRole
	}
	return seat
}

// withProjectRules fills the text rules a stored request lacks from the
// project: a task stored before a rule had a place in the request, or whose
// rule was empty, takes the project's rule at resume.
func (d Deps) withProjectRules(p config.Project, r Request) Request {
	writer := d.writerSeat(r)
	if r.ReviewerSeat == "" {
		// The writer seat may name its own reviewer; else the reviewer role.
		s, _ := p.Seat(writer)
		r.ReviewerSeat = p.ReviewerName(s)
	}
	rules := p.TextRules(writer)
	if r.WriterTextRule == "" {
		r.WriterTextRule = rules.Writer
	}
	if r.ReviewerTextRule == "" {
		// The rule of the seat the request keeps, not of the writer's current
		// reviewer.
		if rev, ok := p.Seat(r.ReviewerSeat); ok {
			r.ReviewerTextRule = rev.TextRule
		} else {
			r.ReviewerTextRule = rules.Reviewer
		}
	}
	if r.SpecTextRule == "" {
		r.SpecTextRule = rules.Spec
	}
	if r.PlanTextRule == "" {
		r.PlanTextRule = rules.Plan
	}
	return r
}

// validateRules refuses a request whose prompts would use a text rule that is
// empty: the app fills every rule, so an empty one is a programming error and
// the flow never falls back to a sentence of its own. The writer's rule is
// always used, the reviewer's in the reviewed and spec tiers, the spec and plan
// rules in the spec tier.
func validateRules(r Request) error {
	need := []struct{ field, rule string }{{"WriterTextRule", r.WriterTextRule}}
	switch r.tier() {
	case TierReviewed:
		need = append(need, struct{ field, rule string }{"ReviewerTextRule", r.ReviewerTextRule})
	case TierSpec:
		need = append(need,
			struct{ field, rule string }{"ReviewerTextRule", r.ReviewerTextRule},
			struct{ field, rule string }{"SpecTextRule", r.SpecTextRule},
			struct{ field, rule string }{"PlanTextRule", r.PlanTextRule})
	}
	for _, n := range need {
		if n.rule == "" {
			return fmt.Errorf("flow: request has an empty %s: the caller fills every text rule from the project", n.field)
		}
	}
	return nil
}
