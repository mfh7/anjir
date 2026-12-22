package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestBriefRoundSkipsAuthorModel: with seat.architect.model set, the brief
// round skips the brief author's model instead of the writer's, so a Sol
// writer gets a Sol brief reviewer when the author is opus; unset, the
// writer's model stays the skip.
func TestBriefRoundSkipsAuthorModel(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	opus := flow.Lane{Harness: "claude", Model: "opus"}
	glm := flow.Lane{Harness: "pi", Model: "zai/glm-5.3"}
	onSol := flow.Request{Title: "T", Prompt: "work", Harness: sol.Harness, Model: sol.Model, ReviewerSeat: "code-reviewer"}
	onW := flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
	author := func(m string) map[string]string { return map[string]string{briefAuthorKey: m} }
	for _, tc := range []struct {
		name     string
		settings map[string]string
		req      flow.Request
		want     flow.Lane
		alts     []flow.Lane
	}{
		{name: "author opus, writer Sol: Sol reviews", settings: author("opus"), req: onSol, want: sol, alts: []flow.Lane{glm}},
		{name: "author Sol, writer w1: Sol skipped", settings: author("openai/gpt-6.2-sol"), req: onW, want: opus, alts: []flow.Lane{glm}},
		{name: "unset: the writer's model is skipped", req: onSol, want: opus, alts: []flow.Lane{glm}},
		{name: "blank setting counts as unset", settings: author("  "), req: onSol, want: opus, alts: []flow.Lane{glm}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, _ := orderEnv(t, []string{"pi", "claude"}, nil, tc.settings)
			got, err := a.briefLane(context.Background(), l, config.Project{TestCmd: "true", Seats: withLanes(nil, "brief-reviewer")}, tc.req)
			if err != nil {
				t.Fatalf("briefLane: %v", err)
			}
			if lane := (flow.Lane{Harness: got.BriefReviewer.Harness, Model: got.BriefReviewer.Model}); lane != tc.want {
				t.Errorf("BriefReviewer = %+v, want %+v", lane, tc.want)
			}
			if !slices.Equal(got.BriefAlts, tc.alts) {
				t.Errorf("BriefAlts = %+v, want %+v", got.BriefAlts, tc.alts)
			}
		})
	}
}

// TestBriefAltsKeepSameModelOnAnotherHarness: a lane with the chosen lane's
// model on another harness stays an alternative; only the chosen lane is left out.
func TestBriefAltsKeepSameModelOnAnotherHarness(t *testing.T) {
	a, l, _ := orderEnv(t, []string{"pi", "codex", "claude"}, nil, map[string]string{briefAuthorKey: "opus"})
	const model = "openai/gpt-6.2-sol"
	p := config.Project{TestCmd: "true", Seats: map[string]config.SeatOverride{"brief-reviewer": {Lanes: []config.SeatLane{
		{Harness: "codex", Model: model}, {Harness: "pi", Model: model}, {Harness: "claude", Model: "opus"},
	}}}}
	got, err := a.briefLane(context.Background(), l, p, flow.Request{Title: "T", Prompt: "work", Harness: "pi", Model: "w1"})
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if name := laneName(got.BriefReviewer); name != "codex/"+model {
		t.Errorf("BriefReviewer = %s, want codex/%s", name, model)
	}
	if want := []flow.Lane{{Harness: "pi", Model: model}}; !slices.Equal(got.BriefAlts, want) {
		t.Errorf("BriefAlts = %+v, want %+v", got.BriefAlts, want)
	}
}

// TestBriefRoundAuthorRefusals: every refusal of a brief lane on the author's
// model names the author's model and its setting: the seat's own lane (stderr,
// no reviewer), a one-shot run's --reviewer-* flags, and a continue's flags.
func TestBriefRoundAuthorRefusals(t *testing.T) {
	t.Run("own seat lane on the author's model", func(t *testing.T) {
		a, l, stderr := orderEnv(t, []string{"pi", "claude"}, nil, map[string]string{
			briefAuthorKey: "opus", "seat.brief-reviewer.harness": "claude", "seat.brief-reviewer.model": "opus",
		})
		req := flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
		got, err := a.briefLane(context.Background(), l, config.Project{TestCmd: "true"}, req)
		if err != nil {
			t.Fatalf("briefLane: %v", err)
		}
		if got.BriefReviewer != (flow.Lane{}) {
			t.Errorf("BriefReviewer = %+v, want none", got.BriefReviewer)
		}
		if want := `seat "brief-reviewer" has no lane on a model other than the brief author's (opus, seat.architect.model); the brief round has no reviewer` + "\n"; stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})
	t.Run("one-shot flags", func(t *testing.T) {
		e := decidedEnv(t, "D-1")
		if err := e.l.SetSetting(briefAuthorKey, "m1"); err != nil {
			t.Fatal(err)
		}
		req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", Reviewer: flow.Lane{Harness: "claude", Model: "m1"}}
		_, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
		if want := "the brief reviewer must run a different model than the brief author (m1, seat.architect.model)"; err == nil || err.Error() != want {
			t.Fatalf("resolveRequest error = %v, want %q", err, want)
		}
		req.Reviewer = flow.Lane{Harness: "pi", Model: "m2"}
		got, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
		if err != nil {
			t.Fatalf("resolveRequest on the writer's model: %v", err)
		}
		if want := (flow.Lane{Harness: "pi", Model: "m2"}); got.BriefReviewer != want {
			t.Fatalf("BriefReviewer = %+v, want %+v", got.BriefReviewer, want)
		}
	})
	t.Run("continue flags", func(t *testing.T) {
		id, l := continueZeroEnv(t)
		oneShot, err := json.Marshal(flow.Request{Title: "Continue", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierOneShot, ReviewerSeat: "code-reviewer", Seat: "code-writer"})
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetTaskRequest(id, string(oneShot), ""); err != nil {
			t.Fatal(err)
		}
		if _, err := l.AddDecision("brief lane", "brief on claude opus", "user", ""); err != nil {
			t.Fatal(err)
		}
		if err := l.SetSetting(briefAuthorKey, "opus"); err != nil {
			t.Fatal(err)
		}
		a, _, _ := orderEnv(t, []string{"pi", "claude"}, nil, nil)
		a.opts.Decision = "D-2"
		_, err = a.continueOptions(context.Background(), l, config.Project{}, id, flow.Lane{Harness: "claude", Model: "opus"})
		if want := "the brief reviewer must run a different model than the brief author (opus, seat.architect.model)"; err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("continueOptions error = %v, want %q", err, want)
		}
	})
}
