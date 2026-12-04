package app

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestSupersedesLink: --supersedes needs a task that exists and is stopped and
// keeps it as the request's link; --brief-fixed sets the same link; a request
// with neither has none.
func TestSupersedesLink(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()

	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Supersedes: "T-9"}); err == nil || !strings.Contains(err.Error(), "--supersedes T-9") {
		t.Fatalf("unknown task error = %v, want it to name --supersedes T-9", err)
	}
	id, err := e.l.NewTask("Old", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Supersedes: id}); err == nil || !strings.Contains(err.Error(), "not stopped") {
		t.Fatalf("open task error = %v, want a not-stopped refusal", err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	got, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Supersedes: id})
	if err != nil || got.Supersedes != id {
		t.Fatalf("stopped task: Supersedes = %q, err = %v; want %s", got.Supersedes, err, id)
	}

	if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	got, err = e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id, Prompt: "patched"})
	if err != nil || got.Supersedes != id {
		t.Fatalf("--brief-fixed: Supersedes = %q, err = %v; want %s", got.Supersedes, err, id)
	}

	got, err = e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# NEW: x"})
	if err != nil || got.Supersedes != "" {
		t.Fatalf("no link: Supersedes = %q, err = %v; want none", got.Supersedes, err)
	}
}
