package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// altsOf resolves e's request and returns the resolved request's reviewer
// alternatives.
func altsOf(t *testing.T, e *specResolveEnv) []flow.Lane {
	t.Helper()
	e.req.Tier = flow.TierReviewed
	req, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	return req.ReviewerAlts
}

// TestResolveRequestReviewerAltsExcludeWriterModel: the alternatives are the
// seat lane (none here) then the roster lanes, minus the writer's model, the
// chosen lane, and duplicates, in order.
func TestResolveRequestReviewerAltsExcludeWriterModel(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Roster = []config.Lane{
		{Harness: "pi", Model: "m1"},                      // the writer's model: dropped
		{Harness: "codex", Model: "rev", Effort: "low"},   // the chosen lane: dropped
		{Harness: "other", Model: "other-m", Effort: "d"}, // first that fits
		{Harness: "third", Model: "third-m"},              // second
		{Harness: "other", Model: "other-m"},              // duplicate: dropped
	}
	alts := altsOf(t, e)
	want := []flow.Lane{{Harness: "other", Model: "other-m", Effort: "d"}, {Harness: "third", Model: "third-m"}}
	if len(alts) != len(want) {
		t.Fatalf("ReviewerAlts = %+v, want %+v", alts, want)
	}
	for i := range want {
		if alts[i] != want[i] {
			t.Fatalf("ReviewerAlts[%d] = %+v, want %+v (all: %+v)", i, alts[i], want[i], alts)
		}
	}
}

// TestReviewerAltsActorBackedSeatLane: the reviewer seat's own lane is built
// by the existing resolver, so an actor-backed seat lane keeps the actor's
// workstation and carries the seat's actor.
func TestReviewerAltsActorBackedSeatLane(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Actors = []config.Actor{{Name: "SeatActor", Model: "seat-model", Workstations: []string{"pi"}}}
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Actor: "SeatActor"}}
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev"}

	alts := altsOf(t, e)
	want := flow.Lane{Harness: "pi", Model: "seat-model", Actor: "SeatActor"}
	if len(alts) != 1 || alts[0] != want {
		t.Fatalf("ReviewerAlts = %+v, want [%+v]", alts, want)
	}
}

var (
	solRev   = flow.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"}
	opusLane = config.Lane{Harness: "claude", Model: "opus"}
	glmLane  = config.Lane{Harness: "pi", Model: "kenari/glm-5-3", Effort: "medium"}
	flashLn  = config.Lane{Harness: "pi", Model: "kenari/glm-5-3-flash", Effort: "low"}
)

// altNames lists alts as harness/model.
func altNames(alts []flow.Lane) []string {
	var out []string
	for _, a := range alts {
		out = append(out, a.Harness+"/"+a.Model)
	}
	return out
}

func TestReviewerAltsAnthropicWriterPutsAnthropicLast(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Harness, e.req.Model = "claude", "sonnet"
	e.req.Reviewer = solRev
	e.p.Roster = []config.Lane{opusLane, glmLane}
	if got, want := altNames(altsOf(t, e)), []string{"pi/kenari/glm-5-3", "claude/opus"}; !slices.Equal(got, want) {
		t.Fatalf("alts = %v, want %v", got, want)
	}
}

func TestReviewerAltsNonAnthropicWriterKeepsOrder(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Harness, e.req.Model = "pi", "deepseek/deepseek-v4"
	e.req.Reviewer = solRev
	e.p.Roster = []config.Lane{opusLane, glmLane, flashLn}
	if got, want := altNames(altsOf(t, e)), []string{"claude/opus", "pi/kenari/glm-5-3", "pi/kenari/glm-5-3-flash"}; !slices.Equal(got, want) {
		t.Fatalf("alts = %v, want %v", got, want)
	}
}

// A reviewer named on the command line runs although the seat's saved model is
// one its models list refuses; the saved lane is only no alternative.
func TestReviewerAltsDropRefusedSavedLane(t *testing.T) {
	for _, actor := range []string{"", "ann"} {
		e := newSpecResolveEnv(t)
		e.p.Actors = []config.Actor{{Name: "ann", Model: "m2", Workstations: []string{"pi"}}}
		e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Models: []string{"m2", "m3"}, Actor: actor}}
		e.p.Roster = []config.Lane{{Harness: "pi", Model: "m3"}}
		for key, value := range map[string]string{"seat.code-reviewer.harness": "codex", "seat.code-reviewer.model": "old"} {
			if err := e.l.SetSetting(key, value); err != nil {
				t.Fatal(err)
			}
		}
		e.req.Reviewer = flow.Lane{Harness: "pi", Model: "m2"}
		if got, want := altNames(altsOf(t, e)), []string{"pi/m3"}; !slices.Equal(got, want) {
			t.Errorf("actor %q: alts = %v, want %v", actor, got, want)
		}
	}
}

