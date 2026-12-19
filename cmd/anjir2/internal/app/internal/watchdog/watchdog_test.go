package watchdog

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/decide"
)

// TestPackageDocCommentOnce verifies the package comment lives only in doc.go.
func TestPackageDocCommentOnce(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}

	var withDoc []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if file.Doc != nil {
			withDoc = append(withDoc, name)
		}
	}

	if len(withDoc) != 1 || withDoc[0] != "doc.go" {
		t.Fatalf("expected the package comment only in doc.go, got %v", withDoc)
	}
}

func TestEvaluate_RowA_Relaunch(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:  true,
				HasAgent:  false,
				Status:    "working",
				StartedAt: now.Add(-2 * time.Minute),
				Counts:    Counts{Relaunches: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "relaunch" {
		t.Errorf("expected Kind relaunch, got %s", actions[0].Kind)
	}
	if actions[0].Task != "T-1" {
		t.Errorf("expected Task T-1, got %s", actions[0].Task)
	}
	if actions[0].Pane != "pane-1" {
		t.Errorf("expected Pane pane-1, got %s", actions[0].Pane)
	}
}

func TestEvaluate_RowA_Escalate(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:  true,
				HasAgent:  false,
				Status:    "working",
				StartedAt: now.Add(-2 * time.Minute),
				Counts:    Counts{Relaunches: 1},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

// TestEvaluate_RowA_StartGrace covers the start window row a must wait for: a
// launch the flow just dispatched has no agent in the pane for a moment, and
// herdr needs that moment to see the agent. Row a acts only after the flow's
// own start window (startGrace), so a healthy run is never relaunched on its
// first tick. An unknown start gets no relaunch at all (fail closed).
func TestEvaluate_RowA_StartGrace(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		startedAt  time.Time
		hasAgent   bool
		relaunches int
		want       string
		wantReason string
	}{
		{name: "10s old relaunches", startedAt: now.Add(-10 * time.Second), relaunches: 0, want: "none"},
		{name: "10s old keeps the relaunch cap", startedAt: now.Add(-10 * time.Second), relaunches: 1, want: "none"},
		{name: "at the grace relaunches", startedAt: now.Add(-startGrace), relaunches: 0, want: "relaunch", wantReason: "pane has no agent after launch"},
		{name: "at the grace escalates after a relaunch", startedAt: now.Add(-startGrace), relaunches: 1, want: "escalate", wantReason: "pane has no agent after relaunch"},
		{name: "120s old relaunches", startedAt: now.Add(-120 * time.Second), relaunches: 0, want: "relaunch", wantReason: "pane has no agent after launch"},
		{name: "120s old escalates after a relaunch", startedAt: now.Add(-120 * time.Second), relaunches: 1, want: "escalate", wantReason: "pane has no agent after relaunch"},
		{name: "unknown start relaunches", relaunches: 0, want: "none"},
		{name: "unknown start escalates", relaunches: 1, want: "none"},
		{name: "run with an agent is not affected", startedAt: now.Add(-120 * time.Second), hasAgent: true, want: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:  true,
				HasAgent:  tt.hasAgent,
				Status:    "working",
				StartedAt: tt.startedAt,
				Counts:    Counts{Relaunches: tt.relaunches},
			}}}
			actions := Evaluate(in)
			if tt.want == "none" {
				if len(actions) != 0 {
					t.Fatalf("actions = %+v, want none", actions)
				}
				return
			}
			if len(actions) != 1 || actions[0].Kind != tt.want || actions[0].Reason != tt.wantReason {
				t.Fatalf("actions = %+v, want one %s (%q)", actions, tt.want, tt.wantReason)
			}
		})
	}
}

func TestEvaluate_RowB_Decide(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	q := decide.Question{
		Kind:       "folder-trust",
		Text:       "Can I write to this directory?",
		Path:       "/worktree/T-1",
		Worktree:   "/worktree",
		Reversible: true,
	}
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched: true,
				HasAgent: true,
				Status:   "blocked",
				Dialog:   &q,
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "decide" {
		t.Errorf("expected Kind decide, got %s", actions[0].Kind)
	}
	if actions[0].Question == nil {
		t.Fatal("expected Question to be set")
	}
	if actions[0].Question.Kind != "folder-trust" {
		t.Errorf("expected Question.Kind folder-trust, got %s", actions[0].Question.Kind)
	}
}

