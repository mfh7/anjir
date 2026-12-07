package app

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefLaneEnv is a bare App and an open ledger, enough for briefLane.
type briefLaneEnv struct {
	a *App
	l *ledger.Ledger
	p config.Project
}

func newBriefLaneEnv(t *testing.T) *briefLaneEnv {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return &briefLaneEnv{
		a: New(Opts{Stderr: io.Discard}),
		l: l,
		p: config.Project{TestCmd: "true"},
	}
}

// TestBriefLaneOneShotGetsReviewer: a run takes the brief-reviewer seat's own
// lane when it runs another model, and none when it does not.
func TestBriefLaneOneShotGetsReviewer(t *testing.T) {
	e := newBriefLaneEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"brief-reviewer": {Harness: "claude", Model: "m1"},
	}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", ReviewerSeat: "code-reviewer"}
	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want %+v", got.BriefReviewer, want)
	}

	// A reviewer seat on the writer's own model is no reviewer for the brief.
	e.p.Seats["brief-reviewer"] = config.SeatOverride{Harness: "pi", Model: "m2"}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with the writer's model: %v", err)
	}
	if got.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("BriefReviewer = %+v, want none on the writer's model", got.BriefReviewer)
	}

	// A reviewed run takes the brief-reviewer seat's lane, not its reviewer's.
	e.p.Seats["brief-reviewer"] = config.SeatOverride{Harness: "claude", Model: "m1"}
	reviewed := flow.Request{Title: "Reviewed", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, Reviewer: flow.Lane{Harness: "codex", Model: "m9"}, ReviewerSeat: "code-reviewer"}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, reviewed)
	if err != nil {
		t.Fatalf("briefLane for the reviewed tier: %v", err)
	}
	if got.BriefReviewer.Harness != "claude" || got.BriefReviewer.Model != "m1" {
		t.Fatalf("reviewed BriefReviewer = %+v, want the brief-reviewer seat's lane", got.BriefReviewer)
	}
}

