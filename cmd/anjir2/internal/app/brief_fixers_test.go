package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

const briefCorrectionPrefix = `brief correction: seat "brief-writer": `

// fixerWindow is a not_during window that contains the current time.
func fixerWindow() string {
	now := time.Now()
	off := 12*time.Hour - time.Duration(now.Hour())*time.Hour - time.Duration(now.Minute())*time.Minute
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("Sun-Sat 00:00-23:59 %s%02d:%02d", sign, int(off/time.Hour), int(off%time.Hour/time.Minute))
}

func fixerReq() flow.Request {
	return flow.Request{
		Title: "One", Prompt: "work", Harness: "pi", Model: "m-worker",
		ReviewerSeat:  "code-reviewer",
		BriefReviewer: flow.Lane{Harness: "claude", Model: "m-rev"},
	}
}

func fixerApp(t *testing.T, stderr *bytes.Buffer, q *quotaTable, look func(string) (string, error)) *briefLaneEnv {
	t.Helper()
	e := newBriefLaneEnv(t)
	if look == nil {
		look = func(string) (string, error) { return "/bin/true", nil }
	}
	e.a = New(Opts{Stderr: stderr, Quota: q, LookPath: look})
	return e
}

func TestBriefFixersFillsRequest(t *testing.T) {
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"pi/m-own": 80, "claude/m-two": 80, "pi/m-three": 80}, nil)
	e := fixerApp(t, &stderr, q, nil)
	e.p.Actors = []config.Actor{{Name: "Ann", Model: "m-own", Workstations: []string{"pi"}}}
	e.p.Seats = map[string]config.SeatOverride{
		"brief-writer": {
			Actor: "Ann", Model: "m-own",
			Profile:  "Corrects one blocked brief.",
			TextRule: "keep the brief short",
			Lanes: []config.SeatLane{
				{Harness: "claude", Model: "m-two"},
				{Harness: "pi", Model: "m-own"},
				{Harness: "pi", Model: "m-three"},
				{Harness: "pi", Model: "m-three"},
			},
		},
	}
	e.p.Rules = map[string]config.ProjectRule{
		"fix-rule": {Seats: "brief-writer", Words: "fix the brief once"},
	}

	got := e.a.briefFixers(context.Background(), e.l, e.p, fixerReq())
	want := []flow.Lane{
		{Harness: "pi", Model: "m-own", Actor: "Ann"},
		{Harness: "claude", Model: "m-two"},
		{Harness: "pi", Model: "m-three"},
	}
	if !slices.Equal(got.BriefFixers, want) {
		t.Fatalf("BriefFixers = %+v, want %+v", got.BriefFixers, want)
	}
	seat, _ := e.p.Seat(briefWriterSeat)
	if got.BriefFixProfile != seat.PromptProfile() || got.BriefFixTextRule != seat.TextRule {
		t.Fatalf("texts = %q / %q, want the seat's profile and text rule", got.BriefFixProfile, got.BriefFixTextRule)
	}
	if got.BriefFixProfile == "" || got.BriefFixTextRule == "" || !strings.Contains(got.BriefFixUserRules, "fix the brief once") {
		t.Fatalf("texts = %q / %q / %q, want profile, text rule and user rules set", got.BriefFixProfile, got.BriefFixTextRule, got.BriefFixUserRules)
	}
	for lane, wantReads := range map[string]int{"pi/m-own": 1, "claude/m-two": 1, "pi/m-three": 1} {
		if q.reads[lane] != wantReads {
			t.Errorf("reads[%s] = %d, want %d (all: %v)", lane, q.reads[lane], wantReads, q.reads)
		}
	}
}