func TestEvaluate_RowB_Escalate_NoDialog(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched: true,
				HasAgent: true,
				Status:   "blocked",
				Dialog:   nil,
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

// TestEvaluate_RowC_Nudge: an idle run silent for StallAfter is nudged once.
func TestEvaluate_RowC_Nudge(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:    true,
				HasAgent:    true,
				Status:      "idle",
				LastOutput:  now.Add(-11 * time.Minute),
				ReportFiled: false,
				Counts:      Counts{Nudges: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "nudge" {
		t.Errorf("expected Kind nudge, got %s", actions[0].Kind)
	}
}

// TestEvaluate_RowC_Escalate: a nudge that is itself a full StallAfter old
// already waited its second silence, so it escalates.
func TestEvaluate_RowC_Escalate(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:    true,
				HasAgent:    true,
				Status:      "idle",
				LastOutput:  now.Add(-21 * time.Minute),
				LastNudge:   now.Add(-11 * time.Minute),
				ReportFiled: false,
				Counts:      Counts{Nudges: 1},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

// TestEvaluate_RowC_SilenceThreshold pins both thresholds of row c. The first
// is the silence before the nudge: a pane idle for two seconds after its launch
// (the live bug of 2026-11-11: a reviewer nudged two seconds after dispatch)
// gets no action, and a zero LastOutput is unknown silence. The second is the
// silence after the nudge: with the nudge already spent, the escalate waits a
// full StallAfter counted from that nudge (LastNudge), not from the last output
// that earned it, so the tick right after the nudge does not escalate. When the
// nudge time is unknown (zero LastNudge) row c falls back to LastOutput as the
// reference for the silence, the behaviour before the nudge time existed, so a
// failed lookup cannot silence the run forever. A zero LastOutput stays unknown
// silence with no action. Status done follows the same thresholds.
func TestEvaluate_RowC_SilenceThreshold(t *testing.T) {
	now := time.Date(2026, 11, 11, 11, 11, 44, 0, time.UTC)
	tests := []struct {
		name       string
		status     string
		lastOutput time.Time
		nudgedAt   time.Time
		nudges     int
		want       string
	}{
		{"idle 2s after launch, no report", "idle", now.Add(-2 * time.Second), time.Time{}, 0, "none"},
		{"idle 2s after launch, a nudge already spent", "idle", now.Add(-2 * time.Second), now.Add(-2 * time.Second), 1, "none"},
		{"idle exactly StallAfter", "idle", now.Add(-10 * time.Minute), time.Time{}, 0, "nudge"},
		{"idle one second short of StallAfter", "idle", now.Add(-10*time.Minute + time.Second), time.Time{}, 0, "none"},
		{"idle right after the nudge, one tick later", "idle", now.Add(-10 * time.Minute), now.Add(-30 * time.Second), 1, "none"},
		{"idle one second short of the second threshold", "idle", now.Add(-21 * time.Minute), now.Add(-10*time.Minute + time.Second), 1, "none"},
		{"idle at the second threshold", "idle", now.Add(-20 * time.Minute), now.Add(-10 * time.Minute), 1, "escalate"},
		{"idle second threshold but recent output", "idle", now.Add(-time.Minute), now.Add(-10 * time.Minute), 1, "none"},
		{"idle nudge time unknown falls back to LastOutput", "idle", now.Add(-20 * time.Minute), time.Time{}, 1, "escalate"},
		{"idle nudge time unknown but recent output", "idle", now.Add(-2 * time.Second), time.Time{}, 1, "none"},
		{"idle known nudge 2m ago with old output", "idle", now.Add(-20 * time.Minute), now.Add(-2 * time.Minute), 1, "none"},
		{"idle known nudge 11m ago with old output", "idle", now.Add(-20 * time.Minute), now.Add(-11 * time.Minute), 1, "escalate"},
		{"done 2s after launch, no report", "done", now.Add(-2 * time.Second), time.Time{}, 0, "none"},
		{"done exactly StallAfter", "done", now.Add(-10 * time.Minute), time.Time{}, 0, "nudge"},
		{"done right after the nudge, one tick later", "done", now.Add(-10 * time.Minute), now.Add(-30 * time.Second), 1, "none"},
		{"done at the second threshold", "done", now.Add(-20 * time.Minute), now.Add(-10 * time.Minute), 1, "escalate"},
		{"done nudge time unknown falls back to LastOutput", "done", now.Add(-20 * time.Minute), time.Time{}, 1, "escalate"},
		{"done nudge time unknown but recent output", "done", now.Add(-2 * time.Second), time.Time{}, 1, "none"},
		{"done known nudge 2m ago with old output", "done", now.Add(-20 * time.Minute), now.Add(-2 * time.Minute), 1, "none"},
		{"done known nudge 11m ago with old output", "done", now.Add(-20 * time.Minute), now.Add(-11 * time.Minute), 1, "escalate"},
		{"idle zero LastOutput", "idle", time.Time{}, time.Time{}, 0, "none"},
		{"done zero LastOutput", "done", time.Time{}, time.Time{}, 0, "none"},
		{"done zero LastOutput after a nudge", "done", time.Time{}, now.Add(-time.Hour), 1, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Now:        now,
				StallAfter: 10 * time.Minute,
				Runs: []Run{{
					Task:        "T-1",
					Pane:        "pane-1",
					Role:        "code-reviewer",
					Launched:    true,
					HasAgent:    true,
					Status:      tt.status,
					LastOutput:  tt.lastOutput,
					LastNudge:   tt.nudgedAt,
					ReportFiled: false,
					Counts:      Counts{Nudges: tt.nudges},
				}},
			}
			actions := Evaluate(in)
			if tt.want == "none" {
				if len(actions) != 0 {
					t.Fatalf("actions = %+v, want none", actions)
				}
				return
			}
			if len(actions) != 1 || actions[0].Kind != tt.want {
				t.Fatalf("actions = %+v, want one %s", actions, tt.want)
			}
		})
	}
}

func TestEvaluate_RowC_Exception_ReportFiled_ReviewerActive(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:       true,
				HasAgent:       true,
				Status:         "idle",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: true,
				Counts:         Counts{Nudges: 0},
			},
		},
	}

	actions := Evaluate(in)

	// Should have no action - the exception in row c
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (exception in row c), got %d: %v", len(actions), actions)
	}
}

// TestEvaluate_RowC_DoneWithoutReport covers row c for Status "done": a done
// run without a report is nudged after StallAfter of silence, and escalated
// only after a further StallAfter counted from that nudge; a zero LastOutput is
// unknown silence and gets no action.
func TestEvaluate_RowC_DoneWithoutReport(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	stalled := now.Add(-20 * time.Minute)
	nudgedAt := now.Add(-time.Minute)
	tests := []struct {
		name       string
		lastOutput time.Time
		nudgedAt   time.Time
		nudges     int
		want       string
	}{
		{"nudge", stalled, time.Time{}, 0, "nudge"},
		{"no action right after the nudge", stalled, nudgedAt, 1, "none"},
		{"escalate after the second StallAfter", stalled, stalled, 1, "escalate"},
		{"zero LastOutput gets no action", time.Time{}, time.Time{}, 0, "none"},
		{"zero LastOutput gets no action after a nudge", time.Time{}, nudgedAt, 1, "none"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Now:        now,
				StallAfter: 10 * time.Minute,
				Runs: []Run{
					{
						Task: "T-1",
						Pane: "pane-1",
						Role: "code-writer", Writer: true,
						Launched:    true,
						HasAgent:    true,
						Status:      "done",
						LastOutput:  tt.lastOutput,
						LastNudge:   tt.nudgedAt,
						ReportFiled: false,
						Counts:      Counts{Nudges: tt.nudges},
					},
				},
			}

			actions := Evaluate(in)

			if tt.want == "none" {
				if len(actions) != 0 {
					t.Fatalf("expected 0 actions, got %d: %v", len(actions), actions)
				}
				return
			}
			if len(actions) != 1 {
				t.Fatalf("expected 1 action, got %d: %v", len(actions), actions)
			}
			if actions[0].Kind != tt.want {
				t.Errorf("expected Kind %s, got %s", tt.want, actions[0].Kind)
			}
			if actions[0].Task != "T-1" {
				t.Errorf("expected Task T-1, got %s", actions[0].Task)
			}
		})
	}
}

