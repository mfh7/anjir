package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// quotaTable is a fake quota reader keyed by "harness/model": the percent a
// lane has, the lanes whose read fails, and how often each lane was read.
type quotaTable struct {
	percent map[string]int
	fails   map[string]error
	reads   map[string]int
}

func newQuotaTable(percent map[string]int, fails map[string]error) *quotaTable {
	return &quotaTable{percent: percent, fails: fails, reads: map[string]int{}}
}

func (q *quotaTable) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	key := lane.Harness + "/" + lane.Model
	q.reads[key]++
	if err, ok := q.fails[key]; ok {
		return quota.Reading{}, true, err
	}
	p, ok := q.percent[key]
	if !ok {
		return quota.Reading{}, false, nil
	}
	return quota.Reading{Percent: p}, true, nil
}

// TestReviewerAltsDropZeroQuota: an alternative with no quota left is dropped
// with one line, one whose read fails is kept with a warning, and a seat lane
// with no quota left is dropped without an error.
func TestReviewerAltsDropZeroQuota(t *testing.T) {
	e := newSpecResolveEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"pi/m2": 0, "codex/m3": 50}, map[string]error{"omp/m4": errors.New("boom")})
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Roster = []config.Lane{
		{Harness: "pi", Model: "m2"},
		{Harness: "codex", Model: "m3"},
		{Harness: "omp", Model: "m4"},
	}
	worker := flow.Lane{Harness: "claude", Model: "w1"}
	alts, err := e.a.reviewerAlts(context.Background(), e.l, e.p, worker, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts: %v", err)
	}
	want := []flow.Lane{{Harness: "codex", Model: "m3"}, {Harness: "omp", Model: "m4"}}
	if len(alts) != len(want) {
		t.Fatalf("alts = %+v, want %+v", alts, want)
	}
	for i := range want {
		if alts[i] != want[i] {
			t.Fatalf("alts[%d] = %+v, want %+v (all: %+v)", i, alts[i], want[i], alts)
		}
	}
	for _, line := range []string{
		"quota: dropped reviewer alternative pi/m2: 0 percent left\n",
		"warning: omp/m4: quota unreadable, launching anyway: boom\n",
	} {
		if !strings.Contains(stderr.String(), line) {
			t.Errorf("stderr = %q, want %q", stderr.String(), line)
		}
	}

	// A seat lane with no quota left is dropped with the same line, not an error.
	stderr.Reset()
	q.percent["claude/seat0"] = 0
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Harness: "claude", Model: "seat0"}}
	alts, err = e.a.reviewerAlts(context.Background(), e.l, e.p, worker, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts with an empty seat lane: %v", err)
	}
	for _, alt := range alts {
		if alt.Harness == "claude" && alt.Model == "seat0" {
			t.Fatalf("alts = %+v, want the empty seat lane dropped", alts)
		}
	}
	if want := "quota: dropped reviewer alternative claude/seat0: 0 percent left\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestBriefLaneZeroQuotaNoReviewer: a brief reviewer lane with no quota left
// falls back to a roster lane on another model, and with none left the brief
// round has no reviewer.
func TestBriefLaneZeroQuotaNoReviewer(t *testing.T) {
	e := newBriefLaneEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"claude/m1": 0}, nil)
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "claude", Model: "m1"}}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", ReviewerSeat: "code-reviewer"}

	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if got.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("BriefReviewer = %+v, want none", got.BriefReviewer)
	}
	if want := "quota: claude/m1 has 0 percent left and no built-in lane to fall back to; the brief round has no reviewer\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// An installed entry of the seat's built-in order takes the fallback.
	stderr.Reset()
	q.percent["pi/openai/gpt-6.2-sol"] = 80
	e.a = New(Opts{Stderr: &stderr, Quota: q, LookPath: func(string) (string, error) { return "/bin/true", nil }})
	got, err = e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with a fallback: %v", err)
	}
	if got.BriefReviewer.Harness != "pi" || got.BriefReviewer.Model != "openai/gpt-6.2-sol" {
		t.Fatalf("BriefReviewer = %+v, want the first built-in entry pi/openai/gpt-6.2-sol", got.BriefReviewer)
	}
	if want := "quota: claude/m1 has 0 percent left; falling back"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr.String(), want)
	}
}

