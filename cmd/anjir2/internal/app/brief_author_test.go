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

// TestBriefRoundSkipsAuthorModel: the brief round skips the model of the
// brief-writer seat, and the writer's model only when that seat names none.
func TestBriefRoundSkipsAuthorModel(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	opus := flow.Lane{Harness: "claude", Model: "opus"}
	glm := flow.Lane{Harness: "pi", Model: "zai/glm-5.3"}
	onSol := flow.Request{Title: "T", Prompt: "work", Harness: sol.Harness, Model: sol.Model, ReviewerSeat: "code-reviewer"}
	onW := flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
	author := func(m string) map[string]string { return map[string]string{briefAuthorKey: m} }
	table := config.SeatOverride{Harness: "claude", Model: "opus"}
	for _, tc := range []struct {
		name     string
		settings map[string]string
		table    config.SeatOverride // [seats.brief-writer] of the project
		writer   string              // [roles] writer of the project
		req      flow.Request
		want     flow.Lane
		alts     []flow.Lane
	}{
		{name: "author opus, writer Sol: Sol reviews", settings: author("opus"), req: onSol, want: sol, alts: []flow.Lane{glm}},
		{name: "author Sol, writer w1: Sol skipped", settings: author("openai/gpt-6.2-sol"), req: onW, want: opus, alts: []flow.Lane{glm}},
		{name: "the architect's model is not skipped", settings: map[string]string{briefAuthorKey: "openai/gpt-6.2-sol", "seat.architect.model": "opus"}, req: onW, want: opus, alts: []flow.Lane{glm}},
		{name: "only the architect's model is set", settings: map[string]string{"seat.architect.model": "opus"}, req: onSol, want: opus, alts: []flow.Lane{glm}},
		{name: "author opus in the project table", table: table, req: onSol, want: sol, alts: []flow.Lane{glm}},
		{name: "the setting wins over the table", settings: author("openai/gpt-6.2-sol"), table: table, req: onW, want: opus, alts: []flow.Lane{glm}},
		{name: "brief-writer as the writer: worker.model wins over the table", writer: briefWriterSeat, settings: map[string]string{"worker.model": "openai/gpt-6.2-sol"}, table: table, req: onW, want: opus, alts: []flow.Lane{glm}},
		{name: "another writer seat: worker.model is not the author's", settings: map[string]string{"worker.model": "openai/gpt-6.2-sol"}, table: table, req: onW, want: sol, alts: []flow.Lane{glm}},
		{name: "unset: the writer's model is skipped", req: onSol, want: opus, alts: []flow.Lane{glm}},
		{name: "blank setting counts as unset", settings: author("  "), req: onSol, want: opus, alts: []flow.Lane{glm}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, _ := orderEnv(t, []string{"pi", "claude"}, nil, tc.settings)
			p := config.Project{TestCmd: "true", Seats: withLanes(nil, "brief-reviewer")}
			p.Seats[briefWriterSeat] = tc.table
			p.Roles.Writer = tc.writer
			got, err := a.briefLane(context.Background(), l, p, tc.req)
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
		if want := `seat "brief-reviewer" has no lane on a model other than the brief author's (opus, seat.brief-writer.model); the brief round has no reviewer` + "\n"; stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})
	t.Run("own seat lane on the model of the author's table", func(t *testing.T) {
		a, l, stderr := orderEnv(t, []string{"claude"}, nil, map[string]string{
			"seat.brief-reviewer.harness": "claude", "seat.brief-reviewer.model": "opus",
		})
		p := config.Project{TestCmd: "true", Seats: map[string]config.SeatOverride{briefWriterSeat: {Harness: "claude", Model: "opus"}}}
		if _, err := a.briefLane(context.Background(), l, p, flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}); err != nil {
			t.Fatalf("briefLane: %v", err)
		}
		if want := "(opus, [seats.brief-writer])"; !strings.Contains(stderr.String(), want) {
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
		if want := "the brief reviewer must run a different model than the brief author (m1, seat.brief-writer.model)"; err == nil || err.Error() != want {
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
		if want := "the brief reviewer must run a different model than the brief author (opus, seat.brief-writer.model)"; err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("continueOptions error = %v, want %q", err, want)
		}
	})
}

// TestBriefContinueAltsSkipAuthorModel: with the brief-reviewer seat in the
// reviewer role, a continue takes the brief round's alternatives from the
// roster, without the model the round skips.
func TestBriefContinueAltsSkipAuthorModel(t *testing.T) {
	opus := flow.Lane{Harness: "claude", Model: "opus"}
	writer := flow.Lane{Harness: "pi", Model: "m2"}
	for _, tc := range []struct {
		name, author string
		want         flow.Lane
	}{
		{"the author's model", "opus", writer},
		{"no author: the writer's model", "", opus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, l := continueZeroEnv(t)
			req, err := json.Marshal(flow.Request{Title: "Continue", Prompt: "work", Harness: writer.Harness, Model: writer.Model, Tier: flow.TierOneShot, ReviewerSeat: briefReviewerSeat, Seat: "code-writer"})
			if err != nil {
				t.Fatal(err)
			}
			if err := l.SetTaskRequest(id, string(req), ""); err != nil {
				t.Fatal(err)
			}
			if _, err := l.AddDecision("brief lane", "brief on claude sonnet", "user", ""); err != nil {
				t.Fatal(err)
			}
			if err := l.SetSetting(briefAuthorKey, tc.author); err != nil {
				t.Fatal(err)
			}
			a, _, _ := orderEnv(t, []string{"pi", "claude"}, nil, nil)
			a.opts.Decision = "D-2"
			p := config.Project{Roster: []config.Lane{{Harness: opus.Harness, Model: opus.Model}, {Harness: writer.Harness, Model: writer.Model}}}
			p.Roles.Reviewer = briefReviewerSeat
			opts, err := a.continueOptions(context.Background(), l, p, id, flow.Lane{Harness: "claude", Model: "sonnet"})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(opts.ReviewerAlts, []flow.Lane{tc.want}) {
				t.Errorf("ReviewerAlts = %+v, want only %+v", opts.ReviewerAlts, tc.want)
			}
		})
	}
}