// TestEvaluate_RowC_Exception_StatusIdleAndDone verifies the row c exception
// (report filed and reviewer active) stays quiet for both idle and done.
func TestEvaluate_RowC_Exception_StatusIdleAndDone(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)

	for _, status := range []string{"idle", "done"} {
		t.Run(status, func(t *testing.T) {
			in := Input{
				Now:        now,
				StallAfter: 10 * time.Minute,
				Runs: []Run{
					{
						Task: "T-1",
						Pane: "pane-1",
						Role: "code-writer", Writer: true,
						Launched:       true,
						HasAgent:       true,
						Status:         status,
						LastOutput:     oldOutput,
						ReportFiled:    true,
						ReviewerActive: true,
						Counts:         Counts{Nudges: 0},
					},
				},
			}

			actions := Evaluate(in)

			if len(actions) != 0 {
				t.Fatalf("expected 0 actions (exception in row c), got %d: %v", len(actions), actions)
			}
		})
	}
}

func TestEvaluate_RowE_WriterIdleWithReport_NoReviewer(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:       true,
				HasAgent:       true,
				Status:         "idle",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: false,
				Counts:         Counts{Nudges: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "nudge" {
		t.Errorf("expected Kind nudge, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowE_Escalate(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:       true,
				HasAgent:       true,
				Status:         "idle",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: false,
				Counts:         Counts{Nudges: 1},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_Resume(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 0},
			},
		},
		RosterLeft: func(task string) bool { return true },
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "resume" {
		t.Errorf("expected Kind resume, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_SwitchModel(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 1, ModelSwitches: 0},
			},
		},
		RosterLeft: func(task string) bool { return true },
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "switch-model" {
		t.Errorf("expected Kind switch-model, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_Escalate(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 1, ModelSwitches: 1},
			},
		},
		RosterLeft: func(task string) bool { return true },
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_ZeroLastOutput_NoStall(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: time.Time{}, // zero value
				Counts:     Counts{},
			},
		},
	}

	actions := Evaluate(in)

	// Should have no action - zero LastOutput never counts as a stall
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (zero LastOutput), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_RowF_ManagerNudge(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-20 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    0,
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "nudge" {
		t.Errorf("expected Kind nudge, got %s", actions[0].Kind)
	}
	if actions[0].Text != "what next?" {
		t.Errorf("expected Text 'what next?', got %s", actions[0].Text)
	}
}

func TestEvaluate_RowF_ManagerNudge_CappedAt3(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-20 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    3,
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowF_ManagerIdleSince_NotYet(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-5 * time.Minute) // Not yet past StallAfter
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    0,
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	// Should have no action - not yet past StallAfter
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (not yet past StallAfter), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_RowG_Answer(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "How do I run tests?"},
		},
		Rules: []Rule{
			{Name: "test-cmd", Contains: "run tests", Answer: "Use go test ./..."},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "answer" {
		t.Errorf("expected Kind answer, got %s", actions[0].Kind)
	}
	if actions[0].Text != "Use go test ./..." {
		t.Errorf("expected Text 'Use go test ./...', got %s", actions[0].Text)
	}
	if actions[0].Rule != "test-cmd" {
		t.Errorf("expected Rule 'test-cmd', got %s", actions[0].Rule)
	}
}

func TestEvaluate_RowG_NoRule(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "What is the meaning of life?"},
		},
		Rules: []Rule{
			{Name: "test-cmd", Contains: "run tests", Answer: "Use go test ./..."},
		},
	}

	actions := Evaluate(in)

	// Should have no action - no matching rule
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (no matching rule), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_RowG_RuleOrder(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "How do I run tests and build?"},
		},
		Rules: []Rule{
			{Name: "build-cmd", Contains: "build", Answer: "Use go build"},
			{Name: "test-cmd", Contains: "run tests", Answer: "Use go test ./..."},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// First matching rule wins (build-cmd matches "build" first)
	if actions[0].Rule != "build-cmd" {
		t.Errorf("expected Rule 'build-cmd' (first match), got %s", actions[0].Rule)
	}
}

func TestEvaluate_RowH_ForbiddenWord(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "Should I delete this file?"},
		},
		Rules: []Rule{
			{Name: "delete-ok", Contains: "delete", Answer: "Yes, delete it"},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
	if actions[0].Reason != "needs the user" {
		t.Errorf("expected Reason 'needs the user', got %s", actions[0].Reason)
	}
}

func TestEvaluate_RowH_ForbiddenWords_Variations(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	forbiddenTests := []struct {
		name string
		text string
	}{
		{"delete", "Should I delete this?"},
		{"install", "Should I install this package?"},
		{"push", "Should I push to main?"},
		{"merge", "Should I merge this branch?"},
		{"force-push", "Should I force-push?"},
		{"remove", "Should I remove this file?"},
		{"rm", "Should I rm this?"},
		{"uninstall", "Should I uninstall this?"},
		{"publish", "Should I publish this?"},
		{"release", "Should I release this?"},
	}

	for _, tt := range forbiddenTests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Now:        now,
				StallAfter: 10 * time.Minute,
				UserQuestions: []UserQuestion{
					{ID: "q1", Text: tt.text},
				},
			}

			actions := Evaluate(in)

			if len(actions) != 1 {
				t.Fatalf("expected 1 action, got %d", len(actions))
			}
			if actions[0].Kind != "escalate" {
				t.Errorf("expected Kind escalate for '%s', got %s", tt.text, actions[0].Kind)
			}
		})
	}
}

