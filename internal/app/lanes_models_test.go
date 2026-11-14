package app

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// Each lane is checked against the models list of its own seat.
func TestResolveRefusesAModelTheSeatDoesNotTake(t *testing.T) {
	cases := []struct {
		name  string
		seats map[string]config.SeatOverride
		tier  string
		want  string
	}{
		{"writer lane", map[string]config.SeatOverride{"code-writer": {Models: []string{"opus", "sonnet"}}}, flow.TierOneShot,
			"seat code-writer takes only the models opus, sonnet; the lane gives pi/m1"},
		{"reviewer lane", map[string]config.SeatOverride{"code-reviewer": {Models: []string{"opus"}}}, flow.TierReviewed,
			"seat code-reviewer takes only the models opus; the lane gives codex/rev"},
		{"spec lane", map[string]config.SeatOverride{"spec-writer": {Models: []string{"opus"}}}, flow.TierSpec,
			"seat spec-writer takes only the models opus; the lane gives pi/m1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			e.p.Seats = c.seats
			e.req.Tier = c.tier
			_, err := e.resolve(t)
			if err == nil || err.Error() != c.want {
				t.Fatalf("error = %v, want %q", err, c.want)
			}
		})
	}
}

// A listed model passes, a seat without a list takes anything, and a lane with
// no model is refused by a seat with a list, naming the harness.
func TestResolveModelsAcceptsAndRefusesEmptyModel(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"code-writer":   {Models: []string{"m1"}},
		"code-reviewer": {Models: []string{"rev", "other"}},
		"spec-writer":   {Models: []string{"m1"}},
	}
	if _, err := e.resolve(t); err != nil {
		t.Fatalf("listed models refused: %v", err)
	}
	e.p.Seats = nil
	if _, err := e.resolve(t); err != nil {
		t.Fatalf("seats without a list refused: %v", err)
	}
	e.p.Seats = map[string]config.SeatOverride{"code-writer": {Models: []string{"m1"}}}
	e.req.Model = ""
	_, err := e.resolve(t)
	if want := "seat code-writer takes only the models m1; the lane gives pi with no model"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// The seat's text rule reaches the request for the writer and the reviewer.
func TestResolveCarriesSeatTextRules(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"code-writer":   {TextRule: "WRITER RULE"},
		"code-reviewer": {TextRule: "REVIEWER RULE"},
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.WriterTextRule != "WRITER RULE" || got.ReviewerTextRule != "REVIEWER RULE" {
		t.Fatalf("rules = %q, %q", got.WriterTextRule, got.ReviewerTextRule)
	}
	e.p.Seats = nil
	if got, err = e.resolve(t); err != nil || got.WriterTextRule != "" || got.ReviewerTextRule != "" {
		t.Fatalf("seats without a rule: %q, %q, %v", got.WriterTextRule, got.ReviewerTextRule, err)
	}
}

// The unknown-seat error lists the seats from SeatNames, project seats too.
func TestUnknownSeatErrorListsSeatNames(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Actors = []config.Actor{{Name: "a", Model: "m", Workstations: []string{"pi"}}}
	if err := e.l.SetSetting("seat.no-such-seat.actor", "a"); err != nil {
		t.Fatal(err)
	}
	_, _, err := e.a.fillLaneWithActor(context.Background(), e.l, e.p, flow.Lane{}, "no-such-seat", "", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "the seats are manager, code-writer") || !strings.Contains(err.Error(), "doc-reviewer") {
		t.Fatalf("error = %v", err)
	}
}
