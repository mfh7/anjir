package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

const (
	moveBlockLabel  = "usage_limit_reached"
	todayBlockStop  = "waiting for the worker report failed: wait for report: provider error: usage_limit_reached; worktree kept"
	blockedRunStop  = "provider blocked: usage_limit_reached"
	moveTestHome    = "/profiles/moved"
	oldWriterHome   = "/profiles/old"
	moveTestNewLane = "model-b"
)

// blockRig makes the guard's provider check fire quickly on a step clock.
func blockRig(e *env) {
	clk := &stepClock{now: time.Now(), step: 10 * time.Second}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 50 * time.Millisecond
}

// blockAPI makes every writer wait see the same non-transient provider block.
func blockAPI(e *env) {
	e.deps.APIError = func(string, string) (APIRecord, bool, error) {
		return APIRecord{ID: "e1", Status: 429, Code: moveBlockLabel}, true, nil
	}
}

// addClaudeHarness gives the env a real claude harness entry, so the writer's
// Claude home reaches both the command and the wait.
func addClaudeHarness(e *env) {
	e.deps.Harnesses["claude"] = harness.Harness{
		Name:       "claude",
		Cmd:        "claude-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

// moveAnswer returns a FailoverPick answer with lane, home and passed lines.
func moveAnswer(lane Lane, home string, passed ...string) func(context.Context, Request, Lane) (Failover, error) {
	return func(context.Context, Request, Lane) (Failover, error) {
		return Failover{Lane: lane, ClaudeHome: home, Passed: passed}, nil
	}
}

// orderedHerdr records pane open and close calls in one order, so a test can
// tell that the old pane was closed before the new one opened.
type orderedHerdr struct {
	*fakeHerdr
	events []string
}

func (h *orderedHerdr) NewPane(ctx context.Context, dir string) (string, error) {
	pane, err := h.fakeHerdr.NewPane(ctx, dir)
	if err == nil {
		h.events = append(h.events, "open "+pane)
	}
	return pane, err
}

func (h *orderedHerdr) ClosePane(ctx context.Context, pane string) error {
	h.events = append(h.events, "close "+pane)
	return h.fakeHerdr.ClosePane(ctx, pane)
}

func useOrderedHerdr(e *env) *orderedHerdr {
	h := &orderedHerdr{fakeHerdr: e.herdr}
	e.deps.Herdr = h
	return h
}

func singleEscalate(t *testing.T, e env, id string) string {
	t.Helper()
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 {
		t.Fatalf("escalate events = %q, want exactly one", esc)
	}
	return esc[0]
}

func taskRuns(t *testing.T, e env, id string) []ledger.Run {
	t.Helper()
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	return runs
}

func wantRun(t *testing.T, run ledger.Run, status, reason string) {
	t.Helper()
	if run.Status != status || run.Reason.String != reason {
		t.Fatalf("run %d = status %q reason %q, want status %q reason %q", run.ID, run.Status, run.Reason.String, status, reason)
	}
}

// firstMoveWriterRun returns an onRun that is silent on the first launch and
// files "moved report" on the next one.
func movedWriterReports(e env) func(dir string, argv []string) {
	launches := 0
	return func(dir string, argv []string) {
		launches++
		if launches == 1 {
			return
		}
		e.workerReports("moved report")(dir, argv)
	}
}

func TestWriterMovesToFailoverLane(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"provider block", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			h := useOrderedHerdr(&e)
			r := resumeRequest()
			r.WriterClaudeHome = oldWriterHome
			answer := Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low", Actor: "Budi"}
			var stoppedSeen Lane
			e.deps.FailoverPick = func(_ context.Context, got Request, stopped Lane) (Failover, error) {
				stoppedSeen = stopped
				if got.Title != r.Title || got.Prompt != r.Prompt {
					t.Errorf("pick request = %+v, want the stored request", got)
				}
				return Failover{Lane: answer, ClaudeHome: moveTestHome}, nil
			}
			e.herdr.onRun = movedWriterReports(e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if want := (Lane{Harness: "fake", Model: "model-a", Effort: "high"}); stoppedSeen != want {
				t.Fatalf("stopped lane = %+v, want %+v", stoppedSeen, want)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want 2", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "done", "")
			if runs[0].Pane != "pane-1" || runs[1].Pane != "pane-2" || runs[1].Model != moveTestNewLane {
				t.Fatalf("runs panes/models = %+v, want pane-1 then pane-2 on the new lane", runs)
			}
			if runs[1].Actor.String != "" {
				t.Fatalf("new run actor = %q, want empty", runs[1].Actor.String)
			}
			wantLane := "lane writer fake/model-a -> fake/model-b: provider blocked (usage_limit_reached)"
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, []string{wantLane}) {
				t.Fatalf("lane events = %q, want [%q]", got, wantLane)
			}
			closeAt, openAt := -1, -1
			for i, ev := range h.events {
				if ev == "close pane-1" && closeAt < 0 {
					closeAt = i
				}
				if ev == "open pane-2" && openAt < 0 {
					openAt = i
				}
			}
			if closeAt < 0 || openAt < 0 || closeAt > openAt {
				t.Fatalf("pane order = %v, want close pane-1 before open pane-2", h.events)
			}
			prompt := e.herdr.argvs[1][len(e.herdr.argvs[1])-1]
			if !strings.Contains(prompt, "stopped outside (for example a provider quota)") || !strings.Contains(prompt, "sha-1..HEAD") {
				t.Fatalf("second prompt = %q, want continueWriterNote with the fork sha", prompt)
			}
			stored := storedRequest(t, e, id)
			wantStored := r
			wantStored.Harness, wantStored.Model, wantStored.Effort = answer.Harness, answer.Model, answer.Effort
			wantStored.WriterActor = ""
			wantStored.WriterClaudeHome = moveTestHome
			if !reflect.DeepEqual(stored, wantStored) {
				t.Fatalf("stored request = %+v, want %+v", stored, wantStored)
			}
			events, err := e.led.Events(id)
			if err != nil {
				t.Fatal(err)
			}
			dispatches, clears, clearAfter := 0, 0, false
			for _, ev := range events {
				if ev.Kind == "dispatch" {
					dispatches++
				}
				if ev.Kind == "api-clear" {
					clears++
					if dispatches == 2 {
						clearAfter = true
					}
				}
			}
			if dispatches != 2 || clears != 1 || !clearAfter {
				t.Fatalf("dispatches %d, api-clear %d, after second dispatch %v; want the one clear after the new writer's dispatch", dispatches, clears, clearAfter)
			}
		}},
		{"seat writer old report dropped", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			r := resumeRequest()
			r.Seat = "alt-writer"
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				if err := report.Write(e.reportDir, "T-1", "", "old report"); err != nil {
					t.Errorf("write old report: %v", err)
				}
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, ClaudeHome: moveTestHome}, nil
			}
			launches := 0
			e.herdr.onRun = func(dir string, argv []string) {
				launches++
				if launches == 2 {
					e.workerReports("new report")(dir, argv)
				}
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := eventLines(t, e.led, id, "report"); !slices.Equal(got, []string{"new report"}) {
				t.Fatalf("report events = %q, want only the new writer's report", got)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 || runs[0].Role != "alt-writer" || runs[1].Role != "alt-writer" {
				t.Fatalf("runs = %+v, want two runs in the seat named by the request", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "done", "")
			if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || !strings.Contains(got[0], " -> ") {
				t.Fatalf("lane events = %q, want the one move event", got)
			}
		}},
		{"continue after the old run ended", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			r := resumeRequest()
			id, _ := seedStopped(t, e, r)
			runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "Sule")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.led.EndRun(runID, "stopped", blockedRunStop); err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetStatus(id, "working"); err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetClientPID(id, 4242); err != nil {
				t.Fatal(err)
			}
			deadClient(&e)
			e.deps.PID = func() int { return 9999 }
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}}, nil
			}
			e.herdr.onRun = e.workerReports("did the thing")

			if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want the old stopped run and the continued one", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "done", "")
			if runs[1].Harness != "fake" || runs[1].Model != "model-a" {
				t.Fatalf("continued run = %+v, want the old lane from the stored request", runs[1])
			}
			if picks != 0 {
				t.Fatalf("FailoverPick called %d times, want 0", picks)
			}
			if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
				t.Fatalf("lane events = %q, want none", got)
			}
		}},
		{"provider error that comes back", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			tr := true
			calls := 0
			e.deps.APIError = func(string, string) (APIRecord, bool, error) {
				calls++
				switch {
				case calls <= 4:
					return APIRecord{ID: "e1", Status: 503, Transient: &tr}, true, nil
				case calls == 5:
					return APIRecord{}, false, nil
				default:
					return APIRecord{ID: "e2", Status: 503, Transient: &tr}, true, nil
				}
			}
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
			e.herdr.onRun = movedWriterReports(e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			wantLane := "lane writer fake/model-a -> fake/model-b: provider error (503)"
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, []string{wantLane}) {
				t.Fatalf("lane events = %q, want [%q]", got, wantLane)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want 2", runs)
			}
			if runs[0].Status != "stopped" || !strings.HasPrefix(runs[0].Reason.String, "stalled: ") {
				t.Fatalf("old run = %+v, want stopped with a stalled: reason", runs[0])
			}
			wantRun(t, runs[1], "done", "")
			if _, _, ok, err := e.led.LastLaneBlock("fake", "model-a"); err != nil || ok {
				t.Fatalf("LastLaneBlock = ok %v, err %v; want no block stored for a transient error", ok, err)
			}
		}},
		{"passed over then move", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome, "other/model-c passed over: 0 percent left")
			e.herdr.onRun = movedWriterReports(e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			want := []string{
				"lane writer other/model-c passed over: 0 percent left",
				"lane writer fake/model-a -> fake/model-b: provider blocked (usage_limit_reached)",
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
				t.Fatalf("lane events = %q, want %q", got, want)
			}
		}},
		{"keep panes still closes the old pane", func(t *testing.T) {
			e := keepEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
			e.herdr.onRun = movedWriterReports(e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if !slices.Equal(e.herdr.closed, []string{"pane-1"}) {
				t.Fatalf("closed panes = %v, want only the old pane pane-1", e.herdr.closed)
			}
			if len(e.herdr.argvs) != 2 {
				t.Fatalf("launches = %d, want the first writer and the moved one", len(e.herdr.argvs))
			}
		}},
		{"merge task carries both notes", func(t *testing.T) {
			e := mergeEnv(t)
			mergeLands(&e)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
			e.herdr.onRun = movedWriterReports(e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if len(e.herdr.argvs) != 2 {
				t.Fatalf("launches = %d, want two", len(e.herdr.argvs))
			}
			prompt := e.herdr.argvs[1][len(e.herdr.argvs[1])-1]
			if !strings.Contains(prompt, "stopped outside (for example a provider quota)") || !strings.Contains(prompt, mergeBase1+"..HEAD") {
				t.Fatalf("moved prompt = %q, want the continue note with the fork sha", prompt)
			}
			if !strings.Contains(prompt, "merge note: this worktree already holds the merge of "+mergeSHA1) {
				t.Fatalf("moved prompt = %q, want a fresh merge note", prompt)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}

// closeFailureCase builds the row of a pane close that fails: the task stops
// unset, no replacement pane opens and Continue refuses.
func closeFailureCase(closeErr error) func(t *testing.T) {
	return func(t *testing.T) {
		e := newEnv(t)
		withWriterModel(&e)
		blockRig(&e)
		blockAPI(&e)
		e.herdr.closeErr = closeErr
		e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
		if err == nil {
			t.Fatal("Run succeeded; want the close failure to stop the task")
		}
		dir := filepath.Join(e.project.WorktreesDir, id)
		reason := fmt.Sprintf("close writer pane: %v", closeErr)
		if got, want := singleEscalate(t, e, id), reason+"; worktree kept at "+dir; got != want {
			t.Fatalf("escalate = %q, want %q", got, want)
		}
		wantStatus(t, e.led, id, "stopped")
		wantCause(t, e.led, id, causeUnset)
		runs := taskRuns(t, e, id)
		if len(runs) != 1 {
			t.Fatalf("runs = %+v, want one", runs)
		}
		wantRun(t, runs[0], "stopped", reason)
		if e.herdr.panes != 1 {
			t.Fatalf("panes = %d, want 1 (no new pane)", e.herdr.panes)
		}
		continueRefusal(t, e, id, "not an outside cause (cause: unset)")
	}
}

func TestWriterMoveNotAllowed(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"zero answer", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{}, nil
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want today's stop")
			}
			if picks != 1 {
				t.Fatalf("FailoverPick calls = %d, want 1", picks)
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			if got, want := singleEscalate(t, e, id), todayBlockStop+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want one", runs)
			}
			wantRun(t, runs[0], "stopped", todayBlockStop)
			if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
				t.Fatalf("lane events = %q, want none", got)
			}
		}},
		{"plain stall", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			clk := &fakeClock{now: time.Now()}
			e.deps.Now = clk.Now
			e.deps.StallAfter = 20 * time.Millisecond
			e.deps.Activity = func(string, string) (time.Time, error) {
				clk.now = clk.now.Add(time.Millisecond)
				return time.Time{}, nil
			}
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane}}, nil
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the stall stop")
			}
			if picks != 0 {
				t.Fatalf("FailoverPick calls = %d, want 0 on a plain stall", picks)
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			wantEsc := "stalled: no activity for 20ms after the interrupt; worktree kept at " + dir
			if got := singleEscalate(t, e, id); got != wantEsc {
				t.Fatalf("escalate = %q, want %q", got, wantEsc)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeUnset)
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want one", runs)
			}
			wantRun(t, runs[0], "stopped", "stalled")
			if len(e.herdr.interrupts) != 1 {
				t.Fatalf("interrupts = %v, want one", e.herdr.interrupts)
			}
		}},
		{"second block after a move", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, ClaudeHome: moveTestHome}, nil
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the second block to stop the task")
			}
			if picks != 1 {
				t.Fatalf("FailoverPick calls = %d, want 1", picks)
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			if got, want := singleEscalate(t, e, id), todayBlockStop+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			lane := eventLines(t, e.led, id, "lane")
			if len(lane) != 1 || !strings.Contains(lane[0], " -> ") {
				t.Fatalf("lane events = %q, want only the one move event", lane)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want two", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "stopped", todayBlockStop)
			if e.herdr.panes != 2 {
				t.Fatalf("panes = %d, want 2 (no third pane)", e.herdr.panes)
			}
		}},
		{"second block after a continue", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			r := resumeRequest()
			r.Model = moveTestNewLane
			r.Effort = "low"
			r.WriterActor = ""
			id, _ := seedStopped(t, e, r)
			runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "Sule")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.led.EndRun(runID, "stopped", blockedRunStop); err != nil {
				t.Fatal(err)
			}
			move := "lane writer fake/model-a -> fake/model-b: provider blocked (usage_limit_reached)"
			if err := e.led.AddEvent(id, "lane", move); err != nil {
				t.Fatal(err)
			}
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "fake", Model: "model-c"}}, nil
			}

			if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
				t.Fatal("Continue succeeded; want today's stop after the move event")
			}
			if picks != 0 {
				t.Fatalf("FailoverPick calls = %d, want 0", picks)
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			if got, want := singleEscalate(t, e, id), todayBlockStop+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
				t.Fatalf("cause events = %q, want the newest outside", got)
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, []string{move}) {
				t.Fatalf("lane events = %q, want only the seeded move", got)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want two", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "stopped", todayBlockStop)
			if e.herdr.panes != 1 {
				t.Fatalf("panes = %d, want 1", e.herdr.panes)
			}
		}},
		{"no lane left", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = moveAnswer(Lane{}, "", "fake/model-b passed over: 0 percent left")

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the no-lane stop")
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			wantReason := "waiting for the worker report failed: wait for report: provider error: usage_limit_reached; no failover lane left; worktree kept"
			if got, want := singleEscalate(t, e, id), wantReason+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want one", runs)
			}
			wantRun(t, runs[0], "stopped", todayBlockStop)
			want := []string{"lane writer fake/model-b passed over: 0 percent left"}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
				t.Fatalf("lane events = %q, want %q", got, want)
			}
		}},
		{"failover list not read", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				return Failover{}, errors.New("list on fire")
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the pick error stop")
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			wantReason := "waiting for the worker report failed: wait for report: provider error: usage_limit_reached; failover list not read: list on fire; worktree kept"
			if got, want := singleEscalate(t, e, id), wantReason+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want one", runs)
			}
			wantRun(t, runs[0], "stopped", todayBlockStop)
			if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
				t.Fatalf("lane events = %q, want none", got)
			}
		}},
		{"pane cannot be closed", closeFailureCase(errors.New("pane stuck"))},
		{"pane close deadline stays unset", closeFailureCase(fmt.Errorf("close timed out: %w", context.DeadlineExceeded))},
		{"old report cannot be drained", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			folder := filepath.Join(e.reportDir, "T-1")
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				if err := os.MkdirAll(folder, 0o755); err != nil {
					t.Errorf("make report folder: %v", err)
				}
				if err := os.WriteFile(filepath.Join(folder, "1.txt"), []byte("older pending report"), 0o644); err != nil {
					t.Errorf("write older report: %v", err)
				}
				if err := os.Symlink("/nonexistent/anjir2-report", filepath.Join(folder, "2.txt")); err != nil {
					t.Errorf("write dangling report: %v", err)
				}
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, ClaudeHome: moveTestHome}, nil
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the failed report drain to stop the task")
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			esc := singleEscalate(t, e, id)
			if !strings.HasPrefix(esc, "drop old reports: read report: ") || !strings.Contains(esc, "2.read") || !strings.HasSuffix(esc, "; worktree kept at "+dir) {
				t.Fatalf("escalate = %q, want the drain error and the kept worktree", esc)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeUnset)
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want only the old run", runs)
			}
			if runs[0].Status != "stopped" || !strings.HasPrefix(runs[0].Reason.String, "drop old reports: ") {
				t.Fatalf("old run = %+v, want stopped with the drain reason", runs[0])
			}
			if e.herdr.panes != 1 || e.herdr.runs != 1 {
				t.Fatalf("panes %d, launches %d; want no replacement writer", e.herdr.panes, e.herdr.runs)
			}
			if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
				t.Fatalf("lane events = %q, want none", got)
			}
			continueRefusal(t, e, id, "not an outside cause (cause: unset)")
		}},
		{"crash between close and end of run", func(t *testing.T) {
			e := resumeEnv(t)
			deadClient(&e)
			e.herdr.paneGone = true
			id := seedResume(t, e, "working")

			_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err == nil || !strings.HasPrefix(err.Error(), continueRefused) || !strings.Contains(err.Error(), "is still running") {
				t.Fatalf("Continue error = %v, want a running-run refusal", err)
			}
			if e.herdr.panes != 0 || e.herdr.runs != 0 {
				t.Fatalf("Continue opened panes %d, launches %d; want none", e.herdr.panes, e.herdr.runs)
			}
			_, err = Resume(context.Background(), e.deps, e.repo, e.project, id)
			if err == nil || !strings.HasPrefix(err.Error(), resumeRefused) || !strings.Contains(err.Error(), "pane-1 no longer exists") {
				t.Fatalf("Resume error = %v, want the pane-gone refusal", err)
			}
			if e.herdr.panes != 0 || e.herdr.runs != 0 {
				t.Fatalf("Resume opened panes %d, launches %d; want none", e.herdr.panes, e.herdr.runs)
			}
			wantStatus(t, e.led, id, "working")
		}},
		{"resumed fix run does not move", func(t *testing.T) {
			e := resumeEnv(t)
			deadClient(&e)
			blockRig(&e)
			blockAPI(&e)
			id := seedResume(t, e, "working")
			addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "fake", Model: moveTestNewLane}, ClaudeHome: moveTestHome}, nil
			}

			if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
				t.Fatal("Resume succeeded; want today's provider stop")
			}
			if picks != 0 {
				t.Fatalf("FailoverPick calls = %d, want 0 with a checkpoint", picks)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			if got, want := singleEscalate(t, e, id), todayBlockStop+"; worktree kept at "+resumeDir(e); got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want the one adopted run", runs)
			}
			wantRun(t, runs[0], "stopped", todayBlockStop)
			if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
				t.Fatalf("lane events = %q, want none", got)
			}
		}},
		{"new agent never shows up", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			blockAPI(&e)
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
			e.herdr.waitFails = func(n int) error {
				if n >= 2 {
					return errors.New("agent wait: no agent detected")
				}
				return nil
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the moved agent to stop as not started")
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			dir := filepath.Join(e.project.WorktreesDir, id)
			wantEsc := "agent did not start after relaunch: agent wait: no agent detected; worktree kept at " + dir
			if got := singleEscalate(t, e, id); got != wantEsc {
				t.Fatalf("escalate = %q, want %q", got, wantEsc)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want the blocked old run and the not-started one", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "stopped", runReasonAgentNotStarted)
			if e.herdr.panes != 3 {
				t.Fatalf("panes = %d, want 3 (old, new, relaunched)", e.herdr.panes)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}

type sinceCall struct {
	home, harness, dir string
	since              time.Time
}

func parseRunStart(t *testing.T, run ledger.Run) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, run.StartedAt)
	if err != nil {
		t.Fatalf("parse run %d started_at %q: %v", run.ID, run.StartedAt, err)
	}
	return at
}

func oldSessionBlockAPI(e *env) {
	e.deps.APIError = func(string, string) (APIRecord, bool, error) {
		return APIRecord{ID: "old", Status: 429, Code: moveBlockLabel}, true, nil
	}
}

func TestMovedWriterIgnoresOldSessionError(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"run moves and reads the new home and start", func(t *testing.T) {
			e := newEnv(t)
			addClaudeHarness(&e)
			blockRig(&e)
			oldSessionBlockAPI(&e)
			r := resumeRequest()
			r.Harness, r.Model, r.WriterClaudeHome = "claude", "model-a", oldWriterHome
			lane := Lane{Harness: "claude", Model: moveTestNewLane, Effort: "low"}
			e.deps.FailoverPick = moveAnswer(lane, moveTestHome)
			var calls []sinceCall
			e.deps.WriterAPIErrorSince = func(home, h, dir string, since time.Time) (APIRecord, bool, error) {
				calls = append(calls, sinceCall{home: home, harness: h, dir: dir, since: since})
				if err := report.Write(e.reportDir, "T-1", "", "moved report"); err != nil {
					t.Errorf("write report: %v", err)
				}
				return APIRecord{}, false, nil
			}
			e.herdr.onRun = func(string, []string) {}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := eventLines(t, e.led, id, "report"); !slices.Equal(got, []string{"moved report"}) {
				t.Fatalf("report events = %q, want the moved writer's report", got)
			}
			if len(calls) == 0 {
				t.Fatal("WriterAPIErrorSince was never called for the moved wait")
			}
			call := calls[0]
			if call.home != moveTestHome || call.home == oldWriterHome {
				t.Fatalf("since source home = %q, want the answer's home %q", call.home, moveTestHome)
			}
			if call.harness != "claude" || call.dir != filepath.Join(e.project.WorktreesDir, id) {
				t.Fatalf("since source args = harness %q dir %q, want claude and the worktree", call.harness, call.dir)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want 2", runs)
			}
			if want := parseRunStart(t, runs[1]); !call.since.Equal(want) {
				t.Fatalf("since = %v, want the new run start %v", call.since, want)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "done", "")
		}},
		{"continue after a move reads the continued run start", func(t *testing.T) {
			e := newEnv(t)
			addClaudeHarness(&e)
			blockRig(&e)
			oldSessionBlockAPI(&e)
			r := resumeRequest()
			r.Harness, r.Model, r.Effort = "claude", moveTestNewLane, "low"
			r.WriterActor, r.WriterClaudeHome = "", moveTestHome
			id, _ := seedStopped(t, e, r)
			for _, model := range []string{"model-a", moveTestNewLane} {
				runID, err := e.led.StartRun(id, "code-writer", "claude", model, "pane-0", "")
				if err != nil {
					t.Fatal(err)
				}
				if err := e.led.EndRun(runID, "stopped", blockedRunStop); err != nil {
					t.Fatal(err)
				}
			}
			move := "lane writer claude/model-a -> claude/model-b: provider blocked (usage_limit_reached)"
			if err := e.led.AddEvent(id, "lane", move); err != nil {
				t.Fatal(err)
			}
			var calls []sinceCall
			e.deps.WriterAPIErrorSince = func(home, h, dir string, since time.Time) (APIRecord, bool, error) {
				calls = append(calls, sinceCall{home: home, harness: h, dir: dir, since: since})
				if err := report.Write(e.reportDir, id, "", "continued report"); err != nil {
					t.Errorf("write report: %v", err)
				}
				return APIRecord{}, false, nil
			}
			picks := 0
			e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
				picks++
				return Failover{Lane: Lane{Harness: "claude", Model: "model-c"}}, nil
			}
			e.herdr.onRun = func(string, []string) {}

			if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := eventLines(t, e.led, id, "report"); !slices.Equal(got, []string{"continued report"}) {
				t.Fatalf("report events = %q, want the continued writer's report", got)
			}
			if len(calls) == 0 {
				t.Fatal("WriterAPIErrorSince was never called for the continued wait")
			}
			call := calls[0]
			if call.home != moveTestHome || call.harness != "claude" {
				t.Fatalf("since source args = home %q harness %q, want %q and claude", call.home, call.harness, moveTestHome)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 3 {
				t.Fatalf("runs = %+v, want the two old and the continued run", runs)
			}
			if want := parseRunStart(t, runs[2]); !call.since.Equal(want) {
				t.Fatalf("since = %v, want the continued run start %v", call.since, want)
			}
			if !call.since.After(parseRunStart(t, runs[1])) {
				t.Fatalf("since = %v, want it after the first moved run start %v", call.since, parseRunStart(t, runs[1]))
			}
			if picks != 0 {
				t.Fatalf("FailoverPick calls = %d, want 0", picks)
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, []string{move}) {
				t.Fatalf("lane events = %q, want only the seeded move", got)
			}
		}},
		{"nil field falls back to APIError", func(t *testing.T) {
			e := newEnv(t)
			withWriterModel(&e)
			blockRig(&e)
			oldSessionBlockAPI(&e)
			e.deps.WriterAPIErrorSince = nil
			e.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
			e.herdr.onRun = func(string, []string) {}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, resumeRequest())
			if err == nil {
				t.Fatal("Run succeeded; want the old record to stop the moved writer")
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			dir := filepath.Join(e.project.WorktreesDir, id)
			if got, want := singleEscalate(t, e, id), todayBlockStop+"; worktree kept at "+dir; got != want {
				t.Fatalf("escalate = %q, want %q", got, want)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 2 {
				t.Fatalf("runs = %+v, want 2", runs)
			}
			wantRun(t, runs[0], "stopped", blockedRunStop)
			wantRun(t, runs[1], "stopped", todayBlockStop)
		}},
		{"resume after a move ignores the old error", func(t *testing.T) {
			e := newEnv(t)
			addClaudeHarness(&e)
			deadClient(&e)
			blockRig(&e)
			oldSessionBlockAPI(&e)
			r := resumeRequest()
			r.Harness, r.Model, r.Effort = "claude", moveTestNewLane, "low"
			r.WriterActor, r.WriterClaudeHome = "", moveTestHome
			id, err := e.led.NewTask(r.Title, r.tier(), "t/1-resume-me")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetTaskRequest(id, mustJSON(t, r), resumeDir(e)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(resumeDir(e), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetClientPID(id, 100); err != nil {
				t.Fatal(err)
			}
			runID, err := e.led.StartRun(id, seatWriter, "claude", moveTestNewLane, "pane-1", "")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetSetting(ledger.RunClaudeHomeKey(runID), moveTestHome); err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetStatus(id, "working"); err != nil {
				t.Fatal(err)
			}
			move := "lane writer claude/model-a -> claude/model-b: provider blocked (usage_limit_reached)"
			if err := e.led.AddEvent(id, "lane", move); err != nil {
				t.Fatal(err)
			}
			before := taskRuns(t, e, id)
			if len(before) != 1 {
				t.Fatalf("runs = %+v, want the one adopted run", before)
			}
			var calls []sinceCall
			e.deps.WriterAPIErrorSince = func(home, h, dir string, since time.Time) (APIRecord, bool, error) {
				calls = append(calls, sinceCall{home: home, harness: h, dir: dir, since: since})
				if err := report.Write(e.reportDir, id, "", "resumed report"); err != nil {
					t.Errorf("write report: %v", err)
				}
				return APIRecord{}, false, nil
			}
			e.deps.PID = func() int { return 777 }

			if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err != nil {
				t.Fatalf("Resume: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := eventLines(t, e.led, id, "report"); !slices.Equal(got, []string{"resumed report"}) {
				t.Fatalf("report events = %q, want the resumed writer's report", got)
			}
			if len(calls) == 0 {
				t.Fatal("WriterAPIErrorSince was never called for the resumed wait")
			}
			call := calls[0]
			if call.home != moveTestHome {
				t.Fatalf("since source home = %q, want the adopted run's recorded home %q", call.home, moveTestHome)
			}
			if call.harness != "claude" || call.dir != resumeDir(e) {
				t.Fatalf("since source args = harness %q dir %q, want claude and the worktree", call.harness, call.dir)
			}
			if want := parseRunStart(t, before[0]); !call.since.Equal(want) {
				t.Fatalf("since = %v, want the adopted run start %v", call.since, want)
			}
			runs := taskRuns(t, e, id)
			if len(runs) != 1 || runs[0].Harness != "claude" || runs[0].Model != moveTestNewLane {
				t.Fatalf("runs = %+v, want the one adopted run on the moved lane", runs)
			}
			stored := storedRequest(t, e, id)
			if stored.Harness != "claude" || stored.Model != moveTestNewLane || stored.WriterClaudeHome != moveTestHome {
				t.Fatalf("stored request = %+v, want the moved lane and home kept", stored)
			}
			var written *checkpoint
			for _, cp := range checkpoints(t, e.led, id) {
				if cp.Stage == "written" {
					cp := cp
					written = &cp
				}
			}
			if written == nil || written.Harness != "claude" || written.Model != moveTestNewLane || written.Effort != "low" {
				t.Fatalf("written checkpoint = %+v, want the moved lane from the stored request", written)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}
