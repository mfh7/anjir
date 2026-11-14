package board

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func seatSettings(extra map[string]string) map[string]string {
	s := map[string]string{"manager.pane": "m1", "architect.pane": "a1"}
	for k, v := range extra {
		s[k] = v
	}
	return s
}

// TestSeatModelObservedWinsOverConfigured: the observed model is first, and
// its source says so.
func TestSeatModelObservedWinsOverConfigured(t *testing.T) {
	team := buildTeam(seatSettings(map[string]string{
		"seat.manager.observed-model": "opus", "seat.manager.model": "sonnet",
		"seat.architect.observed-model": "fable", "seat.architect.model": "haiku",
	}), nil, nil, nil, testRoles, testNow)
	for i, want := range []string{"opus", "fable"} {
		if team[i].Model != want || team[i].ModelSource != "observed" {
			t.Errorf("row %d: %q/%q, want %q/observed", i, team[i].Model, team[i].ModelSource, want)
		}
	}
}

// TestSeatModelConfiguredWhenNothingObserved: the configured model fills in.
func TestSeatModelConfiguredWhenNothingObserved(t *testing.T) {
	team := buildTeam(seatSettings(map[string]string{
		"seat.manager.model": "sonnet", "seat.architect.model": "haiku",
	}), nil, nil, nil, testRoles, testNow)
	for i, want := range []string{"sonnet", "haiku"} {
		if team[i].Model != want || team[i].ModelSource != "configured" {
			t.Errorf("row %d: %q/%q, want %q/configured", i, team[i].Model, team[i].ModelSource, want)
		}
	}
}

// TestSeatModelNeither: no model and no source; never a guessed name.
func TestSeatModelNeither(t *testing.T) {
	team := buildTeam(seatSettings(map[string]string{"seat.manager.model": ""}), nil, nil, map[string]string{"": "ghost"}, testRoles, testNow)
	for i := 0; i < 2; i++ {
		if team[i].Model != "" || team[i].ModelSource != "" || team[i].Actor != "" {
			t.Errorf("row %d: %+v, want no model, source or actor", i, team[i])
		}
	}
}

// TestSeatActorFollowsShownModel: the actor is that of the observed model, else
// of the configured one, else none.
func TestSeatActorFollowsShownModel(t *testing.T) {
	actors := map[string]string{"opus": "olga", "sonnet": "sam"}
	team := buildTeam(seatSettings(map[string]string{
		"seat.manager.observed-model": "opus", "seat.manager.model": "sonnet",
		"seat.architect.model": "sonnet",
	}), nil, nil, actors, testRoles, testNow)
	if team[0].Actor != "olga" {
		t.Errorf("manager actor %q, want olga", team[0].Actor)
	}
	if team[1].Actor != "sam" {
		t.Errorf("architect actor %q, want sam (configured model)", team[1].Actor)
	}
	none := buildTeam(seatSettings(nil), nil, nil, actors, testRoles, testNow)
	if none[0].Actor != "" || none[1].Actor != "" {
		t.Errorf("actors %q %q for no model, want none", none[0].Actor, none[1].Actor)
	}
}

// finished makes a done or closed ledger task with an end time.
func finishedTask(id, status, tier, created, finished string) ledger.Task {
	t := ledger.Task{ID: id, Title: "title " + id, Tier: tier, Status: status, CreatedAt: created}
	if finished != "" {
		t.FinishedAt = sql.NullString{String: finished, Valid: true}
	}
	return t
}

func ev(id int64, task, kind, line string) ledger.Event {
	return ledger.Event{ID: id, Task: task, Kind: kind, Line: line}
}

func flowIDs(s Snapshot) []string {
	var out []string
	for _, it := range s.FlowLast {
		out = append(out, it.ID)
	}
	return out
}