func TestEvaluate_RowH_ForbiddenWord_CaseInsensitive(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "Should I DELETE this?"},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_RosterLeft_False(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 1, ModelSwitches: 0},
			},
		},
		RosterLeft: func(task string) bool { return false }, // No alternatives
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// Should escalate because rosterLeft returns false
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate (no roster alternatives), got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowF_ManagerNudges_Exactly3(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-20 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    3, // Exactly 3
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate at 3 nudges, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowF_ManagerNudges_Exactly2(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-15 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    2, // Already nudged in this episode
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	// No second nudge, and not yet another full stall bound after the first.
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions before 2 x StallAfter, got %d: %v", len(actions), actions)
	}
}

// TestEvaluate_RowF_Episode covers the manager idle row per idle episode: a
// live run means the manager is not idle, one nudge per episode, and the
// escalate only after another full stall bound.
func TestEvaluate_RowF_Episode(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	live := []Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}}
	tests := []struct {
		name      string
		runs      []Run
		idleSince time.Time
		nudges    int
		want      string
	}{
		{"live run is not idle", live, now.Add(-20 * time.Minute), 0, "none"},
		{"below the bound", nil, now.Add(-5 * time.Minute), 0, "none"},
		{"past the bound, no nudge", nil, now.Add(-11 * time.Minute), 0, "nudge"},
		{"after one nudge, before another bound", nil, now.Add(-15 * time.Minute), 1, "none"},
		{"after one nudge, past another bound", nil, now.Add(-20 * time.Minute), 1, "escalate"},
		{"unknown idle start", nil, time.Time{}, 0, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Now:              now,
				StallAfter:       10 * time.Minute,
				Runs:             tt.runs,
				ManagerIdle:      true,
				OpenTasks:        2,
				ManagerNudges:    tt.nudges,
				ManagerIdleSince: tt.idleSince,
			}
			actions := Evaluate(in)
			if tt.want == "none" {
				if len(actions) != 0 {
					t.Fatalf("actions = %v, want none", actions)
				}
				return
			}
			if len(actions) != 1 || actions[0].Kind != tt.want {
				t.Fatalf("actions = %v, want one %s", actions, tt.want)
			}
		})
	}
}

func TestEvaluate_RowD_Stall_Boundary(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	// Exactly at the boundary (10 minutes)
	exactStall := now.Add(-10 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: exactStall,
				Counts:     Counts{Resumes: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "resume" {
		t.Errorf("expected Kind resume at exact boundary, got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowD_Stall_JustBefore(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	// Just before the boundary (9 minutes 59 seconds)
	justBefore := now.Add(-10*time.Minute + time.Second)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: justBefore,
				Counts:     Counts{Resumes: 0},
			},
		},
	}

	actions := Evaluate(in)

	// Should have no action - just before the stall boundary
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (just before boundary), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_RowE_NotCodeWriter(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task:           "T-1",
				Pane:           "pane-1",
				Role:           "code-reviewer", // Not code-writer
				Launched:       true,
				HasAgent:       true,
				Status:         "idle",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: false,
				Counts:         Counts{Nudges: 0},
			},
		},
	}

	actions := Evaluate(in)

	// Row e only applies to code-writer, so this should fall through to row d
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// Should be resume (row d), not nudge (row e)
	if actions[0].Kind != "resume" {
		t.Errorf("expected Kind resume (row d for non-writer), got %s", actions[0].Kind)
	}
}

func TestEvaluate_RowE_StatusDone(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:       true,
				HasAgent:       true,
				Status:         "done",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: false,
				Counts:         Counts{Nudges: 0},
			},
		},
	}

	actions := Evaluate(in)

	// Completed runs (done with report filed) are excluded from all watchdog actions
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (done with report filed is complete), got %d: %v", len(actions), actions)
	}
}

func TestContainsForbiddenWord_EdgeCases(t *testing.T) {
	tests := []struct {
		text     string
		expected bool
	}{
		{"push_changes", true}, // underscore splits
		{"pushing", false},     // not exact word
		{"installer", false},   // not exact word
		{"deletion", false},    // not exact word
		{"DELETE", true},       // case insensitive
		{"delete-file", true},  // hyphen splits
		{"to delete", true},    // word boundary
		{"", false},            // empty string
		{"hello world", false}, // no forbidden words
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := containsForbiddenWord(tt.text)
			if got != tt.expected {
				t.Errorf("containsForbiddenWord(%q) = %v, want %v", tt.text, got, tt.expected)
			}
		})
	}
}

func TestStallAfter_Zero(t *testing.T) {
	got := stallAfter(0)
	want := 10 * time.Minute
	if got != want {
		t.Errorf("stallAfter(0) = %v, want %v", got, want)
	}
}

func TestStallAfter_Negative(t *testing.T) {
	got := stallAfter(-5 * time.Minute)
	want := 10 * time.Minute
	if got != want {
		t.Errorf("stallAfter(-5m) = %v, want %v", got, want)
	}
}

func TestStallAfter_Positive(t *testing.T) {
	got := stallAfter(15 * time.Minute)
	want := 15 * time.Minute
	if got != want {
		t.Errorf("stallAfter(15m) = %v, want %v", got, want)
	}
}

