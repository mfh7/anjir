package flow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// resumeRequest is a request that fills every field a resume needs, so the
// round trip through the ledger proves each one survives.
func resumeRequest() Request {
	return Request{
		WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
		Title:           "Resume me",
		Prompt:          "do the work",
		Harness:         "fake",
		Model:           "model-a",
		Effort:          "high",
		Tier:            TierOneShot,
		TierReason:      "requirement clear",
		Reviewer:        Lane{Harness: "other", Model: "model-b", Effort: "low", Actor: "Rin"},
		SpecLane:        Lane{Harness: "fake", Model: "model-s", Effort: "medium"},
		WriterProfile:   "You are Code Writer.",
		ReviewerProfile: "You are Code Reviewer.",
		SpecProfile:     "You are Spec Writer.",
		PlanProfile:     "You are Plan Writer.",
		WriterActor:     "Sule",
		ReviewerActor:   "Rin",
		Scope:           []string{"internal/flow/", "docs/design.md"},
		TestCmd:         "true",
	}
}

// resumeEnv is newEnv with a fake harness that takes a model and an effort, so
// a request that fills them can be launched and stored.
func resumeEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	e.deps.Harnesses = map[string]harness.Harness{
		"fake": {
			Name:       "fake",
			Cmd:        "fake-agent",
			ModelArgs:  []string{"--model", "{model}"},
			EffortArgs: []string{"--effort", "{effort}"},
			PromptArgs: []string{"--prompt", "{prompt}"},
		},
	}
	return e
}

// TestRunStoresRequestAndClientPID: Run stores the request as JSON, the
// worktree path and the client pid before the agent starts, and the request
// reads back field for field.
func TestRunStoresRequestAndClientPID(t *testing.T) {
	e := resumeEnv(t)
	e.deps.PID = func() int { return 4242 }
	e.herdr.onRun = e.workerReports("did the thing")
	want := resumeRequest()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, want)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	encoded, worktree, ok, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatalf("TaskRequest: %v", err)
	}
	if !ok {
		t.Fatal("TaskRequest: no request stored")
	}
	if wantDir := filepath.Join(e.project.WorktreesDir, id); worktree != wantDir {
		t.Fatalf("stored worktree = %q, want %q", worktree, wantDir)
	}
	var got Request
	if err := json.Unmarshal([]byte(encoded), &got); err != nil {
		t.Fatalf("stored request is not JSON: %v\n%s", err, encoded)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request round trip = %+v, want %+v", got, want)
	}

	pid, ok, err := e.led.ClientPID(id)
	if err != nil || !ok || pid != 4242 {
		t.Fatalf("ClientPID = %d, %v, %v; want 4242", pid, ok, err)
	}
}

// TestStoredRequestHasNoSecret: the stored request JSON holds no value of a
// KENARI_*, ANTHROPIC_* or OPENAI_* environment variable of the process. A
// Request carries no key, so a resume never needs one.
func TestStoredRequestHasNoSecret(t *testing.T) {
	secrets := map[string]string{
		"KENARI_API_KEY":       "kenari-secret-8f3a1c",
		"KENARI_BASE_URL":      "https://kenari-secret-8f3a1c.example",
		"ANTHROPIC_API_KEY":    "anthropic-secret-2b7d4e",
		"OPENAI_API_KEY":       "openai-secret-9c5f0a",
		"OPENAI_BASE_URL":      "https://openai-secret-9c5f0a.example",
		"ANTHROPIC_AUTH_TOKEN": "anthropic-token-6e1d3b",
	}
	for name, value := range secrets {
		t.Setenv(name, value)
	}

	e := resumeEnv(t)
	e.deps.PID = func() int { return 4242 }
	e.herdr.onRun = e.workerReports("did the thing")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	encoded, _, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest = %v, %v", ok, err)
	}
	if !strings.Contains(encoded, "Resume me") {
		t.Fatalf("stored request %q does not hold the request", encoded)
	}
	for _, entry := range os.Environ() {
		name, value, found := strings.Cut(entry, "=")
		if !found || value == "" {
			continue
		}
		if !strings.HasPrefix(name, "KENARI_") && !strings.HasPrefix(name, "ANTHROPIC_") && !strings.HasPrefix(name, "OPENAI_") {
			continue
		}
		if strings.Contains(encoded, value) {
			t.Fatalf("stored request holds the value of %s", name)
		}
	}
}

// planRun builds a run row for the PlanResume table.
func planRun(id int64, role, pane, status string) ledger.Run {
	return ledger.Run{
		ID:        id,
		Task:      "T-1",
		Role:      role,
		Harness:   "fake",
		Pane:      pane,
		Status:    status,
		StartedAt: "2026-11-12T10:00:00.000000000Z",
	}
}

