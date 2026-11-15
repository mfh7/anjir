package app

import (
	"context"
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

// TestBriefLaneOneShotGetsReviewer: a one-shot run takes the code-reviewer
// seat's own lane when it runs another model, and none when it does not.
func TestBriefLaneOneShotGetsReviewer(t *testing.T) {
	e := newBriefLaneEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"code-reviewer": {Harness: "claude", Model: "m1"},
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
	e.p.Seats["code-reviewer"] = config.SeatOverride{Harness: "pi", Model: "m2"}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with the writer's model: %v", err)
	}
	if got.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("BriefReviewer = %+v, want none on the writer's model", got.BriefReviewer)
	}

	// A reviewed run keeps its reviewer lane for the brief.
	reviewed := flow.Request{Title: "Reviewed", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, Reviewer: flow.Lane{Harness: "claude", Model: "m1"}, ReviewerSeat: "code-reviewer"}
	got, err = e.a.briefLane(context.Background(), e.l, e.p, reviewed)
	if err != nil {
		t.Fatalf("briefLane for the reviewed tier: %v", err)
	}
	if got.BriefReviewer.Harness != "claude" || got.BriefReviewer.Model != "m1" {
		t.Fatalf("reviewed BriefReviewer = %+v, want the reviewer lane", got.BriefReviewer)
	}
}

// TestBriefLaneFixedSpecKeepsChildLane: a fixed spec parent still hands its
// reviewer lane to the children, which are reviewed on their own.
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
	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if got.BriefReviewer.Harness != "claude" || got.BriefReviewer.Model != "m1" {
		t.Fatalf("BriefReviewer = %+v, want the reviewer lane for the children", got.BriefReviewer)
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
