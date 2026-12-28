package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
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

// TestReviewerAltsKeepZeroQuota: an alternative with no quota left is kept in
// its place with one line, for the reset may come before the review; so is a
// seat lane, even when a second read of it would differ.
func TestReviewerAltsKeepZeroQuota(t *testing.T) {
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
	want := []flow.Lane{{Harness: "pi", Model: "m2"}, {Harness: "codex", Model: "m3"}, {Harness: "omp", Model: "m4"}}
	if len(alts) != len(want) {
		t.Fatalf("alts = %+v, want %+v", alts, want)
	}
	for i := range want {
		if alts[i] != want[i] {
			t.Fatalf("alts[%d] = %+v, want %+v (all: %+v)", i, alts[i], want[i], alts)
		}
	}
	for _, line := range []string{
		"quota: reviewer alternative pi/m2 has 0 percent left now; kept, and a review round that reaches it reads its quota again\n",
		"warning: omp/m4: quota unreadable, launching anyway: boom\n",
	} {
		if !strings.Contains(stderr.String(), line) {
			t.Errorf("stderr = %q, want %q", stderr.String(), line)
		}
	}

	// A seat lane with no quota left is kept with the same line. It goes last here:
	// the writer is an Anthropic model.
	stderr.Reset()
	q.percent["claude/seat0"] = 0
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Harness: "claude", Model: "seat0"}}
	alts, err = e.a.reviewerAlts(context.Background(), e.l, e.p, worker, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts with an empty seat lane: %v", err)
	}
	if len(alts) != 4 || alts[3] != (flow.Lane{Harness: "claude", Model: "seat0"}) {
		t.Fatalf("alts = %+v, want the empty seat lane last", alts)
	}
	if want := "quota: reviewer alternative claude/seat0 has 0 percent left now; kept, and a review round that reaches it reads its quota again\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// The fill's 0 percent counts: a later read under the ask line, as a quota_cmd
	// can give, does not drop the seat lane.
	e.a = New(Opts{Stderr: &stderr, Quota: recoveringQuota{newQuotaTable(map[string]int{"claude/seat0": 0}, nil)}})
	alts, err = e.a.reviewerAlts(context.Background(), e.l, e.p, worker, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts with a recovering seat lane: %v", err)
	}
	if !slices.Contains(alts, flow.Lane{Harness: "claude", Model: "seat0"}) {
		t.Fatalf("alts = %+v, want the seat lane kept", alts)
	}
}

// recoveringQuota reads a lane as its table says once, and as 5 percent after.
type recoveringQuota struct{ *quotaTable }

func (q recoveringQuota) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	r, ok, err := q.quotaTable.Read(ctx, lane)
	if q.reads[lane.Harness+"/"+lane.Model] > 1 {
		r.Percent = 5
	}
	return r, ok, err
}

// TestBriefLaneZeroQuotaNoReviewer: a brief reviewer lane with no quota left
// falls back to a roster lane on another model, and with none left the brief
// round has no reviewer.
func TestBriefLaneZeroQuotaNoReviewer(t *testing.T) {
	e := newBriefLaneEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"claude/m1": 0}, nil)
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "claude", Model: "m1", Lanes: testOrder}}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", ReviewerSeat: "code-reviewer"}

	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if got.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("BriefReviewer = %+v, want none", got.BriefReviewer)
	}
	if want := "quota: claude/m1 has 0 percent left and no seat lane to fall back to; the brief round has no reviewer\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// An installed entry of the seat's lanes takes the fallback.
	stderr.Reset()
	q.percent["pi/openai/gpt-6.2-sol"] = 80
	e.a = New(Opts{Stderr: &stderr, Quota: q, LookPath: func(string) (string, error) { return "/bin/true", nil }})
	got, err = e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with a fallback: %v", err)
	}
	if got.BriefReviewer.Harness != "pi" || got.BriefReviewer.Model != "openai/gpt-6.2-sol" {
		t.Fatalf("BriefReviewer = %+v, want the first entry pi/openai/gpt-6.2-sol", got.BriefReviewer)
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

// emptyActor is an actor whose two workstations have no quota left in
// actorEmptyQuota.
var emptyActor = []config.Actor{{Name: "Ann", Model: "m-a", Workstations: []string{"pi", "claude"}}}

var actorEmptyQuota = orderQuota{"pi/m-a": 0, "claude/m-a": 0}

// TestBriefWriterActorEmptyFallsBackInSeatLanes: a brief writer whose actor has
// no workstation with quota left takes the first lane of its own seat lanes
// (D-2634).
func TestBriefWriterActorEmptyFallsBackInSeatLanes(t *testing.T) {
	a, l, stderr := orderEnv(t, []string{"pi", "claude"}, actorEmptyQuota, nil)
	p := config.Project{TestCmd: "true", Actors: emptyActor, Seats: map[string]config.SeatOverride{"brief-writer": {Actor: "Ann", Lanes: testOrder}}}
	lane, actor, err := a.briefWriterLane(context.Background(), l, p)
	if err != nil || laneName(lane) != "pi/openai/gpt-6.2-sol" || actor != "" {
		t.Fatalf("briefWriterLane = %s, %q, %v; want pi/openai/gpt-6.2-sol and no actor", laneName(lane), actor, err)
	}
	if want := "falling back in seat order to pi/openai/gpt-6.2-sol"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

// TestBriefRoundActorEmptyFallsBackInSeatLanes: a brief-reviewer seat whose
// actor has no workstation with quota left reviews the brief on a lane of its
// own seat lanes, not with no reviewer (D-2634).
func TestBriefRoundActorEmptyFallsBackInSeatLanes(t *testing.T) {
	a, l, _ := orderEnv(t, []string{"pi", "claude"}, actorEmptyQuota, nil)
	p := config.Project{TestCmd: "true", Actors: emptyActor, Seats: map[string]config.SeatOverride{"brief-reviewer": {Actor: "Ann", Lanes: testOrder}}}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "codex", Model: "w1", ReviewerSeat: "code-reviewer"}
	got, err := a.briefLane(context.Background(), l, p, req)
	if err != nil || laneName(got.BriefReviewer) != "pi/openai/gpt-6.2-sol" {
		t.Fatalf("briefLane = %s, %v; want pi/openai/gpt-6.2-sol", laneName(got.BriefReviewer), err)
	}
}

// TestActorEmptyRoleSeatKeepsRefusal: the writer role's actor with no
// workstation with quota left is still refused, never filled from the roster.
func TestActorEmptyRoleSeatKeepsRefusal(t *testing.T) {
	a, l, _ := orderEnv(t, []string{"pi", "claude", "codex"}, actorEmptyQuota, nil)
	roster := []config.Lane{{Harness: "codex", Model: "r1"}}
	p := config.Project{TestCmd: "true", Actors: emptyActor, Roster: roster, Seats: map[string]config.SeatOverride{"code-writer": {Actor: "Ann"}}}
	got, _, err := a.fillLaneFallback(context.Background(), l, p, flow.Lane{}, "code-writer", "", roster, roster, "", nil)
	if err == nil || !strings.Contains(err.Error(), `actor "Ann"`) {
		t.Fatalf("fillLaneFallback = %s, %v; want the actor's refusal", laneName(got), err)
	}
}