func TestIsWordRune_Boundaries(t *testing.T) {
	tests := []struct {
		r      rune
		wanted bool
	}{
		{'a', true},
		{'z', true},
		{'A', true},
		{'Z', true},
		{'0', true},
		{'9', true},
		{'`', false}, // before 'a'
		{'{', false}, // after 'z'
		{'@', false}, // before 'A'
		{'[', false}, // after 'Z'
		{'/', false}, // before '0'
		{':', false}, // after '9'
		{'_', false}, // underscore is punctuation
		{' ', false}, // space
	}

	for _, tt := range tests {
		t.Run(string(tt.r), func(t *testing.T) {
			got := isWordRune(tt.r)
			if got != tt.wanted {
				t.Errorf("isWordRune(%q) = %v, want %v", tt.r, got, tt.wanted)
			}
		})
	}
}

func TestEvaluate_ManagerIdle_NoOpenTasks(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-20 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        0, // No open tasks
		ManagerNudges:    0,
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	// Should have no action - no open tasks
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (no open tasks), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_ManagerNotIdle(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	idleSince := now.Add(-20 * time.Minute)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      false, // Manager is not idle
		OpenTasks:        2,
		ManagerNudges:    0,
		ManagerIdleSince: idleSince,
	}

	actions := Evaluate(in)

	// Should have no action - manager is not idle
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (manager not idle), got %d: %v", len(actions), actions)
	}
}

func TestEvaluate_StallAfter_Zero(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 0, // Should default to 10 minutes
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "resume" {
		t.Errorf("expected Kind resume (zero StallAfter defaults to 10 min), got %s", actions[0].Kind)
	}
}

func TestEvaluate_StallAfter_Negative(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: -5 * time.Minute, // Should default to 10 minutes
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 0},
			},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Kind != "resume" {
		t.Errorf("expected Kind resume (negative StallAfter defaults to 10 min), got %s", actions[0].Kind)
	}
}

func TestEvaluate_NoMutation(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	originalRun := Run{
		Task: "T-1",
		Pane: "pane-1",
		Role: "code-writer", Writer: true,
		Launched:  true,
		HasAgent:  false,
		Status:    "working",
		StartedAt: now.Add(-2 * time.Minute),
		Counts:    Counts{Relaunches: 0},
	}
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs:       []Run{originalRun},
	}

	// Make a copy to compare
	runCopy := in.Runs[0]

	_ = Evaluate(in)

	// Check that the input was not mutated
	if in.Runs[0].Task != runCopy.Task {
		t.Error("input was mutated: Task changed")
	}
	if in.Runs[0].Pane != runCopy.Pane {
		t.Error("input was mutated: Pane changed")
	}
	if in.Runs[0].Counts.Relaunches != runCopy.Counts.Relaunches {
		t.Error("input was mutated: Counts changed")
	}
}

func TestEvaluate_Ordering(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task:      "T-1",
				Pane:      "pane-1",
				Launched:  true,
				HasAgent:  false,
				StartedAt: now.Add(-2 * time.Minute),
				Counts:    Counts{Relaunches: 0},
			},
			{
				Task:      "T-2",
				Pane:      "pane-2",
				Launched:  true,
				HasAgent:  false,
				StartedAt: now.Add(-2 * time.Minute),
				Counts:    Counts{Relaunches: 0},
			},
		},
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "test question"},
		},
		Rules: []Rule{
			{Name: "rule1", Contains: "test", Answer: "answer"},
		},
	}

	actions := Evaluate(in)

	// Should have 3 actions: 2 runs + 1 user question
	if len(actions) != 3 {
		t.Fatalf("expected 3 actions, got %d", len(actions))
	}
	// Order: runs first, then user questions
	if actions[0].Task != "T-1" {
		t.Errorf("expected first action for T-1, got %s", actions[0].Task)
	}
	if actions[1].Task != "T-2" {
		t.Errorf("expected second action for T-2, got %s", actions[1].Task)
	}
	if actions[2].Kind != "answer" {
		t.Errorf("expected third action to be answer, got %s", actions[2].Kind)
	}
}

func TestResolve_Answered(t *testing.T) {
	// Fake decider that always answers
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "yes",
			Probability: ptrFloat64(0.95),
			Source:      "fake",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "folder-trust",
		Text:       "Can I write here?",
		Reversible: true,
	}

	action, eventLine := Resolve(context.Background(), chain, q)

	if action.Kind != "answer" {
		t.Errorf("expected Kind answer, got %s", action.Kind)
	}
	if action.Text != "yes" {
		t.Errorf("expected Text 'yes', got %s", action.Text)
	}
	if action.Question == nil {
		t.Error("expected Question to be set")
	}
	if eventLine == "" {
		t.Error("expected eventLine to be set")
	}
}

func TestResolve_Undecided(t *testing.T) {
	// Fake decider that never answers
	fakeDecider := &fakeDecider{answered: false}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "action",
		Text:       "Should I do this?",
		Reversible: true,
	}

	action, eventLine := Resolve(context.Background(), chain, q)

	if action.Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", action.Kind)
	}
	if action.Reason != "needs the user" {
		t.Errorf("expected Reason 'needs the user', got %s", action.Reason)
	}
	if eventLine == "" {
		t.Error("expected eventLine to be set")
	}
}

func TestResolve_TypedProbability_High(t *testing.T) {
	// Fake decider with high probability
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "yes",
			Probability: ptrFloat64(0.95),
			Source:      "fake",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}, Threshold: 0.8}

	q := decide.Question{
		Kind:       "action",
		Text:       "Resume this agent?",
		Reversible: true,
	}

	action, _ := Resolve(context.Background(), chain, q)

	if action.Kind != "answer" {
		t.Errorf("expected Kind answer (p=0.95 >= 0.8), got %s", action.Kind)
	}
}

func TestResolve_TypedProbability_Low(t *testing.T) {
	// Fake decider with low probability
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "no",
			Probability: ptrFloat64(0.5),
			Source:      "fake",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}, Threshold: 0.8}

	q := decide.Question{
		Kind:       "action",
		Text:       "Resume this agent?",
		Reversible: true,
	}

	action, _ := Resolve(context.Background(), chain, q)

	if action.Kind != "escalate" {
		t.Errorf("expected Kind escalate (p=0.5 < 0.8), got %s", action.Kind)
	}
}