// TestPlanResume is one row per rule of PlanResume: the accepted states and
// every state that must fail closed.
func TestPlanResume(t *testing.T) {
	alive := func(int) bool { return true }
	dead := func(int) bool { return false }
	paneAlive := func(string) (PaneStatus, error) { return PaneStatus{Exists: true, HasAgent: true}, nil }
	paneEmpty := func(string) (PaneStatus, error) { return PaneStatus{Exists: true}, nil }
	paneGone := func(string) (PaneStatus, error) { return PaneStatus{}, nil }
	paneErr := func(string) (PaneStatus, error) { return PaneStatus{}, errors.New("herdr: socket closed") }
	noReport := func(string, string, time.Time) bool { return false }
	reportOf := func(role string) func(string, string, time.Time) bool {
		return func(_ string, got string, _ time.Time) bool { return got == role }
	}
	writer := planRun(7, seatWriter, "p1", "running")
	reviewer := planRun(8, seatReviewer, "p2", "running")
	done := planRun(6, seatWriter, "p0", "done")

	cases := []struct {
		name string
		in   PlanInput
		want ResumePlan
	}{
		{
			name: "writer running",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{done, writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageWriter, Pane: "p1", RunID: 7, Role: seatWriter},
		},
		{
			name: "reviewer running",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "review"}, Runs: []ledger.Run{done, reviewer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageReviewer, Pane: "p2", RunID: 8, Role: seatReviewer},
		},
		{
			name: "task done",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "done"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "task stopped",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "stopped"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "task closed",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "closed"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "task open",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "open"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "client still running",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: alive, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone, Reason: "client still running (pid 100)"},
		},
		{
			name: "client pid unknown",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 0, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone, Reason: "client pid unknown"},
		},
		{
			name: "no running run",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{done},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "two running runs",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer, reviewer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "pane gone",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneGone, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone, Reason: paneGoneRefusal("p1", "T-1", "", "fake")},
		},
		{
			name: "pane exists without an agent",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneEmpty, Worktree: "/wt/T-1", Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone, Reason: paneEmptyRefusal("p1", "T-1", "/wt/T-1", "fake")},
		},
		{
			name: "pane state unreadable",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneErr, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone, Reason: "cannot read the state of pane p1: herdr: socket closed"},
		},
		{
			name: "writer report already filed",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: reportOf(""),
			},
			want: ResumePlan{Stage: StageNone, Reason: "report already filed; cannot tell the next step"},
		},
		{
			name: "reviewer report already filed",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "review"}, Runs: []ledger.Run{reviewer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: reportOf("reviewer"),
			},
			want: ResumePlan{Stage: StageNone, Reason: "report already filed; cannot tell the next step"},
		},
		{
			name: "writer ignores a reviewer report",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: reportOf("reviewer"),
			},
			want: ResumePlan{Stage: StageWriter, Pane: "p1", RunID: 7, Role: seatWriter},
		},
		{
			name: "reviewer ignores a writer report",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "review"}, Runs: []ledger.Run{reviewer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: reportOf(""),
			},
			want: ResumePlan{Stage: StageReviewer, Pane: "p2", RunID: 8, Role: seatReviewer},
		},
		{
			name: "run of another seat",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{planRun(9, "manager", "p3", "running")},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "unreadable run start",
			in: PlanInput{
				Task:      ledger.Task{ID: "T-1", Status: "working"},
				Runs:      []ledger.Run{{ID: 7, Task: "T-1", Role: seatWriter, Pane: "p1", Status: "running", StartedAt: "yesterday"}},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "client liveness unknown",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, PaneState: paneAlive, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "pane liveness unknown",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, Reports: noReport,
			},
			want: ResumePlan{Stage: StageNone},
		},
		{
			name: "report state unknown",
			in: PlanInput{
				Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{writer},
				ClientPID: 100, ClientAlive: dead, PaneState: paneAlive,
			},
			want: ResumePlan{Stage: StageNone},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.in.WriterSeat == "" {
				c.in.WriterSeat = seatWriter
			}
			c.in.ReviewerSeat = seatReviewer
			got := PlanResume(c.in)
			if got.Stage != c.want.Stage {
				t.Fatalf("Stage = %q, want %q (reason %q)", got.Stage, c.want.Stage, got.Reason)
			}
			if c.want.Stage == StageNone {
				if got.Reason == "" {
					t.Fatal("StageNone without a reason")
				}
				if got.Pane != "" || got.RunID != 0 || got.Role != "" {
					t.Fatalf("StageNone carries a target: %+v", got)
				}
				if c.want.Reason != "" && got.Reason != c.want.Reason {
					t.Fatalf("Reason = %q, want %q", got.Reason, c.want.Reason)
				}
				return
			}
			if got.Pane != c.want.Pane || got.RunID != c.want.RunID || got.Role != c.want.Role {
				t.Fatalf("plan = %+v, want pane %q run %d role %q", got, c.want.Pane, c.want.RunID, c.want.Role)
			}
			if got.Reason == "" {
				t.Fatal("resumable plan without a reason")
			}
		})
	}
}
