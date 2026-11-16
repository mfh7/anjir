package app

import (
	"fmt"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories, so no test
// of this file can reach a real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// TestSameModelTruthTable pins the rule of sameModel row by row: the model
// decides when both lanes name one, and the harness decides otherwise. Effort
// never matters.
func TestSameModelTruthTable(t *testing.T) {
	isolateHome(t)
	cases := []struct {
		name     string
		writer   flow.Lane
		reviewer flow.Lane
		want     bool
	}{
		{"same harness and same model", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "claude", Model: "sonnet"}, true},
		{"same harness, both models empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "claude"}, true},
		{"same harness, writer model empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "claude", Model: "sonnet"}, true},
		{"same harness, writer model set, reviewer empty", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "claude"}, true},
		{"different harness, same model string", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi", Model: "sonnet"}, true},
		{"different harness, different models", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi", Model: "opus"}, false},
		{"different harness, reviewer model empty", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi"}, false},
		{"different harness, writer model empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "pi", Model: "sonnet"}, false},
		{"different harness, both models empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "pi"}, false},
		{"effort does not matter", flow.Lane{Harness: "claude", Model: "sonnet", Effort: "high"}, flow.Lane{Harness: "claude", Model: "sonnet", Effort: "low"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sameModel(c.writer, c.reviewer); got != c.want {
				t.Fatalf("sameModel(%+v, %+v) = %v, want %v", c.writer, c.reviewer, got, c.want)
			}
		})
	}
}

// TestOtherLanesDropsTheWritersModel: a roster lane counts as a reviewer
// candidate only when its model differs from the writer's, so the same model on
// another harness is dropped, and the roster order is kept.
func TestOtherLanesDropsTheWritersModel(t *testing.T) {
	isolateHome(t)
	worker := flow.Lane{Harness: "claude", Model: "sonnet"}
	cases := []struct {
		name   string
		roster []config.Lane
		want   []config.Lane
	}{
		{
			name:   "same model on another harness is dropped",
			roster: []config.Lane{{Harness: "pi", Model: "sonnet"}},
		},
		{
			name:   "another model is kept",
			roster: []config.Lane{{Harness: "pi", Model: "opus"}},
			want:   []config.Lane{{Harness: "pi", Model: "opus"}},
		},
		{
			name: "roster order is kept",
			roster: []config.Lane{
				{Harness: "pi", Model: "opus"},
				{Harness: "codex", Model: "haiku"},
				{Harness: "claude", Model: "sonnet"},
				{Harness: "claude", Model: "opus"},
			},
			want: []config.Lane{
				{Harness: "pi", Model: "opus"},
				{Harness: "codex", Model: "haiku"},
				{Harness: "claude", Model: "opus"},
			},
		},
		{
			name:   "empty roster gives none",
			roster: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := otherLanes(c.roster, worker)
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Fatalf("otherLanes = %+v, want %+v", got, c.want)
			}
		})
	}
}

// independenceErr is the refusal of resolveRequest for a tier and a lane.
func independenceErr(tier, lane string) string {
	return tier + " needs a reviewer on a different model than the writer (" + lane + "): set seat.code-reviewer.model (and seat.code-writer.model if it is empty), or add a roster lane with another model"
}

// independenceEnv is resolveRequest for a writer claude/sonnet on the given
// tier, with no reviewer of its own and an empty roster.
func independenceEnv(t *testing.T, tier string) *specResolveEnv {
	t.Helper()
	isolateHome(t)
	testenv.TempDir(t)
	e := newSpecResolveEnv(t)
	e.req = flow.Request{
		Title: "Independent", Prompt: "work",
		Harness: "claude", Model: "sonnet", Effort: "high",
		Tier: tier, TierReason: "security",
	}
	return e
}

// TestResolveRequestRefusesTheWritersModel: the reviewer of the reviewed and
// spec tiers must be a different model than the writer, whichever key or flag
// names it. A refusal changes nothing in the request.
func TestResolveRequestRefusesTheWritersModel(t *testing.T) {
	cases := []struct {
		name     string
		tier     string
		settings [][2]string
		roster   []config.Lane
		reviewer flow.Lane
		override config.SeatOverride
		wantErr  string
		wantRev  flow.Lane
	}{
		{
			name:     "ledger reviewer on the writer's harness and model",
			tier:     flow.TierReviewed,
			settings: [][2]string{{"seat.code-reviewer.harness", "claude"}, {"seat.code-reviewer.model", "sonnet"}},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
		{
			name:     "ledger reviewer on the writer's harness with no model",
			tier:     flow.TierReviewed,
			settings: [][2]string{{"seat.code-reviewer.harness", "claude"}},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
		{
			name:     "ledger reviewer with the writer's model on another harness",
			tier:     flow.TierReviewed,
			settings: [][2]string{{"seat.code-reviewer.harness", "pi"}, {"seat.code-reviewer.model", "sonnet"}},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
		{
			name:     "ledger reviewer with another model is accepted",
			tier:     flow.TierReviewed,
			settings: [][2]string{{"seat.code-reviewer.harness", "claude"}, {"seat.code-reviewer.model", "opus"}},
			wantRev:  flow.Lane{Harness: "claude", Model: "opus"},
		},
		{
			name:    "roster lane with the writer's model is not a reviewer",
			tier:    flow.TierReviewed,
			roster:  []config.Lane{{Harness: "pi", Model: "sonnet"}},
			wantErr: "reviewed tier needs a reviewer: set \"anjir2 set seat.code-reviewer.harness <name>\" (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from claude/sonnet",
		},
		{
			name:    "roster lane with another model fills the reviewer",
			tier:    flow.TierReviewed,
			roster:  []config.Lane{{Harness: "pi", Model: "sonnet"}, {Harness: "codex", Model: "opus"}},
			wantRev: flow.Lane{Harness: "codex", Model: "opus"},
		},
		{
			name:     "spec tier, ledger reviewer with the writer's model",
			tier:     flow.TierSpec,
			settings: [][2]string{{"seat.code-reviewer.harness", "claude"}, {"seat.code-reviewer.model", "sonnet"}},
			wantErr:  independenceErr("spec", "claude/sonnet"),
		},
		{
			name:     "reviewer flags with the writer's model",
			tier:     flow.TierReviewed,
			reviewer: flow.Lane{Harness: "claude", Model: "sonnet"},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
		{
			name:     "reviewer flags with the writer's model on another harness",
			tier:     flow.TierReviewed,
			reviewer: flow.Lane{Harness: "pi", Model: "sonnet"},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
		{
			name:     "reviewer flags with another model are accepted",
			tier:     flow.TierReviewed,
			reviewer: flow.Lane{Harness: "pi", Model: "opus"},
			wantRev:  flow.Lane{Harness: "pi", Model: "opus"},
		},
		{
			name:     "project seat override of the reviewer with the writer's model",
			tier:     flow.TierReviewed,
			override: config.SeatOverride{Harness: "claude", Model: "sonnet"},
			wantErr:  independenceErr("reviewed", "claude/sonnet"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := independenceEnv(t, c.tier)
			e.req.Reviewer = c.reviewer
			e.p.Roster = c.roster
			if c.override.Harness != "" || c.override.Model != "" || c.override.Effort != "" {
				e.p.Seats = map[string]config.SeatOverride{"code-reviewer": c.override}
			}
			for _, kv := range c.settings {
				if err := e.l.SetSetting(kv[0], kv[1]); err != nil {
					t.Fatalf("SetSetting %s: %v", kv[0], err)
				}
			}
			got, err := e.resolve(t)
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("resolveRequest error = %v, want %q", err, c.wantErr)
				}
				if got.Reviewer != c.reviewer {
					t.Fatalf("Reviewer = %+v on a refusal, want the request's %+v", got.Reviewer, c.reviewer)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got.Reviewer.Harness != c.wantRev.Harness || got.Reviewer.Model != c.wantRev.Model {
				t.Fatalf("Reviewer = %+v, want %+v", got.Reviewer, c.wantRev)
			}
		})
	}
}

// TestResolveRequestOneShotNeedsNoReviewer: the one-shot tier has no reviewer,
// so a config without one still resolves, and the writer lane is kept.
func TestResolveRequestOneShotNeedsNoReviewer(t *testing.T) {
	e := independenceEnv(t, flow.TierOneShot)
	e.req.Reviewer = flow.Lane{}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if got.Reviewer != (flow.Lane{}) || got.Harness != "claude" || got.Model != "sonnet" {
		t.Fatalf("request = %+v, want the writer claude/sonnet and no reviewer", got)
	}
}