func TestResolve_EmptyProbability_Reversible(t *testing.T) {
	// Fake decider with empty probability (openai_compat style)
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "yes",
			Probability: nil, // empty
			Source:      "openai_compat",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "action",
		Text:       "Resume this agent?",
		Reversible: true,
	}

	action, _ := Resolve(context.Background(), chain, q)

	if action.Kind != "answer" {
		t.Errorf("expected Kind answer (empty probability with Reversible=true), got %s", action.Kind)
	}
}

func TestResolve_EmptyProbability_NotReversible(t *testing.T) {
	// Fake decider with empty probability
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "yes",
			Probability: nil,
			Source:      "openai_compat",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "action",
		Text:       "Do this action?",
		Reversible: false,
	}

	// The chain should skip the model decider (not reversible) and escalate
	action, _ := Resolve(context.Background(), chain, q)

	if action.Kind != "escalate" {
		t.Errorf("expected Kind escalate (empty probability with Reversible=false), got %s", action.Kind)
	}
}

func TestResolve_ForbiddenWord(t *testing.T) {
	// Fake decider that would answer
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "delete it",
			Probability: ptrFloat64(0.95),
			Source:      "fake",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "action",
		Text:       "Should I delete this file?",
		Reversible: true,
	}

	action, _ := Resolve(context.Background(), chain, q)

	// Forbidden word blocks at the chain level, so it should escalate
	if action.Kind != "escalate" {
		t.Errorf("expected Kind escalate (forbidden word), got %s", action.Kind)
	}
}

// fakeDecider is a fake decider for testing.
type fakeDecider struct {
	answer   decide.Answer
	answered bool
	err      error
	calls    int // count calls for verification
}

func (f *fakeDecider) Name() string {
	return "fake"
}

func (f *fakeDecider) Decide(ctx context.Context, q decide.Question) (decide.Answer, bool, error) {
	f.calls++
	return f.answer, f.answered, f.err
}

func ptrFloat64(f float64) *float64 {
	return &f
}

// Regression tests for blocking findings

// TestRegression_BlankContainsIgnored verifies that rules with blank Contains are ignored.
func TestRegression_BlankContainsIgnored(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q1", Text: "How do I run tests?"},
		},
		Rules: []Rule{
			{Name: "blank", Contains: "", Answer: "wrong answer"},
			{Name: "whitespace", Contains: "   ", Answer: "wrong answer"},
			{Name: "test-cmd", Contains: "run tests", Answer: "Use go test ./..."},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// Should match the valid rule, not the blank ones
	if actions[0].Rule != "test-cmd" {
		t.Errorf("expected Rule 'test-cmd', got %s", actions[0].Rule)
	}
	if actions[0].Text != "Use go test ./..." {
		t.Errorf("expected Text 'Use go test ./...', got %s", actions[0].Text)
	}
}

// TestRegression_NilRosterLeftNoPanic verifies that nil RosterLeft doesn't panic.
func TestRegression_NilRosterLeftNoPanic(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:   true,
				HasAgent:   true,
				Status:     "working",
				LastOutput: oldOutput,
				Counts:     Counts{Resumes: 1, ModelSwitches: 0},
			},
		},
		RosterLeft: nil, // nil should be treated as false
	}

	// Should not panic
	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// Should escalate (no roster alternatives when nil)
	if actions[0].Kind != "escalate" {
		t.Errorf("expected Kind escalate (nil rosterLeft), got %s", actions[0].Kind)
	}
}

// TestRegression_ZeroManagerIdleSinceNoAction verifies that zero ManagerIdleSince yields no action.
func TestRegression_ZeroManagerIdleSinceNoAction(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerNudges:    0,
		ManagerIdleSince: time.Time{}, // zero value
	}

	actions := Evaluate(in)

	// Should have no action - unknown idle start time
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (zero ManagerIdleSince), got %d: %v", len(actions), actions)
	}
}

// TestRegression_DoneWithReportNoAction verifies that done+ReportFiled runs have no action.
func TestRegression_DoneWithReportNoAction(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{
				Task: "T-1",
				Pane: "pane-1",
				Role: "code-writer", Writer: true,
				Launched:       true,
				HasAgent:       true,
				Status:         "done",
				LastOutput:     oldOutput,
				ReportFiled:    true,
				ReviewerActive: false,
				Counts:         Counts{},
			},
		},
	}

	actions := Evaluate(in)

	// Completed runs should have no watchdog actions
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions (done with report), got %d: %v", len(actions), actions)
	}
}

// TestRegression_AnswerReasonHasQuestionID verifies that the answer action's
// Reason names the rule and the question ID, and that Task keeps the ID.
func TestRegression_AnswerReasonHasQuestionID(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		UserQuestions: []UserQuestion{
			{ID: "q123", Text: "How do I run tests?"},
		},
		Rules: []Rule{
			{Name: "test-cmd", Contains: "run tests", Answer: "Use go test ./..."},
		},
	}

	actions := Evaluate(in)

	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	// Task should hold the question ID
	if actions[0].Task != "q123" {
		t.Errorf("expected Task 'q123' (question ID), got %s", actions[0].Task)
	}
	// Reason must name the rule and the question ID
	wantReason := "rule test-cmd answered question q123"
	if actions[0].Reason != wantReason {
		t.Errorf("expected Reason %q, got %q", wantReason, actions[0].Reason)
	}
}

// TestResolve_ExactEventLine verifies that Resolve returns the exact event line.
func TestResolve_ExactEventLine(t *testing.T) {
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "yes",
			Probability: ptrFloat64(0.95),
			Source:      "fake",
			Provider:    "kenari",
			Model:       "qwen",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "folder-trust",
		Text:       "Can I write here?",
		Reversible: true,
	}

	action, eventLine := Resolve(context.Background(), chain, q)

	if action.Kind != "answer" {
		t.Errorf("expected Kind answer, got %s", action.Kind)
	}
	// Verify the event line format is exact
	expectedEvent := "folder-trust: yes by fake (kenari/qwen) p=0.95"
	if eventLine != expectedEvent {
		t.Errorf("expected eventLine %q, got %q", expectedEvent, eventLine)
	}
}