func TestReviewerAltsSeatModelsExcludeFlash(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Harness, e.req.Model = "claude", "sonnet"
	e.req.Reviewer = solRev
	e.p.Roster = []config.Lane{opusLane, glmLane, flashLn}
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Models: []string{"openai/gpt-6.1-sol", "opus", "kenari/glm-5-3"}}}
	if got, want := altNames(altsOf(t, e)), []string{"pi/kenari/glm-5-3", "claude/opus"}; !slices.Equal(got, want) {
		t.Fatalf("alts = %v, want no flash and Anthropic last: %v", got, want)
	}
}

// repoProject loads this repository's own project.toml from a temp copy.
func repoProject(t *testing.T) (config.Project, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	repo := reportRepo(t)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), withoutWindows(data), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p, repo
}

// withoutWindows drops every not_during line and any models table left with no
// key, so a test of the roster order does not depend on the wall clock.
func withoutWindows(data []byte) []byte {
	var kept []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "not_during") {
			continue
		}
		kept = append(kept, line)
	}
	var out []string
	for i := 0; i < len(kept); i++ {
		line := kept[i]
		if strings.HasPrefix(strings.TrimSpace(line), "[models.") {
			hasKey := false
			for j := i + 1; j < len(kept); j++ {
				t := strings.TrimSpace(kept[j])
				if strings.HasPrefix(t, "[") {
					break
				}
				if t != "" && !strings.HasPrefix(t, "#") {
					hasKey = true
					break
				}
			}
			if !hasKey {
				continue
			}
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, "\n"))
}

func TestDocWriterTerraAllowedPreservesDefaults(t *testing.T) {
	p, _ := repoProject(t)
	writer, ok := p.Seat("doc-writer")
	if !ok {
		t.Fatal("doc-writer seat missing")
	}
	if writer.Lane.Harness != "pi" || writer.Lane.Model != "kenari/deepseek-v4-1-flash-1214" {
		t.Errorf("doc-writer default = %s/%s, want pi/kenari/deepseek-v4-1-flash-1214", writer.Lane.Harness, writer.Lane.Model)
	}
	if want := []string{"openai/gpt-6.2-sol", "opus", "kenari/deepseek-v4-1-flash-1214", "openai/gpt-6.1-terra", "openai/gpt-6.1-sol"}; !slices.Equal(writer.Models, want) {
		t.Errorf("doc-writer models = %v, want %v", writer.Models, want)
	}
	reviewer, ok := p.Seat("doc-reviewer")
	if !ok {
		t.Fatal("doc-reviewer seat missing")
	}
	if reviewer.Lane.Harness != "claude" || reviewer.Lane.Model != "opus" {
		t.Errorf("doc-reviewer default = %s/%s, want claude/opus", reviewer.Lane.Harness, reviewer.Lane.Model)
	}
	if want := []string{"openai/gpt-6.2-sol", "openai/gpt-6.1-sol", "opus"}; !slices.Equal(reviewer.Models, want) {
		t.Errorf("doc-reviewer models = %v, want %v", reviewer.Models, want)
	}
	if err := checkSeatModels(p, "doc-writer", flow.Lane{Harness: "pi", Model: "openai/gpt-6.1-terra"}); err != nil {
		t.Errorf("exact Terra refused: %v", err)
	}
	if err := checkSeatModels(p, "doc-writer", flow.Lane{Harness: "pi", Model: "openai/terra"}); err == nil {
		t.Error("openai/terra alias accepted, want refusal")
	}
	// The D-1073 pair: docs written on Sol and reviewed on Opus (D-418 keeps code review off Opus).
	if err := checkSeatModels(p, "doc-writer", flow.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"}); err != nil {
		t.Errorf("doc-writer Sol refused: %v", err)
	}
	if err := checkSeatModels(p, "doc-reviewer", flow.Lane{Harness: "claude", Model: "opus"}); err != nil {
		t.Errorf("doc-reviewer Opus refused: %v", err)
	}
	if err := checkSeatModels(p, "doc-reviewer", flow.Lane{Harness: "pi", Model: "kenari/muse-ember-1-1"}); err == nil {
		t.Error("doc-reviewer Ember 1.1 accepted, want refusal")
	}
	// D-1394: Sol moves up one generation; gpt-6.1-sol stays as the fallback.
	for _, seat := range []string{"code-reviewer", "doc-reviewer"} {
		for _, model := range []string{"openai/gpt-6.2-sol", "openai/gpt-6.1-sol"} {
			if err := checkSeatModels(p, seat, flow.Lane{Harness: "pi", Model: model}); err != nil {
				t.Errorf("%s %s refused: %v", seat, model, err)
			}
		}
	}
}

