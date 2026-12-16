package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestBriefFixedAcceptsReadOnlyStop: a brief round that stopped on the
// read-only check but recorded its blocking verdict is answered with
// --brief-fixed, and the same title without the flag is refused until then.
func TestBriefFixedAcceptsReadOnlyStop(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()
	const title = "merge main into the feature"
	const ran = title + "\nopen the merge"
	id, err := e.l.NewTask(title, flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{Title: title, Prompt: ran})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetTaskRequest(id, string(stored), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	// The events the flow writes on this stop, in order.
	for _, ev := range [][2]string{
		{"dispatch", "brief-reviewer other/model-b pane pane-1"},
		{"verdict", "brief: blocking: parse drops the last byte"},
		{"cause", "unset"},
		{"escalate", "the worktree changed after the report (a.txt); the flow cannot tell the writer from the reviewer, and a review must be read-only; worktree kept at <dir>"},
	} {
		if err := e.l.AddEvent(id, ev[0], ev[1]); err != nil {
			t.Fatal(err)
		}
	}

	patched := ran + "\ntimeout: 2m"
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: title, Prompt: patched, BriefFixed: id}); err != nil {
		t.Fatalf("briefLane with --brief-fixed %s: %v", id, err)
	}
	if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: title, Prompt: patched}); err == nil || !strings.Contains(err.Error(), "launch it with --brief-fixed "+id) {
		t.Fatalf("briefLane without --brief-fixed = %v, want a refusal naming --brief-fixed %s", err, id)
	}
}