// TestResolve_ForbiddenWordNoDeciderCall verifies forbidden questions don't call deciders.
func TestResolve_ForbiddenWordNoDeciderCall(t *testing.T) {
	fakeDecider := &fakeDecider{
		answer: decide.Answer{
			Choice:      "delete it",
			Probability: ptrFloat64(0.95),
			Source:      "fake",
		},
		answered: true,
	}
	chain := decide.Chain{Deciders: []decide.Decider{fakeDecider}}

	q := decide.Question{
		Kind:       "action",
		Text:       "Should I delete this file?",
		Reversible: true,
	}

	action, _ := Resolve(context.Background(), chain, q)

	if action.Kind != "escalate" {
		t.Errorf("expected Kind escalate, got %s", action.Kind)
	}
	// Verify the decider was never called
	if fakeDecider.calls != 0 {
		t.Errorf("expected 0 decider calls for forbidden word, got %d", fakeDecider.calls)
	}
}

// TestEvaluate_HistoryUnavailable_BeatsEveryRow checks that unavailable counts
// give exactly one escalate before any row can act.
func TestEvaluate_HistoryUnavailable_BeatsEveryRow(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	stalled := now.Add(-time.Hour)
	tests := []struct {
		name string
		run  Run
	}{
		{"row a no agent", Run{Launched: true, HasAgent: false, Status: "unknown"}},
		{"row a after relaunch", Run{Launched: true, HasAgent: false, Status: "working", Counts: Counts{Relaunches: 1}}},
		{"row a missing pane", Run{Launched: true, HasAgent: false, Status: "unknown", SourceError: false}},
		{"row b blocked", Run{Launched: true, HasAgent: true, Status: "blocked"}},
		{"row c idle", Run{Launched: true, HasAgent: true, Status: "idle"}},
		{"row c done", Run{Launched: true, HasAgent: true, Status: "done"}},
		{"row d stalled working", Run{Launched: true, HasAgent: true, Status: "working", LastOutput: stalled}},
		{"row d stalled with resume", Run{Launched: true, HasAgent: true, Status: "working", LastOutput: stalled, Counts: Counts{Resumes: 1}}},
		{"row e writer idle with report", Run{Launched: true, HasAgent: true, Status: "idle", Role: "code-writer", Writer: true, ReportFiled: true, LastOutput: stalled}},
		{"done with report", Run{Launched: true, HasAgent: true, Status: "done", ReportFiled: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			run.Task = "T-1"
			run.Pane = "pane-1"
			run.HistoryUnavailable = true
			in := Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{run}}
			actions := Evaluate(in)
			if len(actions) != 1 {
				t.Fatalf("actions = %+v, want exactly one", actions)
			}
			if actions[0].Kind != "escalate" || actions[0].Reason != "history unavailable" {
				t.Fatalf("action = %+v, want escalate for unavailable history", actions[0])
			}
			if actions[0].Task != "T-1" || actions[0].Pane != "pane-1" {
				t.Fatalf("action = %+v, want the run's task and pane", actions[0])
			}
		})
	}
}

// TestEvaluate_SourceError_NoAction checks that a source error alone gives no
// action, and that it does not silence a healthy run of another task.
func TestEvaluate_SourceError_NoAction(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	stalled := now.Add(-time.Hour)
	tests := []struct {
		name string
		run  Run
	}{
		{"row a no agent", Run{Launched: true, HasAgent: false, Status: "unknown"}},
		{"row b blocked", Run{Launched: true, HasAgent: true, Status: "blocked"}},
		{"row c idle", Run{Launched: true, HasAgent: true, Status: "idle"}},
		{"row d stalled", Run{Launched: true, HasAgent: true, Status: "working", LastOutput: stalled}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			run.Task = "T-1"
			run.Pane = "pane-1"
			run.SourceError = true
			in := Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{run}}
			if actions := Evaluate(in); len(actions) != 0 {
				t.Fatalf("actions = %+v, want none for a source error", actions)
			}
		})
	}

	// A healthy run of another task is still evaluated.
	errorRun := Run{Task: "T-1", Pane: "pane-1", Launched: true, HasAgent: true, Status: "working", LastOutput: stalled, SourceError: true}
	healthy := Run{Task: "T-2", Pane: "pane-2", Launched: true, HasAgent: true, Status: "working", LastOutput: stalled}
	in := Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{errorRun, healthy}}
	actions := Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "resume" || actions[0].Task != "T-2" {
		t.Fatalf("actions = %+v, want one resume for T-2", actions)
	}
}

// TestEvaluate_HistoryUnavailableBeatsSourceError checks the precedence of the
// two new fields.
func TestEvaluate_HistoryUnavailableBeatsSourceError(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	run := Run{
		Task:               "T-1",
		Pane:               "pane-1",
		Launched:           true,
		HasAgent:           true,
		Status:             "working",
		LastOutput:         now.Add(-time.Hour),
		HistoryUnavailable: true,
		SourceError:        true,
	}
	actions := Evaluate(Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{run}})
	if len(actions) != 1 || actions[0].Kind != "escalate" || actions[0].Reason != "history unavailable" {
		t.Fatalf("actions = %+v, want one escalate for unavailable history", actions)
	}
}