// TestSeatLanesWriterAndReviewerOrders: the writer seats try DS-1214 on pi,
// then Opus; brief-reviewer tries Sol on account B (pi-b), then Ember 1.1,
// then Opus; doc-reviewer runs on Opus only.
func TestSeatLanesWriterAndReviewerOrders(t *testing.T) {
	p, _ := repoProject(t)
	ds := config.Lane{Harness: "pi", Model: "kenari/deepseek-v4-1-flash-1214", Effort: "medium"}
	ember := config.Lane{Harness: "pi", Model: "kenari/muse-ember-1-1", Effort: "medium"}
	solB := config.Lane{Harness: "pi-b", Model: "openai/gpt-6.2-sol", Effort: "medium"}
	for _, name := range []string{"doc-writer", "brief-writer", "spec-writer"} {
		if seat, ok := p.Seat(name); !ok || !slices.Equal(seat.Order, []config.Lane{ds, opusLane}) {
			t.Errorf("%s lanes = %+v, want [%+v %+v]", name, seat.Order, ds, opusLane)
		}
	}
	if seat, ok := p.Seat("brief-reviewer"); !ok || !slices.Equal(seat.Order, []config.Lane{solB, ember, opusLane}) {
		t.Errorf("brief-reviewer lanes = %+v, want [%+v %+v %+v]", seat.Order, solB, ember, opusLane)
	}
	docReviewer, _ := p.Seat("doc-reviewer")
	if !slices.Equal(docReviewer.Order, []config.Lane{opusLane}) {
		t.Errorf("doc-reviewer lanes = %+v, want [%+v]", docReviewer.Order, opusLane)
	}
	if docReviewer.Lane != opusLane {
		t.Errorf("doc-reviewer lane = %+v, want %+v", docReviewer.Lane, opusLane)
	}
	briefReviewer, _ := p.Seat("brief-reviewer")
	briefLane := briefReviewer.Lane
	if briefLane == (config.Lane{}) {
		briefLane = briefReviewer.Order[0]
	}
	a := New(Opts{Stderr: io.Discard, Quota: newQuotaTable(map[string]int{"pi-b/openai/gpt-6.2-sol": 0, "pi/kenari/muse-ember-1-1": 0, "claude/opus": 50}, nil)})
	got, _, err := a.givenLane(context.Background(), nil, p, briefLane, briefReviewer.Order, "")
	if err != nil || got.Harness != opusLane.Harness || got.Model != opusLane.Model {
		t.Errorf("brief-reviewer with Sol and Ember 1.1 empty = %+v, %v, want %+v", got, err, opusLane)
	}
}

func TestWriterFallbackStaysFirstRosterLane(t *testing.T) {
	p, repo := repoProject(t)
	e := newSpecResolveEnv(t)
	e.p = p
	e.req.Harness, e.req.Model, e.req.Effort = "", "", ""
	e.req.Reviewer = flow.Lane{}
	e.req.Tier = flow.TierOneShot
	req, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if req.Harness != "pi" || req.Model != "kenari/glm-5-3-flash" {
		t.Fatalf("writer lane = %s/%s, want pi/kenari/glm-5-3-flash", req.Harness, req.Model)
	}
	if got := ReportInit(repo).Writer; got.Harness != "pi" || got.Model != "kenari/glm-5-3-flash" {
		t.Fatalf("init report writer = %+v, want pi/kenari/glm-5-3-flash", got)
	}
}

func TestReviewerAltsRosterAfterWriterLane(t *testing.T) {
	p, _ := repoProject(t)
	e := newSpecResolveEnv(t)
	e.p = p
	e.req.Harness, e.req.Model = "pi", "kenari/deepseek-v4-1-flash-1214"
	e.req.Reviewer = solRev
	want := []string{"pi-b/openai/gpt-6.2-sol", "pi/kenari/muse-ember-1-1", "claude/opus"}
	if got := altNames(altsOf(t, e)); !slices.Equal(got, want) {
		t.Fatalf("alts = %v, want %v (flash dropped by the allow list)", got, want)
	}
}

