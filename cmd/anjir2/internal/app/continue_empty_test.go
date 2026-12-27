package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestContinueEmptyReviewerLaneMoves: a continue at the review whose stored
// reviewer lane has 0 percent left goes on when the stored request has an
// alternative, and the round moves to it; with no alternative it is refused
// before the claim.
func TestContinueEmptyReviewerLaneMoves(t *testing.T) {
	for _, tc := range []struct {
		name       string
		alts       []flow.Lane
		wantErr    string
		wantStatus string
		wantLane   []string
	}{
		{
			name:       "an alternative is free",
			alts:       []flow.Lane{askLane},
			wantStatus: "done",
			wantLane:   []string{"lane review pi/old-rev -> codex/rev2: 0 percent left"},
		},
		{
			name:       "no alternative",
			wantErr:    "continue refused: quota: pi/old-rev has 0 percent left; the continue at review needs it: continue after its reset",
			wantStatus: "stopped",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			repo, id := quotaSeed(t, flow.TierReviewed)
			l := openLedger(t, repo)
			encoded, worktree, _, err := l.TaskRequest(id)
			if err != nil {
				t.Fatalf("TaskRequest: %v", err)
			}
			var req flow.Request
			if err := json.Unmarshal([]byte(encoded), &req); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			req.ReviewerAlts = tc.alts
			changed, err := json.Marshal(req)
			if err != nil {
				t.Fatalf("encode request: %v", err)
			}
			if err := l.SetTaskRequest(id, string(changed), worktree); err != nil {
				t.Fatalf("SetTaskRequest: %v", err)
			}
			var out, stderr bytes.Buffer
			a, f := quotaContinueOn(t, repo, "", "", newQuotaRead(map[string]int{"pi/old-rev": 0, "codex/rev2": 80}, nil), &stderr)
			f.onRun = reviewerOK(t, a, repo)

			err = a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("Continue: %v (stderr %q)", err, stderr.String())
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("Continue: %v, want %q", err, tc.wantErr)
			}
			task, err := l.Task(id)
			if err != nil {
				t.Fatalf("Task: %v", err)
			}
			if task.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", task.Status, tc.wantStatus)
			}
			events, err := l.Events(id)
			if err != nil {
				t.Fatalf("Events: %v", err)
			}
			var lanes []string
			for _, e := range events {
				if e.Kind == "lane" {
					lanes = append(lanes, e.Line)
				}
			}
			if !slices.Equal(lanes, tc.wantLane) {
				t.Errorf("lane events = %q, want %q", lanes, tc.wantLane)
			}
		})
	}
}