// TestEvaluate_WaitingForReviewRule covers the shared rule (report.WaitingForReview)
// for all four combinations: only a filed report with an active reviewer keeps
// every row quiet, and the other three keep their row's action.
func TestEvaluate_WaitingForReviewRule(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	oldOutput := now.Add(-20 * time.Minute)
	tests := []struct {
		name           string
		reportFiled    bool
		reviewerActive bool
		want           string
	}{
		{"no report, no reviewer", false, false, "nudge"},
		{"no report, reviewer active", false, true, "nudge"},
		{"report filed, no reviewer", true, false, "nudge"},
		{"report filed, reviewer active", true, true, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Input{
				Now:        now,
				StallAfter: 10 * time.Minute,
				Runs: []Run{{
					Task: "T-1",
					Pane: "pane-1",
					Role: "code-writer", Writer: true,
					Launched:       true,
					HasAgent:       true,
					Status:         "idle",
					LastOutput:     oldOutput,
					ReportFiled:    tt.reportFiled,
					ReviewerActive: tt.reviewerActive,
				}},
			}
			actions := Evaluate(in)
			if tt.want == "none" {
				if len(actions) != 0 {
					t.Fatalf("actions = %v, want none", actions)
				}
				return
			}
			if len(actions) != 1 || actions[0].Kind != tt.want {
				t.Fatalf("actions = %v, want one %s", actions, tt.want)
			}
		})
	}
}

// TestEvaluateFillsActionRunID proves every action of a run carries that run's
// id, so the executor can mark an escalate row with it, and that the manager
// row and the user-question rows carry 0.
func TestEvaluateFillsActionRunID(t *testing.T) {
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []Run{
			{RunID: 7, Task: "T-1", Pane: "w8:p1", Status: "idle", LastOutput: now.Add(-11 * time.Minute)},
			{RunID: 9, Task: "T-2", Pane: "w8:p2", Launched: true, HasAgent: false, StartedAt: now.Add(-2 * time.Minute)},
		},
		ManagerIdle:      true,
		ManagerIdleSince: now.Add(-11 * time.Minute),
		OpenTasks:        2,
		UserQuestions:    []UserQuestion{{ID: "q1", Text: "should we delete it?"}},
	}
	want := []Action{
		{Kind: "nudge", RunID: 7, Task: "T-1", Pane: "w8:p1"},
		{Kind: "relaunch", RunID: 9, Task: "T-2", Pane: "w8:p2"},
		{Kind: "escalate", RunID: 0, Task: "q1", Pane: ""},
	}
	actions := Evaluate(in)
	if len(actions) != len(want) {
		t.Fatalf("actions = %+v, want %d", actions, len(want))
	}
	for i, w := range want {
		got := actions[i]
		if got.Kind != w.Kind || got.RunID != w.RunID || got.Task != w.Task || got.Pane != w.Pane {
			t.Errorf("action %d = {%s run %d task %q pane %q}, want {%s run %d task %q pane %q}",
				i, got.Kind, got.RunID, got.Task, got.Pane, w.Kind, w.RunID, w.Task, w.Pane)
		}
	}

	// The manager row carries RunID 0 and acts only when no run is live.
	managerOnly := in
	managerOnly.Runs = nil
	managerOnly.UserQuestions = nil
	actions = Evaluate(managerOnly)
	if len(actions) != 1 || actions[0].Kind != "nudge" || actions[0].RunID != 0 || actions[0].Pane != "" {
		t.Fatalf("manager actions = %+v, want one nudge with run 0", actions)
	}
}

// TestEvaluate_ProviderErrorEscalateOnce pins the provider-error gate of
// GitHub #60: an idle or done run without a report whose ProviderError the
// observer read gets no nudge and no resume, and one escalate naming the
// error once silence passed; an empty ProviderError leaves rows c and d as
// they were, which is how a transient error and a failed read stay.
func TestEvaluate_ProviderErrorEscalateOnce(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	rows := []struct {
		name string
		run  Run
		want []Action
	}{
		{"idle without report: the nudge path becomes the escalate",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "idle",
				LastOutput: now.Add(-11 * time.Minute), ProviderError: "usage_limit_reached", Counts: Counts{Nudges: 0}},
			[]Action{{Kind: "escalate", Task: "T-1", Pane: "p1", Reason: "provider error: usage_limit_reached"}}},
		{"done without report follows the same gate",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "done",
				LastOutput: now.Add(-11 * time.Minute), ProviderError: "1308", Counts: Counts{Nudges: 0}},
			[]Action{{Kind: "escalate", Task: "T-1", Pane: "p1", Reason: "provider error: 1308"}}},
		{"silence inside the stall bound: no action",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "idle",
				LastOutput: now.Add(-5 * time.Minute), ProviderError: "usage_limit_reached"},
			[]Action{{Kind: "none", Task: "T-1", Pane: "p1"}}},
		{"zero LastOutput is unknown silence",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "idle",
				ProviderError: "usage_limit_reached"},
			[]Action{{Kind: "none", Task: "T-1", Pane: "p1"}}},
		{"a spent nudge still names the provider error",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "idle",
				LastOutput: now.Add(-21 * time.Minute), LastNudge: now.Add(-11 * time.Minute),
				ProviderError: "usage_limit_reached", Counts: Counts{Nudges: 1}},
			[]Action{{Kind: "escalate", Task: "T-1", Pane: "p1", Reason: "provider error: usage_limit_reached"}}},
		{"no provider error leaves row c unchanged",
			Run{Task: "T-1", Pane: "p1", Launched: true, HasAgent: true, Status: "idle",
				LastOutput: now.Add(-11 * time.Minute), Counts: Counts{Nudges: 0}},
			[]Action{{Kind: "nudge", Task: "T-1", Pane: "p1", Reason: "agent idle without report"}}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			in := Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{row.run}}
			actions := Evaluate(in)
			if row.want[0].Kind == "none" {
				if len(actions) != 0 {
					t.Fatalf("actions = %+v, want none", actions)
				}
				return
			}
			if len(actions) != 1 {
				t.Fatalf("actions = %+v, want one", actions)
			}
			got, want := actions[0], row.want[0]
			if got.Kind != want.Kind || got.Task != want.Task || got.Pane != want.Pane || got.Reason != want.Reason {
				t.Errorf("action = %+v, want kind %s task %s pane %s reason %q", got, want.Kind, want.Task, want.Pane, want.Reason)
			}
		})
	}
}
