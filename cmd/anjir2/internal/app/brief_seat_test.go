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

// TestBriefSeatLane: the brief round takes the brief-reviewer seat's lane on
// every tier, independent of the run's reviewer: its own lane first, else the
// first available entry of its project lanes, never on the writer's model; a
// lane the request already holds is kept; with no lane left (nothing
// installed, or no quota) a reviewed run is refused with the reason, never the
// run's reviewer lane, and on the one-shot tier the brief round has no
// reviewer.
func TestBriefSeatLane(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	opus := flow.Lane{Harness: "claude", Model: "opus"}
	both := []string{"pi", "claude"}
	writer := flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
	reviewed := writer
	reviewed.Tier, reviewed.Reviewer, reviewed.ReviewerActor = flow.TierReviewed, flow.Lane{Harness: "claude", Model: "r1"}, "rev"
	onSol := writer
	onSol.Harness, onSol.Model = sol.Harness, sol.Model
	flagged := writer
	flagged.BriefReviewer = flow.Lane{Harness: "claude", Model: "f1"}
	seatLane := map[string]config.SeatOverride{"code-reviewer": {Harness: "claude", Model: "c1"}}
	for _, tc := range []struct {
		name      string
		installed []string
		quota     orderQuota
		settings  map[string]string
		seats     map[string]config.SeatOverride
		req       flow.Request
		want      flow.Lane
		wantErr   string
		stderr    string
	}{
		{name: "reviewed run takes the order, not its reviewer", installed: both, req: reviewed, want: sol},
		{name: "one-shot takes the order, not the reviewer seat", installed: both, seats: seatLane, req: writer, want: sol},
		{name: "never the writer's model", installed: both, req: onSol, want: opus},
		{name: "own setting wins", installed: both, settings: map[string]string{"seat.brief-reviewer.harness": "claude", "seat.brief-reviewer.model": "b1"}, req: reviewed, want: flow.Lane{Harness: "claude", Model: "b1"}},
		{name: "project lane wins", installed: both, seats: map[string]config.SeatOverride{"brief-reviewer": {Harness: "pi", Model: "b2"}}, req: writer, want: flow.Lane{Harness: "pi", Model: "b2"}},
		{name: "one-shot flags are kept", installed: both, req: flagged, want: flow.Lane{Harness: "claude", Model: "f1"}},
		{name: "nothing installed is no reviewer, not the run's", req: reviewed, wantErr: `run: the reviewed tier needs a brief round and it has no reviewer: seat "brief-reviewer" has no lane of its own and no available lane in its lane order (pi/openai/gpt-6.2-sol: harness pi is not installed; claude/opus: harness claude is not installed; pi/zai/glm-5.3: harness pi is not installed): ask the user which lane it gets, then set it with "anjir2 set seat.brief-reviewer.harness <name>"; give the brief-reviewer seat a lane on another model, or wait for quota`},
		{name: "nothing installed is no reviewer, not the reviewer seat's", seats: seatLane, req: writer, stderr: "the brief round has no reviewer"},
		{name: "no quota left is no reviewer", installed: both, quota: orderQuota{"pi/openai/gpt-6.2-sol": 0, "claude/opus": 0, "pi/zai/glm-5.3": 0}, req: reviewed, wantErr: `run: the reviewed tier needs a brief round and it has no reviewer: quota: no lane at or above its ask line: pi/openai/gpt-6.2-sol: 0 percent left; claude/opus: 0 percent left; pi/zai/glm-5.3: 0 percent left; give the brief-reviewer seat a lane on another model, or wait for quota`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, stderr := orderEnv(t, tc.installed, tc.quota, tc.settings)
			p := config.Project{TestCmd: "true", Seats: withLanes(tc.seats, "brief-reviewer")}
			got, err := a.briefLane(context.Background(), l, p, tc.req)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("briefLane = %+v, %v; want the refusal %q", got.BriefReviewer, err, tc.wantErr)
				}
				if strings.Contains(stderr.String(), "; the brief round has no reviewer") {
					t.Errorf("stderr = %q, want no old no-reviewer line", stderr.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("briefLane: %v", err)
			}
			if lane := (flow.Lane{Harness: got.BriefReviewer.Harness, Model: got.BriefReviewer.Model, Actor: got.BriefReviewer.Actor}); lane != tc.want {
				t.Errorf("BriefReviewer = %+v, want %+v", lane, tc.want)
			}
			if tc.req.Reviewer != (flow.Lane{}) && got.Reviewer != tc.req.Reviewer {
				t.Errorf("Reviewer = %+v, want the run's %+v unchanged", got.Reviewer, tc.req.Reviewer)
			}
			if tc.stderr != "" && !strings.Contains(stderr.String(), tc.stderr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.stderr)
			}
		})
	}
}

