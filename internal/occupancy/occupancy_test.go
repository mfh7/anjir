package occupancy

import (
	"database/sql"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestCompute(t *testing.T) {
	tests := []struct {
		name          string
		tasks         []ledger.Task
		runs          []ledger.Run
		events        []ledger.Event
		wantRows      int
		wantRowChecks func(t *testing.T, rows []Row)
	}{
		{
			name: "two runs same model different providers merge to one row",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "one-shot", Status: "done", Branch: "t-1"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "kenari/glm-5-3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "zai/glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Seat != "code-writer" {
					t.Errorf("Seat = %q, want code-writer", r.Seat)
				}
				if r.Model != "glm-5.3-flash" {
					t.Errorf("Model = %q, want glm-5.3-flash", r.Model)
				}
				if len(r.Workstations) != 2 {
					t.Errorf("Workstations = %v, want 2 workstations", r.Workstations)
				}
				// Check workstations are sorted
				if r.Workstations[0] != "pi via kenari" || r.Workstations[1] != "pi via zai" {
					t.Errorf("Workstations = %v, want [pi via kenari, pi via zai]", r.Workstations)
				}
				if r.Runs != 2 {
					t.Errorf("Runs = %d, want 2", r.Runs)
				}
				if r.Done != 2 {
					t.Errorf("Done = %d, want 2", r.Done)
				}
			},
		},
		{
			name: "landed no-fix fix rounds counted once per task",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "one-shot", Status: "done", Branch: "t-1"},
				{ID: "T-2", Title: "test2", Tier: "reviewed", Status: "done", Branch: "t-2"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
			},
			events: []ledger.Event{
				{ID: 1, Task: "T-1", Kind: "dispatch", Line: "fix: update logic"},
				{ID: 2, Task: "T-1", Kind: "dispatch", Line: "fix: more updates"},
				{ID: 3, Task: "T-2", Kind: "dispatch", Line: "initial dispatch"},
			},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Landed["one-shot"] != 1 {
					t.Errorf("Landed[one-shot] = %d, want 1", r.Landed["one-shot"])
				}
				if r.Landed["reviewed"] != 1 {
					t.Errorf("Landed[reviewed] = %d, want 1", r.Landed["reviewed"])
				}
				// T-1 has fix: dispatch, T-2 doesn't, so LandedNoFix = 1
				if r.LandedNoFix != 1 {
					t.Errorf("LandedNoFix = %d, want 1", r.LandedNoFix)
				}
				// TasksWithFix counts tasks with fix: dispatch, T-1 has it
				if r.TasksWithFix != 1 {
					t.Errorf("TasksWithFix = %d, want 1", r.TasksWithFix)
				}
			},
		},
		{
			name: "verdict attribution skipped for two reviewer models",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "reviewed", Status: "done", Branch: "t-1"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-reviewer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-1", Role: "code-reviewer", Harness: "pi", Model: "haiku", Status: "done", StartedAt: "2024-01-01T01:00:00Z"},
			},
			events: []ledger.Event{
				{ID: 1, Task: "T-1", Kind: "verdict", Line: "VERDICT: OK"},
			},
			wantRows: 2,
			wantRowChecks: func(t *testing.T, rows []Row) {
				// Both rows should have no verdicts because there are two different models
				for _, r := range rows {
					if len(r.Verdicts) > 0 {
						t.Errorf("Verdicts = %v, want empty for model %s", r.Verdicts, r.Model)
					}
				}
			},
		},
		{
			name: "median odd count",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "one-shot", Status: "open", Branch: "t-1"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:00:10Z", Valid: true}},
				{ID: 2, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:01:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:01:20Z", Valid: true}},
				{ID: 3, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:02:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:02:30Z", Valid: true}},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				// Durations: 10, 20, 30 seconds. Median of 3 is the middle value = 20
				if r.MedianSeconds != 20 {
					t.Errorf("MedianSeconds = %f, want 20", r.MedianSeconds)
				}
			},
		},
		{
			name: "median even count",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "one-shot", Status: "open", Branch: "t-1"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:00:10Z", Valid: true}},
				{ID: 2, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:01:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:01:20Z", Valid: true}},
				{ID: 3, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:02:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:02:30Z", Valid: true}},
				{ID: 4, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:03:00Z", EndedAt: sql.NullString{String: "2024-01-01T00:03:40Z", Valid: true}},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				// Durations: 10, 20, 30, 40 seconds. Median of 4 is (20+30)/2 = 25
				if r.MedianSeconds != 25 {
					t.Errorf("MedianSeconds = %f, want 25", r.MedianSeconds)
				}
			},
		},
		{
			name: "ceiling 3 landed last 3 runs done",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
				{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
				{ID: "T-3", Title: "test3", Tier: "one-shot", Status: "done", Branch: "t-3"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
				{ID: 3, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-03T00:00:00Z"},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Ceiling != "one-shot" {
					t.Errorf("Ceiling = %q, want one-shot", r.Ceiling)
				}
			},
		},
		{
			name: "ceiling one stopped among last 3",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
				{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
				{ID: "T-3", Title: "test3", Tier: "one-shot", Status: "done", Branch: "t-3"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
				{ID: 3, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "stopped", StartedAt: "2024-01-03T00:00:00Z"},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Ceiling != "none yet" {
					t.Errorf("Ceiling = %q, want none yet", r.Ceiling)
				}
			},
		},
		{
			name: "ceiling only 2 landed",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
				{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
				{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
			},
			events:   []ledger.Event{},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Ceiling != "none yet" {
					t.Errorf("Ceiling = %q, want none yet", r.Ceiling)
				}
			},
		},
		{
			name: "verdict ok and blocking",
			tasks: []ledger.Task{
				{ID: "T-1", Title: "test", Tier: "reviewed", Status: "done", Branch: "t-1"},
			},
			runs: []ledger.Run{
				{ID: 1, Task: "T-1", Role: "code-reviewer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
			},
			events: []ledger.Event{
				{ID: 1, Task: "T-1", Kind: "verdict", Line: "VERDICT: OK"},
				{ID: 2, Task: "T-1", Kind: "verdict", Line: "verify: VERDICT: blocking"},
			},
			wantRows: 1,
			wantRowChecks: func(t *testing.T, rows []Row) {
				r := rows[0]
				if r.Verdicts["ok"] != 1 {
					t.Errorf("Verdicts[ok] = %d, want 1", r.Verdicts["ok"])
				}
				if r.Verdicts["blocking"] != 1 {
					t.Errorf("Verdicts[blocking] = %d, want 1", r.Verdicts["blocking"])
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := Compute(tt.tasks, tt.runs, tt.events, "code-reviewer")
			if len(rows) != tt.wantRows {
				t.Fatalf("Compute returned %d rows, want %d", len(rows), tt.wantRows)
			}
			if tt.wantRowChecks != nil {
				tt.wantRowChecks(t, rows)
			}
		})
	}
}

func TestLandingCreditLastRun(t *testing.T) {
	// Test: a task with a writer run stopped on model A and a later writer run done on model B,
	// task done: A's row has Landed 0 and LandedNoFix 0, B's has 1 and 1
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test", Tier: "one-shot", Status: "done", Branch: "t-1"},
	}
	runs := []ledger.Run{
		// Model A: earlier run, stopped
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "model-a", Status: "stopped", StartedAt: "2024-01-01T00:00:00Z"},
		// Model B: later run, done (this is the last run for this seat in this task)
		{ID: 2, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "model-b", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	// Should have 2 rows: model-a and model-b
	if len(rows) != 2 {
		t.Fatalf("Expected 2 rows, got %d", len(rows))
	}

	// Find model-a and model-b rows
	var modelARow, modelBRow Row
	for _, r := range rows {
		if r.Model == "model-a" {
			modelARow = r
		} else if r.Model == "model-b" {
			modelBRow = r
		}
	}

	// Model A: last run is stopped, so no landing credit
	if modelARow.Landed["one-shot"] != 0 {
		t.Errorf("model-a Landed[one-shot] = %d, want 0", modelARow.Landed["one-shot"])
	}
	if modelARow.LandedNoFix != 0 {
		t.Errorf("model-a LandedNoFix = %d, want 0", modelARow.LandedNoFix)
	}

	// Model B: last run is done, task is done, so gets landing credit
	if modelBRow.Landed["one-shot"] != 1 {
		t.Errorf("model-b Landed[one-shot] = %d, want 1", modelBRow.Landed["one-shot"])
	}
	if modelBRow.LandedNoFix != 1 {
		t.Errorf("model-b LandedNoFix = %d, want 1", modelBRow.LandedNoFix)
	}
}

func TestLandingCreditLastRunStopped(t *testing.T) {
	// Test: a task whose last writer run is stopped though the task is done gives no credit to that seat's row
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test", Tier: "one-shot", Status: "done", Branch: "t-1"},
	}
	runs := []ledger.Run{
		// Only one run, but it's stopped (even though task is done)
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "model-a", Status: "stopped", StartedAt: "2024-01-01T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	r := rows[0]
	// Last run is stopped, so no landing credit even though task is done
	if r.Landed["one-shot"] != 0 {
		t.Errorf("Landed[one-shot] = %d, want 0", r.Landed["one-shot"])
	}
	if r.LandedNoFix != 0 {
		t.Errorf("LandedNoFix = %d, want 0", r.LandedNoFix)
	}
}

func TestCeilingIgnoresRunning(t *testing.T) {
	// Test: a row with 3 landed one-shot tasks and three done runs plus one newer running run
	// keeps the one-shot ceiling (running run is ignored)
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
		{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
		{ID: "T-3", Title: "test3", Tier: "one-shot", Status: "done", Branch: "t-3"},
		{ID: "T-4", Title: "test4", Tier: "one-shot", Status: "open", Branch: "t-4"},
	}
	runs := []ledger.Run{
		// Three done runs on three different tasks (these will be landed)
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
		{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
		{ID: 3, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-03T00:00:00Z"},
		// One newer running run on a different task (should be ignored for ceiling)
		{ID: 4, Task: "T-4", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "running", StartedAt: "2024-01-04T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	r := rows[0]
	// Should still have one-shot ceiling because running run is ignored
	// Landed: T-1, T-2, T-3 (all done, last runs are done) = 3
	// Last 3 done/stopped runs: T-3, T-2, T-1 (all done)
	if r.Ceiling != "one-shot" {
		t.Errorf("Ceiling = %q, want one-shot", r.Ceiling)
	}
}

func TestCeilingStoppedAmongLast3(t *testing.T) {
	// Test: with a stopped run among the last 3 done/stopped runs it does not get the ceiling
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
		{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
		{ID: "T-3", Title: "test3", Tier: "one-shot", Status: "done", Branch: "t-3"},
	}
	runs := []ledger.Run{
		// Three done runs
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
		{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
		// Most recent is stopped
		{ID: 3, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "stopped", StartedAt: "2024-01-03T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	r := rows[0]
	// Stopped among last 3 means no ceiling
	if r.Ceiling != "none yet" {
		t.Errorf("Ceiling = %q, want none yet", r.Ceiling)
	}
}

func TestTasksWithFixRenamed(t *testing.T) {
	// Test: the renamed field TasksWithFix (was FixRounds)
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test", Tier: "one-shot", Status: "done", Branch: "t-1"},
		{ID: "T-2", Title: "test2", Tier: "reviewed", Status: "done", Branch: "t-2"},
	}
	runs := []ledger.Run{
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
		{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
	}
	events := []ledger.Event{
		{ID: 1, Task: "T-1", Kind: "dispatch", Line: "fix: update logic"},
		{ID: 2, Task: "T-1", Kind: "dispatch", Line: "fix: more updates"},
		{ID: 3, Task: "T-2", Kind: "dispatch", Line: "initial dispatch"},
	}

	rows := Compute(tasks, runs, events, "code-reviewer")

	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	r := rows[0]
	// T-1 has fix: dispatch, T-2 doesn't, so TasksWithFix = 1
	if r.TasksWithFix != 1 {
		t.Errorf("TasksWithFix = %d, want 1", r.TasksWithFix)
	}
}

func TestComputeSorted(t *testing.T) {
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test", Tier: "one-shot", Status: "open", Branch: "t-1"},
	}
	runs := []ledger.Run{
		{ID: 1, Task: "T-1", Role: "code-reviewer", Harness: "pi", Model: "haiku", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
		{ID: 2, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	// Should be sorted: code-reviewer before code-writer
	if len(rows) != 2 {
		t.Fatalf("Expected 2 rows, got %d", len(rows))
	}
	if rows[0].Seat != "code-reviewer" {
		t.Errorf("First row seat = %q, want code-reviewer", rows[0].Seat)
	}
	if rows[1].Seat != "code-writer" {
		t.Errorf("Second row seat = %q, want code-writer", rows[1].Seat)
	}
}

func TestCeilingTieBreakSameStartedAt(t *testing.T) {
	// Test: when two runs have the same StartedAt, the tie-break is by ID descending (higher ID wins).
	// Shape: 3 landed one-shot tasks, 4 finished runs:
	//   E (older, done, StartedAt earliest, task T-1),
	//   X (done, ID 7, StartedAt=T2, task T-2) and Y (stopped, ID 8, StartedAt=T2, task T-2) tied on StartedAt,
	//   Z1 (done, StartedAt=T3, task T-3) and Z2 (done, StartedAt=T4, latest, task T-3).
	// Last 3 runs by (StartedAt desc, ID desc): Z2, Z1, Y (stopped).
	// Ceiling should be "none yet" because Y is stopped among the last 3.
	// Without the fix (ID < ascending), X would win the tie and ceiling would be "one-shot".
	// For landing: T-1 last run is E (done), T-2 last run is Y (stopped, no credit), T-3 last run is Z2 (done).
	// So Landed[one-shot] = 2 (T-1 and T-3), but we need 3 for ceiling check.
	// To get 3 landed, we need a 4th task T-4 with a done run before the tie.
	tasks := []ledger.Task{
		{ID: "T-1", Title: "test1", Tier: "one-shot", Status: "done", Branch: "t-1"},
		{ID: "T-2", Title: "test2", Tier: "one-shot", Status: "done", Branch: "t-2"},
		{ID: "T-3", Title: "test3", Tier: "one-shot", Status: "done", Branch: "t-3"},
		{ID: "T-4", Title: "test4", Tier: "one-shot", Status: "done", Branch: "t-4"},
	}
	runs := []ledger.Run{
		// E: older run, done, earliest StartedAt, task T-1
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T00:00:00Z"},
		// Task T-4: done run before the tie (to get 3 landed tasks)
		{ID: 5, Task: "T-4", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-01T12:00:00Z"},
		// X and Y: tied on StartedAt, different IDs, X done, Y stopped, both task T-2
		// X: ID 7, done
		{ID: 7, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-02T00:00:00Z"},
		// Y: ID 8, stopped, same StartedAt as X, higher ID should win
		{ID: 8, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "stopped", StartedAt: "2024-01-02T00:00:00Z"},
		// Z1: newer done run, task T-3
		{ID: 9, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-03T00:00:00Z"},
		// Z2: newest done run, task T-3
		{ID: 10, Task: "T-3", Role: "code-writer", Harness: "pi", Model: "glm-5.3-flash", Status: "done", StartedAt: "2024-01-04T00:00:00Z"},
	}
	events := []ledger.Event{}

	rows := Compute(tasks, runs, events, "code-reviewer")

	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	r := rows[0]
	// With the fix (ID > descending), Y (stopped, ID 8) wins the tie over X (done, ID 7).
	// Last 3 runs: Z2 (done), Z1 (done), Y (stopped) -> ceiling "none yet"
	if r.Ceiling != "none yet" {
		t.Errorf("Ceiling = %q, want none yet (Y stopped wins tie over X done)", r.Ceiling)
	}
	// Verify landed count: T-1 (E done), T-3 (Z2 done), T-4 (done) = 3; T-2 last run is Y (stopped, no credit)
	if r.Landed["one-shot"] != 3 {
		t.Errorf("Landed[one-shot] = %d, want 3", r.Landed["one-shot"])
	}
}

// TestComputeVerdictsUseTheGivenReviewerSeat: only the runs of the reviewer seat
// the caller names count verdicts; a run in the seat that no role names does not.
func TestComputeVerdictsUseTheGivenReviewerSeat(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	tasks := []ledger.Task{{ID: "T-1", Status: "done", Tier: "reviewed"}}
	runs := []ledger.Run{
		{ID: 1, Task: "T-1", Role: "alt-reviewer", Model: "m", Status: "done"},
	}
	events := []ledger.Event{{Task: "T-1", Kind: "verdict", Line: "VERDICT: OK"}}
	verdicts := func(reviewer string) int {
		n := 0
		for _, r := range Compute(tasks, runs, events, reviewer) {
			n += r.Verdicts["ok"]
		}
		return n
	}
	if got := verdicts("alt-reviewer"); got != 1 {
		t.Errorf("with alt-reviewer as the reviewer seat: %d ok verdicts, want 1", got)
	}
	if got := verdicts("code-reviewer"); got != 0 {
		t.Errorf("with code-reviewer as the reviewer seat: %d ok verdicts, want 0", got)
	}
}

// TestComputeCountsVerdictsOfEveryReviewerSeat: a doc-reviewer run and a
// code-reviewer run both count their task's verdicts in one Compute, and a
// write seat is not a reviewer.
func TestComputeCountsVerdictsOfEveryReviewerSeat(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	tasks := []ledger.Task{{ID: "T-1", Status: "done", Tier: "reviewed"}, {ID: "T-2", Status: "done", Tier: "reviewed"}, {ID: "T-3", Status: "done", Tier: "reviewed"}}
	runs := []ledger.Run{
		{ID: 1, Task: "T-1", Role: "doc-reviewer", Model: "m", Status: "done"},
		{ID: 2, Task: "T-2", Role: "code-reviewer", Model: "m", Status: "done"},
		{ID: 3, Task: "T-3", Role: "doc-writer", Model: "m", Status: "done"},
	}
	events := []ledger.Event{
		{Task: "T-1", Kind: "verdict", Line: "VERDICT: OK"},
		{Task: "T-2", Kind: "verdict", Line: "VERDICT: OK"},
		{Task: "T-3", Kind: "verdict", Line: "VERDICT: OK"},
	}
	got := map[string]int{}
	for _, r := range Compute(tasks, runs, events, "code-reviewer", "doc-reviewer") {
		got[r.Seat] += r.Verdicts["ok"]
	}
	if got["doc-reviewer"] != 1 || got["code-reviewer"] != 1 || got["doc-writer"] != 0 {
		t.Errorf("verdicts by seat = %v, want doc-reviewer 1, code-reviewer 1, doc-writer 0", got)
	}
}

// TestComputeCountsVerdictsOfTheLegacyReviewerRole: a run stored with the old
// role word still counts its verdicts next to the supplied seats.
func TestComputeCountsVerdictsOfTheLegacyReviewerRole(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	tasks := []ledger.Task{{ID: "T-1", Status: "done", Tier: "reviewed"}}
	runs := []ledger.Run{{ID: 1, Task: "T-1", Role: "reviewer", Model: "m", Status: "done"}}
	events := []ledger.Event{{Task: "T-1", Kind: "verdict", Line: "VERDICT: OK"}}
	n := 0
	for _, r := range Compute(tasks, runs, events, "code-reviewer", "doc-reviewer") {
		n += r.Verdicts["ok"]
	}
	if n != 1 {
		t.Errorf("legacy reviewer verdicts = %d, want 1", n)
	}
}
