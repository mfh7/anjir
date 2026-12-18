package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// orderQuota reads 100 percent for every lane but the "harness/model" lanes
// it lists.
type orderQuota map[string]int

func (q orderQuota) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	if p, ok := q[lane.Harness+"/"+lane.Model]; ok {
		return quota.Reading{Percent: p}, true, nil
	}
	return quota.Reading{Percent: 100}, true, nil
}

// testOrder is the lane order the tests give a seat: the binary ships none.
var testOrder = []config.SeatLane{{Harness: "pi", Model: "openai/gpt-6.2-sol"}, {Harness: "claude", Model: "opus"}, {Harness: "pi", Model: "zai/glm-5.3"}}

// withLanes returns a copy of seats in which each named seat that sets no
// lanes has testOrder.
func withLanes(seats map[string]config.SeatOverride, names ...string) map[string]config.SeatOverride {
	out := map[string]config.SeatOverride{}
	for k, v := range seats {
		out[k] = v
	}
	for _, n := range names {
		if o := out[n]; len(o.Lanes) == 0 {
			o.Lanes = testOrder
			out[n] = o
		}
	}
	return out
}

// orderEnv is an App with a fake PATH and quota, and an open temp ledger.
func orderEnv(t *testing.T, installed []string, q orderQuota, settings map[string]string) (*App, *ledger.Ledger, *bytes.Buffer) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	for k, v := range settings {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	look := func(cmd string) (string, error) {
		for _, h := range installed {
			if h == cmd {
				return "/bin/" + cmd, nil
			}
		}
		return "", errors.New("not found")
	}
	var stderr bytes.Buffer
	return New(Opts{Stderr: &stderr, Quota: q, LookPath: look, HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")}), l, &stderr
}

// TestSeatOrder: a doc seat with no lane of its own takes the first available
// entry of its project lanes; a seat with only a model or only a harness of
// its own keeps it and takes a consistent entry; the seat's models list and
// the writer's model leave entries out; a seat's own lane wins and falls back
// in those lanes; a seat with no lanes is refused; nothing available is refused with each entry's
// reason; the code writer keeps the roster.
func TestSeatOrder(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	opus := flow.Lane{Harness: "claude", Model: "opus"}
	glm := flow.Lane{Harness: "pi", Model: "zai/glm-5.3"}
	both := []string{"pi", "claude"}
	for _, tc := range []struct {
		name             string
		installed        []string
		quota            orderQuota
		seats            map[string]config.SeatOverride
		settings         map[string]string
		seat, tier       string
		roster           []config.Lane
		writer, reviewer flow.Lane
		wantErr, stderr  []string
	}{
		{name: "first entries", installed: both, seat: "doc-writer", writer: sol, reviewer: opus},
		{name: "spec tier", installed: both, seat: "doc-writer", tier: flow.TierSpec, writer: sol, reviewer: opus},
		{name: "quota skips sol", installed: both, quota: orderQuota{"pi/openai/gpt-6.2-sol": 0}, seat: "doc-writer", writer: opus, reviewer: glm},
		{name: "project lane wins", installed: both, seats: map[string]config.SeatOverride{"doc-writer": {Harness: "claude", Model: "m9"}}, seat: "doc-writer", writer: flow.Lane{Harness: "claude", Model: "m9"}, reviewer: sol},
		{name: "own lane falls back in the seat order", installed: both, quota: orderQuota{"claude/m9": 0}, seats: map[string]config.SeatOverride{"doc-writer": {Harness: "claude", Model: "m9"}}, seat: "doc-writer", writer: sol, reviewer: opus,
			stderr: []string{"quota: claude/m9 has 0 percent left; falling back in seat order to pi/openai/gpt-6.2-sol"}},
		{name: "setting wins", installed: both, settings: map[string]string{"seat.doc-reviewer.harness": "pi", "seat.doc-reviewer.model": "m8"}, seat: "doc-writer", writer: sol, reviewer: flow.Lane{Harness: "pi", Model: "m8"}},
		{name: "model only keeps its model", installed: both, settings: map[string]string{"seat.doc-writer.model": "opus"}, seat: "doc-writer", writer: opus, reviewer: sol},
		{name: "harness only keeps its harness", installed: both, quota: orderQuota{"pi/openai/gpt-6.2-sol": 0}, settings: map[string]string{"seat.doc-writer.harness": "pi"}, seat: "doc-writer", writer: glm, reviewer: opus},
		{name: "partial lane with no consistent entry", installed: both, settings: map[string]string{"seat.doc-writer.model": "m7"}, seat: "doc-writer",
			wantErr: []string{`seat "doc-writer" has only the model m7 of its own and no available lane in its lane order`, "pi/openai/gpt-6.2-sol: not consistent with it", "claude/opus: not consistent with it"}},
		{name: "seat models list", installed: both, seats: map[string]config.SeatOverride{"doc-writer": {Models: []string{"opus"}}}, seat: "doc-writer", writer: opus, reviewer: sol},
		{name: "code writer keeps roster", installed: both, roster: []config.Lane{{Harness: "pi", Model: "r1"}, {Harness: "claude", Model: "r2"}}, seat: "code-writer", tier: flow.TierOneShot, writer: flow.Lane{Harness: "pi", Model: "r1"}},
		{name: "reviewer has only the writer's model", installed: []string{"claude"}, seat: "doc-writer",
			wantErr: []string{`seat "doc-reviewer" has no lane of its own and no available lane in its lane order`, "pi/openai/gpt-6.2-sol: harness pi is not installed", "claude/opus: the writer's model", "pi/zai/glm-5.3: harness pi is not installed", "anjir2 set seat.doc-reviewer.harness"}},
		{name: "nothing installed", seat: "doc-writer", wantErr: []string{`seat "doc-writer" has no lane of its own`, "claude/opus: harness claude is not installed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, stderr := orderEnv(t, tc.installed, tc.quota, tc.settings)
			p := config.Project{TestCmd: "true", Seats: withLanes(tc.seats, "doc-writer", "doc-reviewer"), Roster: tc.roster}
			tier := tc.tier
			if tier == "" {
				tier = flow.TierReviewed
			}
			got, err := a.resolveRequest(context.Background(), l, p, flow.Request{Title: "Docs", Prompt: "work", Seat: tc.seat, Tier: tier})
			if len(tc.wantErr) > 0 {
				if err == nil {
					t.Fatalf("resolveRequest = writer %s/%s reviewer %s/%s, want a refusal", got.Harness, got.Model, got.Reviewer.Harness, got.Reviewer.Model)
				}
				for _, w := range tc.wantErr {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("error %q lacks %q", err, w)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if w := (flow.Lane{Harness: got.Harness, Model: got.Model}); w != tc.writer {
				t.Errorf("writer = %+v, want %+v", w, tc.writer)
			}
			if r := (flow.Lane{Harness: got.Reviewer.Harness, Model: got.Reviewer.Model}); r != tc.reviewer {
				t.Errorf("reviewer = %+v, want %+v", r, tc.reviewer)
			}
			for _, w := range tc.stderr {
				if !strings.Contains(stderr.String(), w) {
					t.Errorf("stderr %q lacks %q", stderr, w)
				}
			}
		})
	}

	t.Run("window at one snapshot", func(t *testing.T) {
		a, l, _ := orderEnv(t, []string{"pi"}, nil, nil)
		off := []string{"Mon-Fri 13:00-17:00 +07:00"}
		p := config.Project{TestCmd: "true", Seats: withLanes(nil, "doc-writer"), Models: map[string]config.ModelOverride{"openai/gpt-6.2-sol": {NotDuring: off}, "zai/glm-5.3": {NotDuring: off}}}
		seat, _ := p.Seat("doc-writer")
		monday := time.Date(2026, 11, 30, 14, 0, 0, 0, time.FixedZone("", 7*3600))
		got, err := a.seatCandidates(context.Background(), l, p, seat, p.Role(config.RoleWriter), flow.TierReviewed, flow.Lane{}, nil, nil, monday, "")
		if err == nil {
			t.Fatalf("seatCandidates = %+v, want a refusal", got.lanes)
		}
		for _, w := range []string{"pi/openai/gpt-6.2-sol: not during Mon-Fri 13:00-17:00 +07:00", "claude/opus: harness claude is not installed", "pi/zai/glm-5.3: not during Mon-Fri 13:00-17:00 +07:00"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("error %q lacks %q", err, w)
			}
		}
		got, err = a.seatCandidates(context.Background(), l, p, seat, p.Role(config.RoleWriter), flow.TierReviewed, flow.Lane{}, nil, nil, monday.Add(4*time.Hour), "")
		if err != nil || len(got.lanes) != 2 || got.lanes[0].Model != "openai/gpt-6.2-sol" {
			t.Fatalf("after the window: lanes %+v, err %v; want sol and glm", got.lanes, err)
		}
	})
}

// TestSeatWithoutLanesRefused: a seat with no lanes in the project and no lane
// of its own is refused before launch, and the reason names its project table.
func TestSeatWithoutLanesRefused(t *testing.T) {
	a, l, _ := orderEnv(t, []string{"pi", "claude"}, nil, nil)
	_, err := a.resolveRequest(context.Background(), l, config.Project{TestCmd: "true"}, flow.Request{Title: "Docs", Prompt: "work", Seat: "doc-writer", Tier: flow.TierReviewed})
	want := `seat "doc-writer" has no lane of its own and no available lane in its lane order (no lanes in its [seats.doc-writer] table of .anjir2/project.toml)`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("resolveRequest error = %v, want %q", err, want)
	}
}

// docContinueTask stores a reviewed doc task written on worker and the
// decision D-1 that names the doc-reviewer seat, for a continue naming a lane.
func docContinueTask(t *testing.T, l *ledger.Ledger, worker flow.Lane) string {
	t.Helper()
	if _, err := l.AddDecision("doc review lane", "doc-reviewer on claude opus", "user", ""); err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("Docs", flow.TierReviewed, "t/docs")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{Title: "Docs", Prompt: "work", Harness: worker.Harness, Model: worker.Model, Tier: flow.TierReviewed, Seat: "doc-writer", ReviewerSeat: "doc-reviewer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(stored), ""); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestDocReviewerFallsBackInSeatLanes: a doc reviewer falls back in its seat
// lanes, never the roster, at run and at a named continue.
func TestDocReviewerFallsBackInSeatLanes(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	glm := flow.Lane{Harness: "pi", Model: "zai/glm-5.3"}
	worker := flow.Lane{Harness: "codex", Model: "w1"}
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Seats: withLanes(nil, "doc-reviewer")}
	a, l, stderr := orderEnv(t, []string{"pi", "claude", "codex"}, orderQuota{"claude/opus": 0}, nil)
	alts, err := a.reviewerAlts(context.Background(), l, p, worker, sol, "doc-reviewer")
	if err != nil || !slices.Equal(alts, []flow.Lane{glm}) {
		t.Fatalf("reviewerAlts = %+v, %v; want only %+v", alts, err, glm)
	}
	id := docContinueTask(t, l, worker)
	a.opts.Decision = "D-1"
	opts, err := a.continueOptions(context.Background(), l, p, id, flow.Lane{Harness: "claude", Model: "opus"})
	if err != nil {
		t.Fatalf("continueOptions: %v", err)
	}
	if got := (flow.Lane{Harness: opts.Reviewer.Harness, Model: opts.Reviewer.Model}); got != sol || !slices.Equal(opts.ReviewerAlts, []flow.Lane{glm}) {
		t.Errorf("continue reviewer %+v alts %+v; want %+v and %+v", got, opts.ReviewerAlts, sol, glm)
	}
	if want := "falling back in seat order to pi/openai/gpt-6.2-sol"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

// TestDocContinueHarnessOnlyDefaultKeepsFallback: a continue that names a whole
// lane is judged on that lane, so a doc reviewer's own default of only a
// harness none of its lanes uses does not empty its fallback; on the writer's
// model the cure names the seat's lanes, not the roster.
func TestDocContinueHarnessOnlyDefaultKeepsFallback(t *testing.T) {
	worker := flow.Lane{Harness: "codex", Model: "w1"}
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Seats: withLanes(nil, "doc-reviewer")}
	a, l, _ := orderEnv(t, []string{"pi", "claude", "codex"}, orderQuota{"claude/opus": 0}, map[string]string{"seat.doc-reviewer.harness": "codex"})
	id := docContinueTask(t, l, worker)
	a.opts.Decision = "D-1"
	opts, err := a.continueOptions(context.Background(), l, p, id, flow.Lane{Harness: "claude", Model: "opus"})
	if err != nil {
		t.Fatalf("continueOptions: %v", err)
	}
	if got := (flow.Lane{Harness: opts.Reviewer.Harness, Model: opts.Reviewer.Model}); got != (flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}) {
		t.Errorf("continue reviewer = %+v, want pi/openai/gpt-6.2-sol", got)
	}
	if _, err := l.AddDecision("doc review lane", "doc-reviewer on codex w1", "user", ""); err != nil {
		t.Fatal(err)
	}
	a.opts.Decision = "D-2"
	_, err = a.continueOptions(context.Background(), l, p, id, worker)
	if want := "add a lane with another model to the lanes of [seats.doc-reviewer] in .anjir2/project.toml"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("continue on the writer's model: error = %v, want %q", err, want)
	}
}

// TestOneShotBriefFlagsJudgedByBriefSeat: one-shot reviewer flags are filled,
// fall back and are model-checked by the brief-reviewer seat alone: a fallback
// its models take is kept though the code reviewer's models leave it out, and
// a lane only the code reviewer's models take is refused.
func TestOneShotBriefFlagsJudgedByBriefSeat(t *testing.T) {
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Seats: map[string]config.SeatOverride{
		"code-reviewer":  {Models: []string{"m3"}},
		"brief-reviewer": {Models: []string{"openai/gpt-6.2-sol", "opus"}, Lanes: testOrder},
	}}
	for _, tc := range []struct {
		name      string
		lane      flow.Lane
		want, err string
	}{
		{name: "a fallback the brief seat takes", lane: flow.Lane{Harness: "claude", Model: "opus"}, want: "pi/openai/gpt-6.2-sol"},
		{name: "a lane only the reviewer seat takes", lane: flow.Lane{Harness: "pi", Model: "m3"}, err: "seat brief-reviewer takes only the models openai/gpt-6.2-sol, opus; the lane gives pi/m3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, _ := orderEnv(t, []string{"pi", "claude", "codex"}, orderQuota{"claude/opus": 0}, nil)
			a.opts.Decision = "D-1"
			got, err := a.resolveRequest(context.Background(), l, p, flow.Request{Title: "One", Prompt: "work", Tier: flow.TierOneShot, Reviewer: tc.lane})
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("resolveRequest error = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if lane := laneName(got.BriefReviewer); lane != tc.want {
				t.Errorf("BriefReviewer = %s, want %s", lane, tc.want)
			}
		})
	}
}

