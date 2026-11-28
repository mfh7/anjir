package app

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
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
// entry of its built-in order; a seat with only a model or only a harness of
// its own keeps it and takes a consistent entry; the seat's models list and
// the writer's model leave entries out; a seat's own lane wins and falls back
// in the built-in order; nothing available is refused with each entry's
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
		{name: "project lane wins", installed: both, seats: map[string]config.SeatOverride{"doc-writer": {Harness: "claude", Model: "m9"}}, seat: "doc-writer", writer: flow.Lane{Harness: "claude", Model: "m9"}, reviewer: opus},
		{name: "own lane falls back in the built-in order", installed: both, quota: orderQuota{"claude/m9": 0}, seats: map[string]config.SeatOverride{"doc-writer": {Harness: "claude", Model: "m9"}}, seat: "doc-writer", writer: sol, reviewer: opus,
			stderr: []string{"quota: claude/m9 has 0 percent left; falling back in built-in order to pi/openai/gpt-6.2-sol"}},
		{name: "setting wins", installed: both, settings: map[string]string{"seat.doc-reviewer.harness": "pi", "seat.doc-reviewer.model": "m8"}, seat: "doc-writer", writer: sol, reviewer: flow.Lane{Harness: "pi", Model: "m8"}},
		{name: "model only keeps its model", installed: both, settings: map[string]string{"seat.doc-writer.model": "opus"}, seat: "doc-writer", writer: opus, reviewer: sol},
		{name: "harness only keeps its harness", installed: both, quota: orderQuota{"pi/openai/gpt-6.2-sol": 0}, settings: map[string]string{"seat.doc-writer.harness": "pi"}, seat: "doc-writer", writer: glm, reviewer: opus},
		{name: "partial lane with no consistent entry", installed: both, settings: map[string]string{"seat.doc-writer.model": "m7"}, seat: "doc-writer",
			wantErr: []string{`seat "doc-writer" has only the model m7 of its own and no available lane in its built-in order`, "pi/openai/gpt-6.2-sol: not consistent with it", "claude/opus: not consistent with it"}},
		{name: "seat models list", installed: both, seats: map[string]config.SeatOverride{"doc-writer": {Models: []string{"opus"}}}, seat: "doc-writer", writer: opus, reviewer: sol},
		{name: "code writer keeps roster", installed: both, roster: []config.Lane{{Harness: "pi", Model: "r1"}, {Harness: "claude", Model: "r2"}}, seat: "code-writer", tier: flow.TierOneShot, writer: flow.Lane{Harness: "pi", Model: "r1"}},
		{name: "reviewer has only the writer's model", installed: []string{"claude"}, seat: "doc-writer",
			wantErr: []string{`seat "doc-reviewer" has no lane of its own and no available lane in its built-in order`, "pi/openai/gpt-6.2-sol: harness pi is not installed", "claude/opus: the writer's model", "pi/zai/glm-5.3: harness pi is not installed", "anjir2 set seat.doc-reviewer.harness"}},
		{name: "nothing installed", seat: "doc-writer", wantErr: []string{`seat "doc-writer" has no lane of its own`, "claude/opus: harness claude is not installed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, stderr := orderEnv(t, tc.installed, tc.quota, tc.settings)
			p := config.Project{TestCmd: "true", Seats: tc.seats, Roster: tc.roster}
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
		p := config.Project{TestCmd: "true", Models: map[string]config.ModelOverride{"openai/gpt-6.2-sol": {NotDuring: off}, "zai/glm-5.3": {NotDuring: off}}}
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