// continueZeroEnv is a stored reviewed task whose writer is pi/m2, enough for a
// continue that changes the reviewer lane (on a one-shot the flags name the
// brief lane, which falls back in the brief-reviewer seat's order).
func continueZeroEnv(t *testing.T) (string, *ledger.Ledger) {
	t.Helper()
	l := boardTestLedger(t)
	if _, err := l.AddDecision("continue the reviewer", "reviewer pi m3", "user", ""); err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("Continue", flow.TierReviewed, "t/continue")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(flow.Request{
		Title: "Continue", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, ReviewerSeat: "code-reviewer", Seat: "code-writer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), ""); err != nil {
		t.Fatal(err)
	}
	return id, l
}

// TestContinueReviewerZeroQuotaRefused: a continue reviewer lane with no quota
// left falls back to a roster lane on another model, and with none left the
// continue is refused with the reading.
func TestContinueReviewerZeroQuotaRefused(t *testing.T) {
	id, h := continueZeroEnv(t)
	var stderr bytes.Buffer
	a := New(Opts{Decision: "D-1", Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/m3": 0, "codex/m4": 80}, nil)})

	opts, err := a.continueOptions(context.Background(), h, config.Project{Roster: []config.Lane{{Harness: "codex", Model: "m4"}}}, id, flow.Lane{Harness: "pi", Model: "m3"})
	if err != nil {
		t.Fatalf("continueOptions: %v", err)
	}
	if opts.Reviewer.Harness != "codex" || opts.Reviewer.Model != "m4" {
		t.Fatalf("reviewer = %s/%s, want codex/m4", opts.Reviewer.Harness, opts.Reviewer.Model)
	}
	if want := "quota: pi/m3 has 0 percent left; falling back in roster order to codex/m4\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// With no roster lane left the continue is refused with the reading.
	_, err = a.continueOptions(context.Background(), h, config.Project{}, id, flow.Lane{Harness: "pi", Model: "m3"})
	if !errors.Is(err, errQuotaEmpty) {
		t.Fatalf("error = %v, want it to wrap errQuotaEmpty", err)
	}
	if !strings.Contains(err.Error(), "pi/m3") {
		t.Errorf("error = %q, want it to name pi/m3", err)
	}
}

// TestContinueReviewerZeroFallbackSkipsWriterModel: the fallback never takes a
// roster lane on the writer's model, so a continue is not refused for one.
func TestContinueReviewerZeroFallbackSkipsWriterModel(t *testing.T) {
	id, h := continueZeroEnv(t)
	var stderr bytes.Buffer
	a := New(Opts{Decision: "D-1", Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/m3": 0, "codex/m4": 80}, nil)})
	p := config.Project{Roster: []config.Lane{{Harness: "pi", Model: "m2"}, {Harness: "codex", Model: "m4"}}}

	opts, err := a.continueOptions(context.Background(), h, p, id, flow.Lane{Harness: "pi", Model: "m3"})
	if err != nil {
		t.Fatalf("continueOptions: %v", err)
	}
	if opts.Reviewer.Harness != "codex" || opts.Reviewer.Model != "m4" {
		t.Fatalf("reviewer = %s/%s, want codex/m4", opts.Reviewer.Harness, opts.Reviewer.Model)
	}
	if want := "quota: pi/m3 has 0 percent left; falling back in roster order to codex/m4\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestActorGivenHarnessZeroFallsBack: a harness from a seat setting with no
// quota left falls back to the roster and leaves the actor unrecorded.
func TestActorGivenHarnessZeroFallsBack(t *testing.T) {
	e := newSpecResolveEnv(t)
	var stderr bytes.Buffer
	e.a = New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"claude/m1": 0, "pi/m2": 80}, nil)})
	e.p.Actors = []config.Actor{{Name: "Sule", Model: "gpt-6.1-sol", Workstations: []string{"claude"}}}
	e.p.Seats = map[string]config.SeatOverride{"code-writer": {Actor: "Sule"}}
	e.p.Roster = []config.Lane{{Harness: "pi", Model: "m2", Effort: "high"}}
	for key, value := range map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model": "m1"} {
		if err := e.l.SetSetting(key, value); err != nil {
			t.Fatalf("SetSetting %s: %v", key, err)
		}
	}

	got, actor, err := e.a.fillLaneFallback(context.Background(), e.l, e.p, flow.Lane{}, "code-writer", "", nil, e.p.Roster, "", nil)
	if err != nil {
		t.Fatalf("fillLaneFallback: %v", err)
	}
	if want := (flow.Lane{Harness: "pi", Model: "m2", Effort: "high"}); got != want {
		t.Fatalf("lane = %+v, want %+v", got, want)
	}
	if actor != "" {
		t.Errorf("actor = %q, want none after a fallback", actor)
	}
	if want := "quota: claude/m1 has 0 percent left; falling back in roster order to pi/m2\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}