// TestOneShotBriefFlagsFallBackInSeatLanes: on the run path, a one-shot's
// reviewer flags with no quota left fall back in the brief-reviewer seat's
// lanes, never the roster, and the brief lane keeps that result.
func TestOneShotBriefFlagsFallBackInSeatLanes(t *testing.T) {
	sol := flow.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	a, l, stderr := orderEnv(t, []string{"pi", "claude", "codex"}, orderQuota{"claude/opus": 0}, nil)
	a.opts.Decision = "D-1"
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}, {Harness: "codex", Model: "r2"}}, Seats: withLanes(nil, "brief-reviewer")}
	req := flow.Request{Title: "One", Prompt: "work", Tier: flow.TierOneShot, Reviewer: flow.Lane{Harness: "claude", Model: "opus"}}
	got, err := a.resolveRequest(context.Background(), l, p, req)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if got, err = a.briefLane(context.Background(), l, p, got); err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if lane := (flow.Lane{Harness: got.BriefReviewer.Harness, Model: got.BriefReviewer.Model}); lane != sol {
		t.Errorf("BriefReviewer = %+v, want %+v", lane, sol)
	}
	if want := "quota: claude/opus has 0 percent left; falling back in seat order to pi/openai/gpt-6.2-sol"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	for _, alt := range got.BriefAlts {
		if alt.Harness == "codex" {
			t.Errorf("BriefAlts = %+v, want no roster lane", got.BriefAlts)
		}
	}
}