func TestBriefFixersSkipped(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*flow.Request)
	}{
		{"spec tier", func(r *flow.Request) { r.Tier = flow.TierSpec }},
		{"brief only", func(r *flow.Request) { r.BriefOnly = true }},
		{"merge", func(r *flow.Request) { r.MergeSHA = "deadbeef" }},
		{"brief fixed", func(r *flow.Request) { r.BriefFixed = "T-1" }},
		{"no brief round", func(r *flow.Request) { r.NoBriefRound = true }},
		{"no brief reviewer", func(r *flow.Request) { r.BriefReviewer = flow.Lane{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			q := newQuotaTable(map[string]int{"pi/m-own": 80}, nil)
			e := fixerApp(t, &stderr, q, nil)
			e.p.Seats = map[string]config.SeatOverride{
				"brief-writer": {Harness: "pi", Model: "m-own", Profile: "p", TextRule: "r"},
			}
			req := fixerReq()
			tc.mutate(&req)
			got := e.a.briefFixers(context.Background(), e.l, e.p, req)
			if len(got.BriefFixers) != 0 || got.BriefFixProfile != "" || got.BriefFixTextRule != "" || got.BriefFixUserRules != "" {
				t.Fatalf("outside the gate got fixers %+v and texts %q / %q / %q, want all empty",
					got.BriefFixers, got.BriefFixProfile, got.BriefFixTextRule, got.BriefFixUserRules)
			}
			if len(q.reads) != 0 || stderr.Len() != 0 {
				t.Fatalf("outside the gate reads = %v, stderr = %q; want none", q.reads, stderr.String())
			}
		})
	}
}

func TestBriefFixersDropsLanes(t *testing.T) {
	window := fixerWindow()
	cases := []struct {
		name        string
		seat        config.SeatOverride
		models      map[string]config.ModelOverride
		missing     string
		percent     map[string]int
		fails       map[string]error
		want        []flow.Lane
		wantOwnLine bool
	}{
		{
			name: "entry with no model",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "pi", Model: "m-own"}, {Harness: "claude"}, {Harness: "pi", Model: "m-valid"},
			}},
			percent: map[string]int{"pi/m-own": 80, "pi/m-valid": 80},
			want:    []flow.Lane{{Harness: "pi", Model: "m-own"}, {Harness: "pi", Model: "m-valid"}},
		},
		{
			name: "entry harness not installed",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "omp", Model: "m-miss"}, {Harness: "claude", Model: "m-ok"},
			}},
			missing: "omp",
			percent: map[string]int{"pi/m-own": 80, "claude/m-ok": 80},
			want:    []flow.Lane{{Harness: "pi", Model: "m-own"}, {Harness: "claude", Model: "m-ok"}},
		},
		{
			name: "own lane harness not installed",
			seat: config.SeatOverride{Harness: "omp", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "claude", Model: "m-ok"},
			}},
			missing:     "omp",
			percent:     map[string]int{"claude/m-ok": 80},
			want:        []flow.Lane{{Harness: "claude", Model: "m-ok"}},
			wantOwnLine: true,
		},
		{
			name: "outside the models list",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Models: []string{"m-own", "m-ok"}, Lanes: []config.SeatLane{
				{Harness: "claude", Model: "m-bad"}, {Harness: "pi", Model: "m-ok"},
			}},
			percent: map[string]int{"pi/m-own": 80, "pi/m-ok": 80},
			want:    []flow.Lane{{Harness: "pi", Model: "m-own"}, {Harness: "pi", Model: "m-ok"}},
		},
		{
			name: "not_during window",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "claude", Model: "m-off"}, {Harness: "pi", Model: "m-ok"},
			}},
			models:  map[string]config.ModelOverride{"m-off": {NotDuring: []string{window}}},
			percent: map[string]int{"pi/m-own": 80, "pi/m-ok": 80},
			want:    []flow.Lane{{Harness: "pi", Model: "m-own"}, {Harness: "pi", Model: "m-ok"}},
		},
		{
			name: "no quota left",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "pi", Model: "m-own"}, {Harness: "claude", Model: "m-two"},
			}},
			percent: map[string]int{"pi/m-own": 0, "claude/m-two": 80},
			want:    []flow.Lane{{Harness: "claude", Model: "m-two"}},
		},
		{
			name: "under its ask line",
			seat: config.SeatOverride{Harness: "pi", Model: "m-own", Lanes: []config.SeatLane{
				{Harness: "pi", Model: "m-own"}, {Harness: "claude", Model: "m-two"},
			}},
			percent: map[string]int{"pi/m-own": 5, "claude/m-two": 80},
			want:    []flow.Lane{{Harness: "claude", Model: "m-two"}},
		},
		{
			name:  "quota unreadable keeps the lane",
			seat:  config.SeatOverride{Harness: "pi", Model: "m-own"},
			fails: map[string]error{"pi/m-own": errors.New("boom")},
			want:  []flow.Lane{{Harness: "pi", Model: "m-own"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			q := newQuotaTable(tc.percent, tc.fails)
			look := func(cmd string) (string, error) {
				if cmd == tc.missing {
					return "", errors.New("not found")
				}
				return "/bin/true", nil
			}
			e := fixerApp(t, &stderr, q, look)
			e.p.Seats = map[string]config.SeatOverride{"brief-writer": tc.seat}
			e.p.Models = tc.models

			got := e.a.briefFixers(context.Background(), e.l, e.p, fixerReq())
			if !slices.Equal(got.BriefFixers, tc.want) {
				t.Fatalf("BriefFixers = %+v, want %+v (stderr %q)", got.BriefFixers, tc.want, stderr.String())
			}
			ownLines := 0
			for _, line := range strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n") {
				if strings.HasPrefix(line, briefCorrectionPrefix) {
					ownLines++
				}
			}
			if tc.wantOwnLine && ownLines != 1 {
				t.Fatalf("own stderr lines = %d in %q, want 1", ownLines, stderr.String())
			}
			if !tc.wantOwnLine && ownLines != 0 {
				t.Fatalf("own stderr lines = %d in %q, want none", ownLines, stderr.String())
			}
			if tc.wantOwnLine && !strings.Contains(stderr.String(), briefCorrectionPrefix+"harness omp is not installed") {
				t.Fatalf("stderr = %q, want the missing harness reason", stderr.String())
			}
		})
	}
}