// TestFlowLastNewestFirstByEndTime: with no active task, the three newest
// finished tasks (done or closed), by end time, newest first; a zero end time
// falls back to the created time.
func TestFlowLastNewestFirstByEndTime(t *testing.T) {
	tasks := []ledger.Task{
		finishedTask("T-1", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T11:00:00Z"),
		finishedTask("T-2", "closed", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T14:00:00Z"),
		finishedTask("T-3", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T12:00:00Z"),
		finishedTask("T-4", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T13:00:00Z"),
		finishedTask("T-5", "closed", "one-shot", "2026-11-10T15:00:00Z", ""), // no end time: created counts
		finishedTask("T-6", "queued", "one-shot", "2026-11-10T16:00:00Z", ""),
	}
	s := Build("/r", tasks, nil, nil)
	if got, want := flowIDs(s), []string{"T-5", "T-2", "T-4"}; !slices.Equal(got, want) {
		t.Errorf("FlowLast %v, want %v", got, want)
	}
	// DONE and CLOSED in the snapshot are as before.
	if got := ids(s, GroupDone); !slices.Equal(got, []string{"T-1", "T-3", "T-4"}) {
		t.Errorf("DONE %v", got)
	}
}

// TestFlowLastFewerThanThree: what exists is shown.
func TestFlowLastFewerThanThree(t *testing.T) {
	s := Build("/r", []ledger.Task{finishedTask("T-1", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T11:00:00Z")}, nil, nil)
	if got := flowIDs(s); !slices.Equal(got, []string{"T-1"}) {
		t.Errorf("FlowLast %v, want [T-1]", got)
	}
	if got := flowIDs(Build("/r", nil, nil, nil)); len(got) != 0 {
		t.Errorf("FlowLast %v for no tasks", got)
	}
}

// TestFlowLastNotWhileActive: any stopped, open, working or review task turns
// the group off.
func TestFlowLastNotWhileActive(t *testing.T) {
	for _, status := range []string{"stopped", "open", "working", "review"} {
		tasks := []ledger.Task{
			finishedTask("T-1", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T11:00:00Z"),
			finishedTask("T-2", status, "one-shot", "2026-11-10T10:00:00Z", ""),
		}
		if got := flowIDs(Build("/r", tasks, nil, nil)); len(got) != 0 {
			t.Errorf("%s active: FlowLast %v, want none", status, got)
		}
	}
}

// TestFlowLastFinalStages: a done task has every stage done; a closed or a
// stopped-then-closed task has its failed stage marked.
func TestFlowLastFinalStages(t *testing.T) {
	tasks := []ledger.Task{
		finishedTask("T-1", "done", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T11:00:00Z"),
		finishedTask("T-2", "closed", "one-shot", "2026-11-10T10:00:00Z", "2026-11-10T12:00:00Z"),
	}
	events := map[string][]ledger.Event{
		"T-1": {ev(1, "T-1", "dispatch", "worker pi"), ev(2, "T-1", "report", "done"), ev(3, "T-1", "test", "pass: ok"), ev(4, "T-1", "merge", "landed x")},
		"T-2": {ev(5, "T-2", "dispatch", "worker pi"), ev(6, "T-2", "report", "done"), ev(7, "T-2", "test", "fail: boom"), ev(8, "T-2", "escalate", "test failed"), ev(9, "T-2", "close", "no longer needed")},
	}
	s := Build("/r", tasks, nil, events)
	if len(s.FlowLast) != 2 {
		t.Fatalf("FlowLast %v", flowIDs(s))
	}
	closed, done := s.FlowLast[0], s.FlowLast[1]
	for _, st := range done.Stages {
		if st.State != StateDone {
			t.Errorf("done stage %+v", st)
		}
	}
	want := []Stage{{Name: "write", State: StateDone}, {Name: "test", State: StateFailed}, {Name: "land", State: StateWaiting}}
	if !slices.Equal(closed.Stages, want) {
		t.Errorf("closed stages %+v, want %+v", closed.Stages, want)
	}
}