// TestRepoReviewerNeverMovesToAccountA runs on this repository's project file,
// for the code review and the brief round of one launch after another.
func TestRepoReviewerNeverMovesToAccountA(t *testing.T) {
	p, _ := repoProject(t)
	// D-3451: account A never starts by itself, so no roster entry and no seat
	// lane or failover entry uses pi with an openai model.
	for _, lane := range p.Roster {
		if lane.Harness == "pi" && strings.HasPrefix(lane.Model, "openai/") {
			t.Errorf("roster lane %+v uses OpenAI account A", lane)
		}
	}
	for _, name := range p.SeatNames() {
		seat, _ := p.Seat(name)
		for _, lane := range append(append([]config.Lane(nil), seat.Order...), seat.Failover...) {
			if lane.Harness == "pi" && strings.HasPrefix(lane.Model, "openai/") {
				t.Errorf("seat %s lane %+v uses OpenAI account A", name, lane)
			}
		}
	}
	quotas := map[string]int{
		"pi/kenari/deepseek-v4-1-flash-1214": 80, "pi/kenari/glm-5-3-flash": 80,
		"pi/openai/gpt-6.2-sol": 80, "pi/kenari/muse-ember-1-1": 80, "claude/opus": 80,
	}
	fails := map[string]error{}
	harnesses := filepath.Join(t.TempDir(), "harnesses.toml")
	if err := os.WriteFile(harnesses, []byte("[pi-b]\nkind = \"pi\"\ncmd = \"pi-b\"\nprompt_args = [\"{prompt}\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	e := newSpecResolveEnv(t)
	e.p = p
	e.a = New(Opts{Stderr: &stderr, Quota: newQuotaTable(quotas, fails), HarnessOverrides: harnesses,
		LookPath: func(string) (string, error) { return "/bin/true", nil }})
	e.req.Harness, e.req.Model = "pi", "kenari/deepseek-v4-1-flash-1214"
	e.req.Reviewer = flow.Lane{Harness: "pi-b", Model: "openai/gpt-6.2-sol"}
	e.req.Tier = flow.TierReviewed
	// The brief round's lane comes from the ledger settings, as in this repository.
	for key, value := range map[string]string{"seat.brief-reviewer.harness": "pi-b", "seat.brief-reviewer.model": "openai/gpt-6.2-sol"} {
		if err := e.l.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	lanes := func(state, harness, model string) {
		t.Helper()
		req, err := e.resolve(t)
		if err != nil {
			t.Fatalf("%s: resolveRequest: %v", state, err)
		}
		if req.Reviewer.Harness != harness || req.Reviewer.Model != model {
			t.Errorf("%s: reviewer = %+v, want %s/%s", state, req.Reviewer, harness, model)
		}
		brief, _, err := e.a.briefSeatLane(context.Background(), e.l, e.p,
			flow.Lane{Harness: req.Harness, Model: req.Model}, "code-reviewer", flow.Lane{})
		if err != nil || brief.Harness != harness || brief.Model != model {
			t.Errorf("%s: brief reviewer = %+v, %v, want %s/%s", state, brief, err, harness, model)
		}
	}

	quotas["pi-b/openai/gpt-6.2-sol"] = 1
	lanes("account B at 1 percent", "pi-b", "openai/gpt-6.2-sol")

	fails["pi-b/openai/gpt-6.2-sol"] = errors.New("boom")
	lanes("account B unreadable", "pi-b", "openai/gpt-6.2-sol")
	delete(fails, "pi-b/openai/gpt-6.2-sol")

	// Account A still has 80 percent left; the next lane is Ember 1.1.
	quotas["pi-b/openai/gpt-6.2-sol"] = 0
	stderr.Reset()
	lanes("account B used up", "pi", "kenari/muse-ember-1-1")
	if want := "quota: pi-b/openai/gpt-6.2-sol has 0 percent left; falling back"; strings.Count(stderr.String(), want) != 2 {
		t.Errorf("stderr = %q, want %q for the reviewer and for the brief round", stderr.String(), want)
	}

	quotas["pi-b/openai/gpt-6.2-sol"] = 80
	lanes("account B recovered", "pi-b", "openai/gpt-6.2-sol")

	quotas["pi/kenari/deepseek-v4-1-flash-1214"], quotas["pi/kenari/glm-5-3-flash"] = 0, 0
	if _, err := e.resolve(t); err == nil || !strings.Contains(err.Error(), "pi/kenari/glm-5-3-flash: 0 percent left") {
		t.Errorf("writer with its lanes used up: %v, want the refusal that names both writer lanes", err)
	}
}

// TestReviewerBefore: the request records the lanes the launch passed over for
// their quota before it took the reviewer, in pick order, and none for a reviewer
// a flag named.
func TestReviewerBefore(t *testing.T) {
	seat := func(o config.SeatOverride) map[string]config.SeatOverride {
		return map[string]config.SeatOverride{"code-reviewer": o}
	}
	roster := []config.Lane{{Harness: "codex", Model: "r1", Effort: "low"}, {Harness: "omp", Model: "r2"}}
	ann := []config.Actor{{Name: "ann", Model: "am", Workstations: []string{"codex", "omp"}}}
	for _, tc := range []struct {
		name     string
		seats    map[string]config.SeatOverride
		actors   []config.Actor
		roster   []config.Lane
		quotas   map[string]int
		reviewer flow.Lane
		tier     string // reviewed when empty
		want     string
		before   []string
	}{
		{name: "nothing passed over", roster: roster, quotas: map[string]int{"codex/r1": 80}, want: "codex/r1"},
		{name: "the seat lane is empty", seats: seat(config.SeatOverride{Harness: "claude", Model: "s"}), roster: roster,
			quotas: map[string]int{"claude/s": 0, "codex/r1": 80}, want: "codex/r1", before: []string{"claude/s"}},
		{name: "the seat lane is under its ask line", seats: seat(config.SeatOverride{Harness: "claude", Model: "s"}), roster: roster,
			quotas: map[string]int{"claude/s": 5, "codex/r1": 80}, want: "codex/r1", before: []string{"claude/s"}},
		{name: "the seat lane and the first roster lane", seats: seat(config.SeatOverride{Harness: "claude", Model: "s"}), roster: roster,
			quotas: map[string]int{"claude/s": 0, "codex/r1": 0, "omp/r2": 80}, want: "omp/r2", before: []string{"claude/s", "codex/r1"}},
		{name: "the roster order", roster: roster, quotas: map[string]int{"codex/r1": 0, "omp/r2": 80}, want: "omp/r2", before: []string{"codex/r1"}},
		{name: "the first workstation of an actor", seats: seat(config.SeatOverride{Actor: "ann"}), actors: ann,
			quotas: map[string]int{"codex/am": 0, "omp/am": 80}, want: "omp/am", before: []string{"codex/am"}},
		{name: "the writer's model", seats: seat(config.SeatOverride{Harness: "claude", Model: "m1"}), roster: roster,
			quotas: map[string]int{"claude/m1": 0, "codex/r1": 80}, want: "codex/r1"},
		{name: "a seat with only a model", seats: seat(config.SeatOverride{Model: "r1"}), roster: append([]config.Lane{{Harness: "claude", Model: "x"}}, append(roster, config.Lane{Harness: "omp", Model: "r1"})...),
			quotas: map[string]int{"claude/x": 0, "codex/r1": 0, "omp/r2": 0, "omp/r1": 80}, want: "omp/r1", before: []string{"codex/r1"}},
		{name: "a lane the spec writer's pick passed over", tier: flow.TierSpec, seats: map[string]config.SeatOverride{"spec-writer": {Harness: "claude", Model: "s0", Lanes: []config.SeatLane{{Harness: "omp", Model: "s1"}}}}, roster: roster,
			quotas: map[string]int{"claude/s0": 0, "omp/s1": 80, "codex/r1": 80}, want: "codex/r1"},
		{name: "a reviewer flag", roster: roster, quotas: map[string]int{"claude/named": 0, "codex/r1": 80},
			reviewer: flow.Lane{Harness: "claude", Model: "named"}, want: "codex/r1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			e.a = New(Opts{Stderr: io.Discard, Quota: newQuotaTable(tc.quotas, nil)})
			e.p.Seats, e.p.Actors, e.p.Roster = tc.seats, tc.actors, tc.roster
			e.req.Tier, e.req.Reviewer = cmp.Or(tc.tier, flow.TierReviewed), tc.reviewer
			req, err := e.resolve(t)
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got := laneName(req.Reviewer); got != tc.want {
				t.Errorf("reviewer = %s, want %s", got, tc.want)
			}
			if got := altNames(req.ReviewerBefore); !slices.Equal(got, tc.before) {
				t.Errorf("ReviewerBefore = %v, want %v", got, tc.before)
			}
		})
	}
}