func TestBriefFixersNeverRefuses(t *testing.T) {
	cases := []struct {
		name         string
		hasSeat      bool
		seat         config.SeatOverride
		percent      map[string]int
		notified     bool
		wantOwnLine  bool
		wantReason   string
		wantZeroRead bool
	}{
		{name: "seat nobody set up", wantZeroRead: true},
		{
			name: "unknown actor on seat without lanes", hasSeat: true,
			seat:        config.SeatOverride{Actor: "Ghost"},
			wantOwnLine: true, wantReason: "unknown actor",
		},
		{
			name: "every lane has no quota left", hasSeat: true,
			seat:        config.SeatOverride{Lanes: []config.SeatLane{{Harness: "pi", Model: "m-a"}, {Harness: "claude", Model: "m-b"}}},
			percent:     map[string]int{"pi/m-a": 0, "claude/m-b": 0},
			notified:    true,
			wantOwnLine: true, wantReason: "no lane at or above its ask line",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			q := newQuotaTable(tc.percent, nil)
			e := fixerApp(t, &stderr, q, nil)
			if tc.hasSeat {
				e.p.Seats = map[string]config.SeatOverride{"brief-writer": tc.seat}
			}
			e.a.fallbackNotified = tc.notified

			got := e.a.briefFixers(context.Background(), e.l, e.p, fixerReq())
			if len(got.BriefFixers) != 0 {
				t.Fatalf("BriefFixers = %+v, want none", got.BriefFixers)
			}
			if e.a.fallbackNotified != tc.notified {
				t.Fatalf("fallbackNotified = %v, want %v restored", e.a.fallbackNotified, tc.notified)
			}
			if tc.wantZeroRead && len(q.reads) != 0 {
				t.Fatalf("quota reads = %v, want none", q.reads)
			}
			ownLines := 0
			for _, line := range strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n") {
				if strings.HasPrefix(line, briefCorrectionPrefix) {
					ownLines++
					if !strings.Contains(line, tc.wantReason) {
						t.Errorf("line = %q, want it to contain %q", line, tc.wantReason)
					}
				}
			}
			if tc.wantOwnLine {
				if ownLines != 1 {
					t.Fatalf("own stderr lines = %d in %q, want 1", ownLines, stderr.String())
				}
			} else if stderr.Len() != 0 {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
		})
	}
}
