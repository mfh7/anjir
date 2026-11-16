package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// The doc seats carry their own text rule as data; every other seat takes the
// default of its does (review for a reviewer seat, write for the rest), and no
// built-in seat sets models.
func TestBuiltinTextRulesAndNoModels(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range config.SeatNames() {
		s, _ := p.Seat(name)
		if len(s.Models) != 0 {
			t.Errorf("seat %s sets models %v; no built-in seat does", name, s.Models)
		}
		own := name == "doc-writer" || name == "doc-reviewer"
		def := builtinWriteRule
		if s.Does == config.DoesReview {
			def = builtinReviewRule
		}
		if own == (s.TextRule == def) || s.TextRule == "" {
			t.Errorf("seat %s text rule = %q (own rule %v)", name, s.TextRule, own)
		}
	}
	w, _ := p.Seat("doc-writer")
	r, _ := p.Seat("doc-reviewer")
	if strings.Count(w.TextRule, "Use antislop during for this session.") != 1 || !strings.Contains(w.TextRule, "antislop-copywriting") {
		t.Errorf("doc-writer rule = %q", w.TextRule)
	}
	for _, want := range []string{"Use antislop after for this session.", "R-XX", "NO file under anti-slop/", "BLOCKING", "VERDICT line stays first"} {
		if !strings.Contains(r.TextRule, want) {
			t.Errorf("doc-reviewer rule lacks %q", want)
		}
	}
	if strings.Count(r.TextRule, "Use antislop after for this session.") != 1 || strings.Contains(r.TextRule, "during") {
		t.Errorf("doc-reviewer rule = %q", r.TextRule)
	}
	if strings.Contains(r.Profile, "blocking verdict") {
		t.Errorf("doc-reviewer profile repeats the rule: %q", r.Profile)
	}
}

// A project table sets text_rule and models, and replaces the built-in value.
func TestSeatTextRuleAndModelsFromProject(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[seats.doc-writer]\ntext_rule = \"MY RULE\"\nmodels = [\"opus\", \"sonnet\"]\n\n[seats.code-writer]\nmodels = [\"a\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := p.Seat("doc-writer")
	if d.TextRule != "MY RULE" || !slices.Equal(d.Models, []string{"opus", "sonnet"}) {
		t.Errorf("doc-writer = %+v", d)
	}
	c, _ := p.Seat("code-writer")
	if c.TextRule != builtinWriteRule || !slices.Equal(c.Models, []string{"a"}) {
		t.Errorf("code-writer = %+v", c)
	}
	// A table that does not set the keys leaves the built-in text rule, and an
	// empty list does not clear a list that is not set by the table.
	p, err = loadSeats(t, "\n[seats.doc-reviewer]\nharness = \"pi\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := p.Seat("doc-reviewer"); !strings.Contains(r.TextRule, "Use antislop after") {
		t.Errorf("an override that sets no text_rule dropped the built-in one: %q", r.TextRule)
	}
}

// An empty models entry is a load error naming the seat and the key.
func TestSeatModelsEmptyEntryIsALoadError(t *testing.T) {
	isolateHome(t)
	_, err := loadSeats(t, "\n[seats.doc-writer]\nmodels = [\"opus\", \"\"]\n")
	if err == nil || !strings.Contains(err.Error(), `seat "doc-writer"`) || !strings.Contains(err.Error(), "models entry") {
		t.Fatalf("error = %v", err)
	}
}

// An unknown key lists text_rule and models among the keys a seat takes.
func TestSeatKeysListNamesNewKeys(t *testing.T) {
	isolateHome(t)
	_, err := loadSeats(t, "\n[seats.code-writer]\ncolor = \"red\"\n")
	if err == nil || !strings.Contains(err.Error(), "text_rule, models") {
		t.Fatalf("error = %v", err)
	}
}

// PromptProfile adds the models sentence after the profile, with no stray
// space or period, and leaves a seat without a list unchanged.
func TestPromptProfileWithModels(t *testing.T) {
	isolateHome(t)
	const sentence = "Only these models may fill this seat: opus, sonnet."
	s := config.Seat{Position: "X", Duties: "does y", Profile: "P.", Models: []string{"opus", "sonnet"}}
	if got, want := s.PromptProfile(), "You are X on this team. Your duties: does y. P. "+sentence; got != want {
		t.Errorf("PromptProfile = %q, want %q", got, want)
	}
	s.Profile = ""
	if got, want := s.PromptProfile(), "You are X on this team. Your duties: does y. "+sentence; got != want {
		t.Errorf("PromptProfile with no profile = %q, want %q", got, want)
	}
	s.Models = nil
	if got := s.PromptProfile(); got != "You are X on this team. Your duties: does y." {
		t.Errorf("PromptProfile without a list = %q", got)
	}
}

func TestProjectSeatModelsOnlyTableLoads(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[seats.code-reviewer]\nmodels = [\"openai/gpt-6.1-sol\", \"opus\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.Seat("code-reviewer")
	if !ok {
		t.Fatal("code-reviewer seat missing")
	}
	if s.Lane != (config.Lane{}) || !slices.Equal(s.Models, []string{"openai/gpt-6.1-sol", "opus"}) {
		t.Fatalf("seat = lane %+v models %v, want no lane and the two models", s.Lane, s.Models)
	}
}