// TestDocReviewerAltsKeepSeatOrder: a doc reviewer's alternatives keep its
// lanes in the order the project wrote them, Anthropic lanes included, also
// for an Anthropic writer; the roster's Anthropic-last rule does not apply.
func TestDocReviewerAltsKeepSeatOrder(t *testing.T) {
	order := []config.SeatLane{{Harness: "claude", Model: "m-a"}, {Harness: "pi", Model: "m-b"}, {Harness: "claude", Model: "m-c"}, {Harness: "pi", Model: "m-d"}}
	p := config.Project{TestCmd: "true", Seats: map[string]config.SeatOverride{"doc-reviewer": {Lanes: order}}}
	a, l, _ := orderEnv(t, []string{"pi", "claude"}, nil, nil)
	alts, err := a.reviewerAlts(context.Background(), l, p, flow.Lane{Harness: "claude", Model: "opus"}, flow.Lane{Harness: "pi", Model: "m-d"}, "doc-reviewer")
	want := []flow.Lane{{Harness: "claude", Model: "m-a"}, {Harness: "pi", Model: "m-b"}, {Harness: "claude", Model: "m-c"}}
	if err != nil || !slices.Equal(alts, want) {
		t.Fatalf("reviewerAlts = %+v, %v; want %+v", alts, err, want)
	}
}