// TestBriefLaneFixedSpecKeepsChildLane: a fixed spec parent keeps its reviewer
// lane for the children, and its brief lane, which the children inherit
// (specrun.go), is the brief-reviewer seat's, not the reviewer's.
func TestBriefLaneFixedSpecKeepsChildLane(t *testing.T) {
	e := newBriefLaneEnv(t)
	blocked, err := e.l.NewTask("Brief", flow.TierSpec, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(blocked, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(blocked, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	req := flow.Request{
		Title: "Build", Prompt: "build", Harness: "pi", Model: "m2",
		Tier: flow.TierSpec, Reviewer: flow.Lane{Harness: "claude", Model: "m1"},
		ReviewerSeat: "code-reviewer", BriefFixed: blocked,
	}
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "codex", Model: "m3"}}
	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if want := (flow.Lane{Harness: "codex", Model: "m3"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want the brief-reviewer seat's %+v", got.BriefReviewer, want)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.Reviewer != want {
		t.Fatalf("Reviewer = %+v, want the reviewer lane %+v kept for the children", got.Reviewer, want)
	}
}

// TestBriefFixedRefusesUnknownOrAnswered: --brief-fixed needs a stopped task
// with a blocking brief verdict, and the same task may be answered only once.
func TestBriefFixedRefusesUnknownOrAnswered(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()

	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: "T-9"}); err == nil || !strings.Contains(err.Error(), "T-9") {
		t.Fatalf("unknown task error = %v, want it to name T-9", err)
	}

	id, err := e.l.NewTask("Brief", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err == nil || !strings.Contains(err.Error(), "not stopped") {
		t.Fatalf("open task error = %v, want a not-stopped refusal", err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err == nil || !strings.Contains(err.Error(), "brief: blocking") {
		t.Fatalf("stopped task error = %v, want a missing blocking verdict refusal", err)
	}
	if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err != nil {
		t.Fatalf("briefLane with an answered brief: %v", err)
	}

	other, err := e.l.NewTask("Answer", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(other, "verdict", "brief: gaps of "+id+" answered"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Fatalf("answered task error = %v, want an already-answered refusal", err)
	}

	// A claim holds the answer even before its verdict is recorded.
	claimed, err := e.l.NewTask("Claim", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(claimed, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(claimed, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	owner, err := e.l.NewTask("Owner", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := e.l.Claim(flow.BriefFixedKey(claimed), owner, time.Hour); err != nil || !won {
		t.Fatalf("Claim = %v, %v; want the winner", won, err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: claimed}); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Fatalf("claimed task error = %v, want an already-answered refusal", err)
	}
}

// TestBriefFixedRefusesUnchangedBrief: --brief-fixed refuses a brief that is
// the same text the stopped task ran, and accepts a changed one.
func TestBriefFixedRefusesUnchangedBrief(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()
	id, err := e.l.NewTask("Brief", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{Title: "Brief", Prompt: "the old brief"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetTaskRequest(id, string(stored), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	_, err = e.a.briefLane(ctx, e.l, e.p, flow.Request{Prompt: "the old brief", BriefFixed: id})
	want := "--brief-fixed " + id + ": the brief is the same text " + id + " ran (1 line, 13 bytes); patch the brief before the relaunch"
	if err == nil || err.Error() != want {
		t.Fatalf("unchanged brief error = %v, want %q", err, want)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Prompt: "the patched brief", BriefFixed: id}); err != nil {
		t.Fatalf("briefLane with a patched brief: %v", err)
	}
}

// decidedEnv is a briefLaneEnv whose App carries a decision, so a one-shot
// accepts reviewer flags as the brief round's lane.
func decidedEnv(t *testing.T, decision string) *briefLaneEnv {
	t.Helper()
	e := newBriefLaneEnv(t)
	e.a = New(Opts{Stderr: io.Discard, SkipOverrideGuard: true, Decision: decision})
	return e
}

// TestOneShotReviewerFlagsSetBriefLane: on a one-shot, reviewer flags backed by
// a decision fill the brief lane only, and the flow sees no reviewer lane.
func TestOneShotReviewerFlagsSetBriefLane(t *testing.T) {
	e := decidedEnv(t, "D-1")
	req := flow.Request{
		Title: "One", Prompt: "work", Harness: "pi", Model: "m2",
		Reviewer: flow.Lane{Harness: "claude", Model: "m1"},
	}
	got, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want %+v", got.BriefReviewer, want)
	}
	if got.Reviewer != (flow.Lane{}) {
		t.Fatalf("Reviewer = %+v, want none on a one-shot", got.Reviewer)
	}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, got)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer after briefLane = %+v, want %+v", got.BriefReviewer, want)
	}
}

// TestOneShotReviewerFlagsSameModelRefused: the brief reviewer may not run the
// writer's model.
func TestOneShotReviewerFlagsSameModelRefused(t *testing.T) {
	e := decidedEnv(t, "D-1")
	req := flow.Request{
		Title: "One", Prompt: "work", Harness: "pi", Model: "m2",
		Reviewer: flow.Lane{Harness: "pi", Model: "m2"},
	}
	_, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
	if err == nil || !strings.Contains(err.Error(), "the brief reviewer must run a different model than the writer") {
		t.Fatalf("resolveRequest error = %v, want the same-model refusal", err)
	}
}

// TestOneShotReviewerFlagsNeedDecision: without a decision the one-shot keeps
// the old refusal, with the hint that a decision makes the flags the brief lane.
func TestOneShotReviewerFlagsNeedDecision(t *testing.T) {
	e := decidedEnv(t, "")
	req := flow.Request{
		Title: "One", Prompt: "work", Harness: "pi", Model: "m2",
		Reviewer: flow.Lane{Harness: "claude", Model: "m1"},
	}
	_, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
	if err == nil {
		t.Fatal("resolveRequest accepted reviewer flags on a one-shot without a decision")
	}
	for _, want := range []string{"need the reviewed or spec tier", "--decision D-n makes them the brief round's lane only"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want it to contain %q", err, want)
		}
	}
}

// TestBriefLaneKeepsDecidedLane: a brief lane already set by the decision is
// not replaced by the reviewer seat's lane.
func TestBriefLaneKeepsDecidedLane(t *testing.T) {
	e := newBriefLaneEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"code-reviewer": {Harness: "other", Model: "m3"},
	}
	req := flow.Request{
		Title: "One", Prompt: "work", Harness: "pi", Model: "m2",
		ReviewerSeat:  "code-reviewer",
		BriefReviewer: flow.Lane{Harness: "claude", Model: "m1"},
	}
	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want the decided lane %+v", got.BriefReviewer, want)
	}
}

// TestReviewedTierReviewerFlagsUnchanged: a reviewed run still takes the flags
// as its reviewer lane; the brief takes the brief-reviewer seat's lane.
func TestReviewedTierReviewerFlagsUnchanged(t *testing.T) {
	e := decidedEnv(t, "D-1")
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "codex", Model: "m3"}}
	req := flow.Request{
		Title: "Reviewed", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, Reviewer: flow.Lane{Harness: "claude", Model: "m1"},
	}
	got, err := e.a.resolveRequest(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.Reviewer != want {
		t.Fatalf("Reviewer = %+v, want %+v", got.Reviewer, want)
	}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, got)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if want := (flow.Lane{Harness: "codex", Model: "m3"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want %+v", got.BriefReviewer, want)
	}
}
