package config_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestBuiltinRolesAndDefaults: the built-in data holds the six roles and the
// defaults; a build defect fails here, never at a run.
func TestBuiltinRolesAndDefaults(t *testing.T) {
	isolateHome(t)
	if err := config.BuiltinLoadError(); err != nil {
		t.Fatal(err)
	}
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		config.RoleWriter: "code-writer", config.RoleReviewer: "code-reviewer",
		config.RoleSpec: "spec-writer", config.RolePlan: "plan-writer",
		config.RoleManager: "manager", config.RoleArchitect: "architect",
	}
	for role, seat := range want {
		if got := p.Role(role); got != seat {
			t.Errorf("Role(%s) = %q, want %q", role, got, seat)
		}
		if _, ok := p.RoleSeat(role); !ok {
			t.Errorf("RoleSeat(%s) finds no seat", role)
		}
	}
	if p.Role("nobody") != "" {
		t.Error("a name that is no role has a seat")
	}
	w, _ := p.Seat("code-writer")
	if w.Tier != config.TierOneShot || len(w.Models) != 0 || w.TextRule != builtinWriteRule {
		t.Errorf("code-writer defaults = tier %q models %v", w.Tier, w.Models)
	}
	r, _ := p.Seat("code-reviewer")
	if r.TextRule != builtinReviewRule {
		t.Errorf("code-reviewer text rule = %q", r.TextRule)
	}
}

// TestRoleLoadErrors: each bad [roles] or [seat_defaults] table is refused and
// the message names the table, the key and the file.
func TestRoleLoadErrors(t *testing.T) {
	isolateHome(t)
	for name, c := range map[string]struct{ toml, want string }{
		"unknown seat":        {"[roles]\nwriter = \"nobody\"\n", `[roles] key "writer"`},
		"writer not write":    {"[roles]\nwriter = \"code-reviewer\"\n", "does not write"},
		"reviewer not review": {"[roles]\nreviewer = \"code-writer\"\n", "does not review"},
		"unknown roles key":   {"[roles]\nboss = \"manager\"\n", `unknown key "boss" in [roles]`},
		"unknown default":     {"[seat_defaults]\ncolor = \"red\"\n", `unknown key "color" in [seat_defaults]`},
		"unknown in write":    {"[seat_defaults.write]\ncolor = \"red\"\n", `unknown key "color" in [seat_defaults.write]`},
		"bad tier":            {"[seat_defaults]\ntier = \"fast\"\n", `unknown tier "fast"`},
		"empty model entry":   {"[seat_defaults.review]\nmodels = [\"\"]\n", "empty entry"},
	} {
		_, err := loadSeats(t, "\n"+c.toml)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "project.toml") {
			t.Errorf("%s: error = %v, want one naming %q and the file", name, err, c.want)
		}
	}
	// A role may name a seat the project defines.
	p, err := loadSeats(t, "\n[seats.alt-reviewer]\nposition = \"R\"\nduties = \"d\"\ndoes = \"review\"\n\n[roles]\nreviewer = \"alt-reviewer\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Role(config.RoleReviewer) != "alt-reviewer" {
		t.Errorf("reviewer role = %q", p.Role(config.RoleReviewer))
	}
}

// TestRolesReplacePerKey: a project [roles] key replaces that role and leaves
// the others at the built-in seat.
func TestRolesReplacePerKey(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[roles]\nreviewer = \"doc-reviewer\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Role(config.RoleReviewer); got != "doc-reviewer" {
		t.Errorf("reviewer = %q", got)
	}
	if got := p.Role(config.RoleWriter); got != "code-writer" {
		t.Errorf("writer = %q, want it unchanged", got)
	}
	// A write seat with no reviewer key is reviewed by the roles.reviewer seat.
	w, _ := p.Seat("code-writer")
	if got := p.ReviewerName(w); got != "doc-reviewer" {
		t.Errorf("ReviewerName(code-writer) = %q, want doc-reviewer", got)
	}
	d, _ := p.Seat("doc-writer")
	if got := p.ReviewerName(d); got != "doc-reviewer" {
		t.Errorf("ReviewerName(doc-writer) = %q", got)
	}
	base, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	bw, _ := base.Seat("code-writer")
	if got := base.ReviewerName(bw); got != "code-reviewer" {
		t.Errorf("default ReviewerName = %q", got)
	}
}

