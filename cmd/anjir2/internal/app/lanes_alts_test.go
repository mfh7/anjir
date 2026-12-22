package app

import (
	"context"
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
	if writer.Lane.Harness != "claude" || writer.Lane.Model != "opus" {
		t.Errorf("doc-writer default = %s/%s, want claude/opus", writer.Lane.Harness, writer.Lane.Model)
	}
	if want := []string{"openai/gpt-6.2-sol", "opus", "kenari/glm-5-3", "openai/gpt-6.1-terra", "openai/gpt-6.1-sol"}; !slices.Equal(writer.Models, want) {
		t.Errorf("doc-writer models = %v, want %v", writer.Models, want)
	}
	reviewer, ok := p.Seat("doc-reviewer")
	if !ok {
		t.Fatal("doc-reviewer seat missing")
	}
	if reviewer.Lane.Harness != "pi-b" || reviewer.Lane.Model != "openai/gpt-6.2-sol" {
		t.Errorf("doc-reviewer default = %s/%s, want pi-b/openai/gpt-6.2-sol", reviewer.Lane.Harness, reviewer.Lane.Model)
	}
	if want := []string{"openai/gpt-6.2-sol", "openai/gpt-6.1-sol", "kenari/glm-5-3", "opus"}; !slices.Equal(reviewer.Models, want) {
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
	// D-1394: Sol moves up one generation; gpt-6.1-sol stays as the fallback.
	for _, seat := range []string{"code-reviewer", "doc-reviewer"} {
		for _, model := range []string{"openai/gpt-6.2-sol", "openai/gpt-6.1-sol"} {
			if err := checkSeatModels(p, seat, flow.Lane{Harness: "pi", Model: model}); err != nil {
				t.Errorf("%s %s refused: %v", seat, model, err)
			}
		}
	}
}

// TestOpenAILanesAccountBFirst: every seat with an OpenAI lane tries account B
// (pi-b), then account A (pi), then Opus; a doc reviewer whose account B is
// empty runs on account A.
func TestOpenAILanesAccountBFirst(t *testing.T) {
	p, _ := repoProject(t)
	accountA := config.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}
	order := []config.Lane{{Harness: "pi-b", Model: "openai/gpt-6.2-sol"}, accountA, opusLane}
	for _, name := range []string{"doc-writer", "doc-reviewer", "brief-reviewer", "spec-writer"} {
		if seat, ok := p.Seat(name); !ok || !slices.Equal(seat.Order, order) {
			t.Errorf("%s lanes = %+v, want %+v", name, seat.Order, order)
		}
	}
	seat, _ := p.Seat("doc-reviewer")
	a := New(Opts{Stderr: io.Discard, Quota: newQuotaTable(map[string]int{"pi-b/openai/gpt-6.2-sol": 0, "pi/openai/gpt-6.2-sol": 50, "claude/opus": 50}, nil)})
	got, _, err := a.givenLane(context.Background(), nil, p, seat.Lane, seat.Order, "")
	if err != nil || got.Harness != accountA.Harness || got.Model != accountA.Model {
		t.Errorf("doc-reviewer with account B empty = %+v, %v, want %+v", got, err, accountA)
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
	e.req.Harness, e.req.Model = "pi", "deepseek/deepseek-v4"
	e.req.Reviewer = solRev
	want := []string{"pi/kenari/glm-5-3"}
	if got := altNames(altsOf(t, e)); !slices.Equal(got, want) {
		t.Fatalf("alts = %v, want %v (flash dropped by the allow list)", got, want)
	}
}