// TestBriefSeatLaneReadErrorIsReturned: an error that is not the seat's own
// refusal or a quota stop (here an unknown actor) stops the run, where the
// old brief lane swallowed it into "no reviewer".
func TestBriefSeatLaneReadErrorIsReturned(t *testing.T) {
	a, l, stderr := orderEnv(t, []string{"pi", "claude"}, nil, map[string]string{"seat.brief-reviewer.actor": "ghost"})
	req := flow.Request{Title: "T", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
	_, err := a.briefLane(context.Background(), l, config.Project{TestCmd: "true"}, req)
	if err == nil || !strings.Contains(err.Error(), `unknown actor "ghost"`) {
		t.Fatalf("briefLane error = %v, want the unknown actor", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing: the error is returned, not printed", stderr.String())
	}
}

// TestContinueBriefOverrideUsesBriefSeat: on a one-shot task a continue's
// --reviewer-* flags name the brief lane, so the lane is model-checked against
// the brief-reviewer seat (not the code-reviewer seat), a lane with no quota
// falls back in that seat's order (not the roster), and the alternatives are
// that seat's order without the lane's model.
func TestContinueBriefOverrideUsesBriefSeat(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	opus := flow.Lane{Harness: "claude", Model: "opus"}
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
	p := config.Project{
		Roster: []config.Lane{{Harness: "codex", Model: "m4"}},
		Seats: map[string]config.SeatOverride{
			"code-reviewer":  {Models: []string{"m3"}},
			"brief-reviewer": {Models: []string{"openai/gpt-6.2-sol", "opus"}, Lanes: testOrder},
		},
	}
	for _, tc := range []struct {
		name     string
		decision string
		lane     flow.Lane
		quota    orderQuota
		want     flow.Lane
		alts     []flow.Lane
		err      string
		stderr   string
	}{
		{name: "the brief seat's models refuse a lane the reviewer seat takes", decision: "D-1", lane: flow.Lane{Harness: "pi", Model: "m3"}, err: "seat brief-reviewer takes only the models openai/gpt-6.2-sol, opus; the lane gives pi/m3"},
		{name: "alternatives are the brief seat's order", decision: "D-2", lane: opus, want: opus, alts: []flow.Lane{sol}},
		{name: "no quota falls back in the brief seat's order", decision: "D-2", lane: opus, quota: orderQuota{"claude/opus": 0}, want: sol, stderr: "falling back in seat order to pi/openai/gpt-6.2-sol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, stderr := orderEnv(t, []string{"pi", "claude", "codex"}, tc.quota, nil)
			a.opts.Decision = tc.decision
			opts, err := a.continueOptions(context.Background(), l, p, id, tc.lane)
			if tc.err != "" {
				if err == nil || err.Error() != tc.err {
					t.Fatalf("continueOptions error = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("continueOptions: %v", err)
			}
			if got := (flow.Lane{Harness: opts.Reviewer.Harness, Model: opts.Reviewer.Model}); got != tc.want {
				t.Errorf("lane = %+v, want %+v", got, tc.want)
			}
			if tc.alts != nil && !slices.Equal(opts.ReviewerAlts, tc.alts) {
				t.Errorf("alternatives = %+v, want %+v", opts.ReviewerAlts, tc.alts)
			}
			if !strings.Contains(stderr.String(), tc.stderr) {
				t.Errorf("stderr = %q, want %q", stderr, tc.stderr)
			}
		})
	}
}