// TestSeatDefaultsFourLayers: project seat > built-in seat > project defaults
// (the does table over the plain table) > built-in defaults, for tier, models
// and text_rule, on a write seat and on a review seat.
func TestSeatDefaultsFourLayers(t *testing.T) {
	isolateHome(t)
	const defaults = `
[seat_defaults]
tier = "reviewed"
models = ["dm"]
text_rule = "PROJECT DEFAULT"

[seat_defaults.write]
tier = "spec"
models = ["dw"]
text_rule = "PROJECT WRITE"

[seat_defaults.review]
models = ["dr"]
text_rule = "PROJECT REVIEW"
`
	type got struct {
		tier, rule string
		models     []string
	}
	cases := []struct {
		name, toml, seat string
		want             got
	}{
		{"builtin defaults, write", "", "code-writer", got{config.TierOneShot, builtinWriteRule, nil}},
		{"builtin defaults, review", "", "code-reviewer", got{config.TierOneShot, builtinReviewRule, nil}},
		{"project defaults beat the built-in, write", defaults, "code-writer", got{"spec", "PROJECT WRITE", []string{"dw"}}},
		{"project does table beats the plain one, review", defaults, "code-reviewer", got{"reviewed", "PROJECT REVIEW", []string{"dr"}}},
		{"plain project table fills a key the does table lacks", "\n[seat_defaults]\ntier = \"reviewed\"\nmodels = [\"dm\"]\n", "code-writer", got{"reviewed", builtinWriteRule, []string{"dm"}}},
		{"built-in seat beats project defaults", defaults, "doc-writer", got{"reviewed", "", []string{"dw"}}},
		{"project seat beats everything", defaults + "\n[seats.code-writer]\ntier = \"one-shot\"\nmodels = [\"s\"]\ntext_rule = \"SEAT\"\n", "code-writer", got{"one-shot", "SEAT", []string{"s"}}},
		{"empty seat keys are not set", defaults + "\n[seats.code-writer]\nmodels = []\n", "code-writer", got{"spec", "PROJECT WRITE", []string{"dw"}}},
	}
	for _, c := range cases {
		p, err := loadSeats(t, "\n"+c.toml)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		s, ok := p.Seat(c.seat)
		if !ok {
			t.Fatalf("%s: no seat %s", c.name, c.seat)
		}
		rule := s.TextRule
		if c.seat == "doc-writer" {
			// The built-in seat's own rule is the data; only check that it is not a default.
			if rule == "PROJECT WRITE" || rule == "PROJECT DEFAULT" || rule == "" {
				t.Errorf("%s: text rule = %q, want the seat's own", c.name, rule)
			}
			rule = ""
		}
		if s.Tier != c.want.tier || rule != c.want.rule || !slices.Equal(s.Models, c.want.models) {
			t.Errorf("%s: tier %q rule %q models %v, want %+v", c.name, s.Tier, rule, s.Models, c.want)
		}
	}
}

// TestTextRulesOfARun: the four rules of a run come from the writer seat, its
// reviewer, and the spec and plan seats.
func TestTextRulesOfARun(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[seat_defaults.write]\ntext_rule = \"W\"\n\n[seat_defaults.review]\ntext_rule = \"R\"\n\n[seats.plan-writer]\ntext_rule = \"P\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.TextRules("code-writer"); got != (config.TextRules{Writer: "W", Reviewer: "R", Spec: "W", Plan: "P"}) {
		t.Errorf("TextRules = %+v", got)
	}
	if got := p.TextRules("nobody"); got.Writer != "" || got.Reviewer != "" {
		t.Errorf("an unknown writer seat gave %+v", got)
	}
}

// TestPlanSeatLaneKeys: a lane key in the plan seat's table is refused, even
// when empty, while no lane reads it (D-2678).
func TestPlanSeatLaneKeys(t *testing.T) {
	isolateHome(t)
	const actor = "\n[[actors]]\nname = \"Sule\"\nmodel = \"m1\"\nworkstations = [\"pi\"]\n"
	for _, c := range []struct{ field, toml, seat, spec string }{
		{"harness", "[seats.plan-writer]\nharness = \"pi\"\n", "plan-writer", "spec-writer"},
		{"model", "[seats.plan-writer]\nmodel = \"m1\"\n", "plan-writer", "spec-writer"},
		{"effort", "[seats.plan-writer]\neffort = \"high\"\n", "plan-writer", "spec-writer"},
		{"actor", "[seats.plan-writer]\nactor = \"Sule\"\n", "plan-writer", "spec-writer"},
		{"model", "[seats.plan-writer]\nmodel = \"\"\n", "plan-writer", "spec-writer"},
		{"model", "[roles]\nplan = \"manager\"\nspec = \"architect\"\n\n[seats.manager]\nmodel = \"m1\"\n", "manager", "architect"},
	} {
		_, err := loadSeats(t, actor+"\n"+c.toml)
		var pl *config.PlanLaneError
		want := `seat "` + c.seat + `" in `
		cure := "the plan phase runs on the lane of the spec seat " + c.spec + ", so set " + c.field + " under [seats." + c.spec + "] instead"
		if !errors.As(err, &pl) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), cure) {
			t.Errorf("%q: error = %v, want the plan seat refusal %q", c.toml, err, cure)
		}
	}
	for name, extra := range map[string]string{
		"other plan keys":            "[seats.plan-writer]\nprofile = \"P\"\ntext_rule = \"R\"\nlanes = [{ harness = \"pi\", model = \"m1\" }]\n",
		"plan seat is the spec seat": "[roles]\nplan = \"spec-writer\"\n\n[seats.spec-writer]\nmodel = \"m1\"\n",
		"plan seat writes":           "[roles]\nplan = \"doc-writer\"\n\n[seats.doc-writer]\nmodel = \"m1\"\n",
		"plan seat is brief round":   "[roles]\nplan = \"brief-reviewer\"\n\n[seats.brief-reviewer]\nmodel = \"m1\"\n",
		"plan-writer outside plan":   "[roles]\nplan = \"spec-writer\"\n\n[seats.plan-writer]\nmodel = \"m1\"\n",
	} {
		if _, err := loadSeats(t, "\n"+extra); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
