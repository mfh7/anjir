package board

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// testNow is the snapshot time the buildTeam tests use.
var testNow = time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)

// fakePaneProbe is a test double for PaneProbe.
type fakePaneProbe struct {
	states map[string]PaneStatus
	errs   map[string]error
}

func (f *fakePaneProbe) State(ctx context.Context, pane string) (PaneStatus, error) {
	if err, ok := f.errs[pane]; ok {
		return PaneStatus{}, err
	}
	if st, ok := f.states[pane]; ok {
		return st, nil
	}
	return PaneStatus{}, nil
}

func TestBuildTeamNoSettingsNoRuns(t *testing.T) {
	// No settings and no runs: both idle seat rows should still appear
	settings := map[string]string{}
	team := buildTeam(settings, nil, nil, nil, testRoles, testNow)
	if len(team) != 2 {
		t.Fatalf("expected 2 team members, got %d", len(team))
	}
	if team[0].Seat != "code-writer" || team[0].State != "idle" {
		t.Errorf("first member: got %+v, want code-writer idle", team[0])
	}
	if team[1].Seat != "code-reviewer" || team[1].State != "idle" {
		t.Errorf("second member: got %+v, want code-reviewer idle", team[1])
	}
}

func TestBuildTeamManagerPaneIdle(t *testing.T) {
	settings := map[string]string{
		"manager.pane":               "m1",
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	probe := &fakePaneProbe{
		states: map[string]PaneStatus{
			"m1": {Exists: true, HasAgent: true, Status: "idle"},
		},
	}
	team := buildTeam(settings, nil, probe.states, nil, testRoles, testNow)
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].Seat != "manager" || team[0].State != "idle" || team[0].Pane != "m1" {
		t.Errorf("manager: got %+v, want manager idle m1", team[0])
	}
	if team[0].Model != "" {
		t.Errorf("manager should have no model, got %q", team[0].Model)
	}
}

func TestBuildTeamArchitectPaneGone(t *testing.T) {
	settings := map[string]string{
		"architect.pane":             "a1",
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	probe := &fakePaneProbe{
		states: map[string]PaneStatus{
			"a1": {Exists: false},
		},
	}
	team := buildTeam(settings, nil, probe.states, nil, testRoles, testNow)
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].Seat != "architect" || team[0].State != "gone" {
		t.Errorf("architect: got %+v, want architect gone", team[0])
	}
}

func TestBuildTeamArchitectPaneNoAgent(t *testing.T) {
	settings := map[string]string{
		"architect.pane":             "a1",
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	probe := &fakePaneProbe{
		states: map[string]PaneStatus{
			"a1": {Exists: true, HasAgent: false},
		},
	}
	team := buildTeam(settings, nil, probe.states, nil, testRoles, testNow)
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].Seat != "architect" || team[0].State != "no agent" {
		t.Errorf("architect: got %+v, want architect no agent", team[0])
	}
}

func TestBuildTeamProbeErrorAndNilProbeGiveUnknown(t *testing.T) {
	settings := map[string]string{
		"manager.pane": "m1",
	}
	// Probe error
	probe := &fakePaneProbe{
		errs: map[string]error{
			"m1": context.DeadlineExceeded,
		},
	}
	team := buildTeam(settings, nil, probe.states, nil, testRoles, testNow)
	// Should have manager (unknown) + 2 idle seats
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].State != "unknown" {
		t.Errorf("probe error: got state %q, want unknown", team[0].State)
	}

	// Nil probe
	team = buildTeam(settings, nil, nil, nil, testRoles, testNow)
	// Should have manager (unknown) + 2 idle seats
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].State != "unknown" {
		t.Errorf("nil probe: got state %q, want unknown", team[0].State)
	}
}

func TestBuildTeamOneRunningWriter(t *testing.T) {
	settings := map[string]string{
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	runningRuns := []runInfo{
		{Task: "T-1", Role: "code-writer", Harness: "pi", Model: "qwen", Pane: "p1"},
	}
	team := buildTeam(settings, runningRuns, nil, nil, testRoles, testNow)
	if len(team) != 2 {
		t.Fatalf("expected 2 team members, got %d: %+v", len(team), team)
	}
	if team[0].Seat != "code-writer" || team[0].State != "working" || team[0].Task != "T-1" {
		t.Errorf("writer: got %+v, want code-writer working T-1", team[0])
	}
	if team[1].Seat != "code-reviewer" || team[1].State != "idle" {
		t.Errorf("reviewer: got %+v, want code-reviewer idle", team[1])
	}
}

func TestBuildTeamTwoParallelWritersOrderedByID(t *testing.T) {
	settings := map[string]string{
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	runningRuns := []runInfo{
		{ID: 2, Task: "T-2", Role: "code-writer", Harness: "pi", Model: "qwen", Pane: "p2"},
		{ID: 1, Task: "T-1", Role: "code-writer", Harness: "claude", Model: "sonnet", Pane: "p1"},
	}
	// buildTeam expects runs to be sorted by ID
	slices.SortStableFunc(runningRuns, func(a, b runInfo) int {
		return int(a.ID - b.ID)
	})
	team := buildTeam(settings, runningRuns, nil, nil, testRoles, testNow)
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	// Should be ordered by run ID: 1, 2
	if team[0].Task != "T-1" {
		t.Errorf("first writer: got task %q, want T-1", team[0].Task)
	}
	if team[1].Task != "T-2" {
		t.Errorf("second writer: got task %q, want T-2", team[1].Task)
	}
}

func TestBuildTeamConfiguredSeatModelShownOnIdleRow(t *testing.T) {
	settings := map[string]string{
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	team := buildTeam(settings, nil, nil, nil, testRoles, testNow)
	if len(team) != 2 {
		t.Fatalf("expected 2 team members, got %d: %+v", len(team), team)
	}
	if team[0].Model != "qwen" {
		t.Errorf("writer model: got %q, want qwen", team[0].Model)
	}
	if team[1].Model != "sonnet" {
		t.Errorf("reviewer model: got %q, want sonnet", team[1].Model)
	}
}

func TestBuildTeamManagerRowNeverHasModel(t *testing.T) {
	settings := map[string]string{
		"manager.pane": "m1",
	}
	probe := &fakePaneProbe{
		states: map[string]PaneStatus{
			"m1": {Exists: true, HasAgent: true, Status: "idle"},
		},
	}
	team := buildTeam(settings, nil, probe.states, nil, testRoles, testNow)
	// Should have manager + 2 idle seats
	if len(team) != 3 {
		t.Fatalf("expected 3 team members, got %d: %+v", len(team), team)
	}
	if team[0].Model != "" {
		t.Errorf("manager should never have a model, got %q", team[0].Model)
	}
}

func TestLoadWithTeamSection(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	// Create a task
	id, err := l.NewTask("test task", "one-shot", "t/test")
	if err != nil {
		t.Fatal(err)
	}
	// Start a running run
	if _, err := l.StartRun(id, "code-writer", "pi", "qwen", "p1", ""); err != nil {
		t.Fatal(err)
	}
	// Set settings
	if err := l.SetSetting("seat.code-reviewer.harness", "claude"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("seat.code-reviewer.model", "sonnet"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// Load with nil probe - should still have team from ledger (running run + idle reviewer)
	snap, err := LoadWith(repo, Options{Probe: nil})
	if err != nil {
		t.Fatal(err)
	}
	// Should have 2 members: running writer + idle reviewer
	if len(snap.Team) != 2 {
		t.Errorf("nil probe: expected 2 team members (ledger-only), got %d: %+v", len(snap.Team), snap.Team)
	}
}

func TestItemStages(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}

	// Create a done task
	doneID, err := l.NewTask("done task", "one-shot", "t/done")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(doneID, "dispatch", "worker pi"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(doneID, "report", "done"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(doneID, "test", "pass: all tests pass"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(doneID, "merge", "landed"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(doneID, "done"); err != nil {
		t.Fatal(err)
	}

	// Create a working task
	workingID, err := l.NewTask("working task", "reviewed", "t/working")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(workingID, "dispatch", "worker pi"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(workingID, "working"); err != nil {
		t.Fatal(err)
	}

	// Create a stopped task
	stoppedID, err := l.NewTask("stopped task", "one-shot", "t/stopped")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(stoppedID, "dispatch", "worker pi"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(stoppedID, "escalate", "blocked on X"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(stoppedID, "stopped"); err != nil {
		t.Fatal(err)
	}

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	snap, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}

	// Find the tasks in the snapshot
	var doneItem, workingItem, stoppedItem *Item
	for i := range snap.Groups {
		for j := range snap.Groups[i].Items {
			item := &snap.Groups[i].Items[j]
			switch item.ID {
			case doneID:
				doneItem = item
			case workingID:
				workingItem = item
			case stoppedID:
				stoppedItem = item
			}
		}
	}

	if doneItem == nil {
		t.Fatal("done task not found in snapshot")
	}
	if workingItem == nil {
		t.Fatal("working task not found in snapshot")
	}
	if stoppedItem == nil {
		t.Fatal("stopped task not found in snapshot")
	}

	// Check stages
	if len(doneItem.Stages) == 0 {
		t.Error("done task should have stages")
	}
	if len(workingItem.Stages) == 0 {
		t.Error("working task should have stages")
	}
	if len(stoppedItem.Stages) == 0 {
		t.Error("stopped task should have stages")
	}
}

func TestItemTitleIsFull(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}

	longTitle := "This is a very long title that should not be cut in the snapshot, only in the render"
	id, err := l.NewTask(longTitle, "one-shot", "t/test")
	if err != nil {
		t.Fatal(err)
	}
	// Keep it open - it will be in WORKING group
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	snap, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}

	// Find the item in any group
	var foundItem *Item
	for i := range snap.Groups {
		for j := range snap.Groups[i].Items {
			if snap.Groups[i].Items[j].ID == id {
				foundItem = &snap.Groups[i].Items[j]
				break
			}
		}
		if foundItem != nil {
			break
		}
	}

	if foundItem == nil {
		t.Fatal("task not found in snapshot")
	}

	if foundItem.Title != longTitle {
		t.Errorf("title was cut: got %q, want %q", foundItem.Title, longTitle)
	}
}

// teamRepo is a temp repository whose ledger sets the manager and architect
// panes and has one running code-writer run. It returns the repository path.
func teamRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("test task", "one-shot", "t/test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "qwen", "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("manager.pane", "m1"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("architect.pane", "a1"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestLoadNilProbeLeavesPanesUnknown: with no herdr, the manager and the
// architect rows are "unknown", not "gone", and the other rows stay.
func TestLoadNilProbeLeavesPanesUnknown(t *testing.T) {
	repo := teamRepo(t)
	for name, load := range map[string]func() (Snapshot, error){
		"LoadWith nil probe": func() (Snapshot, error) { return LoadWith(repo, Options{Probe: nil}) },
		"Load":               func() (Snapshot, error) { return Load(repo) },
	} {
		snap, err := load()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		team := snap.Team
		if len(team) != 4 {
			t.Fatalf("%s: got %d rows, want 4: %+v", name, len(team), team)
		}
		if team[0].Seat != "manager" || team[0].State != "unknown" {
			t.Errorf("%s: manager row %+v, want unknown", name, team[0])
		}
		if team[1].Seat != "architect" || team[1].State != "unknown" {
			t.Errorf("%s: architect row %+v, want unknown", name, team[1])
		}
		if team[2].Seat != "code-writer" || team[2].State != "working" {
			t.Errorf("%s: writer row %+v, want working", name, team[2])
		}
		if team[3].Seat != "code-reviewer" || team[3].State != "idle" {
			t.Errorf("%s: reviewer row %+v, want idle", name, team[3])
		}
	}
}

// TestLoadProbeResultsGoneAndUnknown: a real result with Exists false is
// "gone"; a probe error is "unknown".
func TestLoadProbeResultsGoneAndUnknown(t *testing.T) {
	repo := teamRepo(t)
	probe := &fakePaneProbe{
		states: map[string]PaneStatus{"m1": {Exists: false}},
		errs:   map[string]error{"a1": errors.New("socket closed")},
	}
	snap, err := LoadWith(repo, Options{Probe: probe})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Team[0].State != "gone" {
		t.Errorf("manager with Exists false: got %q, want gone", snap.Team[0].State)
	}
	if snap.Team[1].State != "unknown" {
		t.Errorf("architect with probe error: got %q, want unknown", snap.Team[1].State)
	}
}

// hangingProbe is a probe that waits until its context is done.
type hangingProbe struct{}

func (hangingProbe) State(ctx context.Context, pane string) (PaneStatus, error) {
	<-ctx.Done()
	return PaneStatus{}, ctx.Err()
}

// TestProbePaneNilIsNoResult: a nil probe gives an error, so no result is
// recorded for the pane.
func TestProbePaneNilIsNoResult(t *testing.T) {
	_, err := probePane(context.Background(), nil, "m1")
	if !errors.Is(err, errNoProbe) {
		t.Errorf("nil probe: error = %v, want errNoProbe", err)
	}
}

// TestProbePaneTimesOutAfterOneSecond: a probe that never answers is cut off
// by the one-second timeout.
func TestProbePaneTimesOutAfterOneSecond(t *testing.T) {
	start := time.Now()
	_, err := probePane(context.Background(), hangingProbe{}, "p1")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("hanging probe: want a timeout error")
	}
	if elapsed > 2*time.Second {
		t.Errorf("probePane took %v, want about one second", elapsed)
	}
}

// TestBuildTeamEmptyHerdrStatusIsUnknown: a pane that exists with an agent
// but no status text shows "unknown".
func TestBuildTeamEmptyHerdrStatusIsUnknown(t *testing.T) {
	team := buildTeam(map[string]string{"architect.pane": "a1"}, nil,
		map[string]PaneStatus{"a1": {Exists: true, HasAgent: true}}, nil, testRoles, testNow)
	if team[0].State != "unknown" {
		t.Errorf("empty status: got %q, want unknown", team[0].State)
	}
}

// bgAt is the RFC3339 UTC time d away from testNow, as the watchdog writes a
// seat's background setting.
func bgAt(d time.Duration) string {
	return testNow.Add(d).UTC().Format(time.RFC3339)
}

// TestBuildTeamManagerBackgroundStates: a manager whose herdr state is idle or
// done with a fresh background time shows "waiting (bg)"; the other cases keep
// the herdr state.
func TestBuildTeamManagerBackgroundStates(t *testing.T) {
	cases := []struct {
		name  string
		herdr string
		bg    string
		want  string
	}{
		{"idle 10s old", "idle", bgAt(-10 * time.Second), "waiting (bg)"},
		{"done 59s old", "done", bgAt(-59 * time.Second), "waiting (bg)"},
		{"idle 61s old", "idle", bgAt(-61 * time.Second), "idle"},
		{"working fresh", "working", bgAt(-time.Second), "working"},
		{"blocked fresh", "blocked", bgAt(-time.Second), "blocked"},
		{"gone fresh", "", bgAt(-time.Second), "gone"},
		{"empty value", "idle", "", "idle"},
		{"unparsable value", "idle", "not a time", "idle"},
		{"future 30s", "idle", bgAt(30 * time.Second), "waiting (bg)"},
		{"future 5m", "idle", bgAt(5 * time.Minute), "idle"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			settings := map[string]string{"manager.pane": "m1", "seat.manager.background": c.bg}
			probe := map[string]PaneStatus{"m1": {Exists: c.herdr != "", HasAgent: true, Status: c.herdr}}
			if c.herdr == "" {
				probe["m1"] = PaneStatus{Exists: false}
			}
			team := buildTeam(settings, nil, probe, nil, testRoles, testNow)
			if team[0].State != c.want {
				t.Errorf("state = %q, want %q", team[0].State, c.want)
			}
		})
	}
}

// TestBuildTeamArchitectBackgroundAndNoLeak: the architect uses its own
// background key, and the manager's value does not change the architect.
func TestBuildTeamArchitectBackgroundAndNoLeak(t *testing.T) {
	idle := map[string]PaneStatus{
		"m1": {Exists: true, HasAgent: true, Status: "idle"},
		"a1": {Exists: true, HasAgent: true, Status: "idle"},
	}

	settings := map[string]string{
		"manager.pane": "m1", "architect.pane": "a1",
		"seat.architect.background": bgAt(-10 * time.Second),
	}
	team := buildTeam(settings, nil, idle, nil, testRoles, testNow)
	if team[0].Seat != "manager" || team[0].State != "idle" {
		t.Errorf("manager without its key: %q, want idle", team[0].State)
	}
	if team[1].Seat != "architect" || team[1].State != "waiting (bg)" {
		t.Errorf("architect with its key: %q, want waiting (bg)", team[1].State)
	}

	// Only the manager's key is fresh: the architect stays idle.
	settings = map[string]string{
		"manager.pane": "m1", "architect.pane": "a1",
		"seat.manager.background": bgAt(-10 * time.Second),
	}
	team = buildTeam(settings, nil, idle, nil, testRoles, testNow)
	if team[0].State != "waiting (bg)" {
		t.Errorf("manager with its key: %q, want waiting (bg)", team[0].State)
	}
	if team[1].State != "idle" {
		t.Errorf("architect got the manager's value: %q, want idle", team[1].State)
	}
}

// TestLoadWithBackgroundSettings: the two background settings are read from a
// real ledger, and the snapshot time of Options.Now is the one they are judged
// against.
func TestLoadWithBackgroundSettings(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"manager.pane":              "m1",
		"architect.pane":            "a1",
		"seat.architect.background": bgAt(-120 * time.Second),
		"seat.manager.background":   bgAt(-10 * time.Second),
	} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	probe := &fakePaneProbe{states: map[string]PaneStatus{
		"m1": {Exists: true, HasAgent: true, Status: "idle"},
		"a1": {Exists: true, HasAgent: true, Status: "idle"},
	}}

	snap, err := LoadWith(repo, Options{Probe: probe, Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	// manager, architect, and the two idle seats
	if len(snap.Team) != 4 {
		t.Fatalf("team has %d members, want 4: %+v", len(snap.Team), snap.Team)
	}
	if snap.Team[0].State != "waiting (bg)" {
		t.Errorf("manager state = %q, want waiting (bg)", snap.Team[0].State)
	}
	if snap.Team[1].State != "idle" {
		t.Errorf("architect state = %q, want idle (its value is 120s old)", snap.Team[1].State)
	}
}

// TestBuildTeamAPIErrorLabelOfSeats: a manager or architect row carries the label
// of its seat.<seat>.api-error setting; an empty or unset setting gives none.
func TestBuildTeamAPIErrorLabelOfSeats(t *testing.T) {
	settings := map[string]string{
		"manager.pane":                 "m1",
		"architect.pane":               "a1",
		"seat.manager.api-error":       "usage_limit_reached",
		"seat.architect.api-error":     "",
		"seat.code-writer.api-error":   "503",
		"seat.code-writer.harness":     "pi",
		"seat.code-writer.model":       "qwen",
		"seat.code-reviewer.api-error": "429",
	}
	probe := map[string]PaneStatus{
		"m1": {Exists: true, HasAgent: true, Status: "idle"},
		"a1": {Exists: true, HasAgent: true, Status: "idle"},
	}
	team := buildTeam(settings, nil, probe, nil, testRoles, testNow)
	if len(team) != 4 {
		t.Fatalf("expected 4 members, got %d: %+v", len(team), team)
	}
	if team[0].Seat != "manager" || team[0].APIError != "usage_limit_reached" {
		t.Errorf("manager: APIError = %q, want usage_limit_reached (%+v)", team[0].APIError, team[0])
	}
	if team[1].Seat != "architect" || team[1].APIError != "" {
		t.Errorf("architect: APIError = %q, want empty (%+v)", team[1].APIError, team[1])
	}
	for _, m := range team[2:] {
		if m.APIError != "" {
			t.Errorf("worker row %s has APIError %q; worker rows are not changed", m.Seat, m.APIError)
		}
	}
}

// TestBuildTeamAPIErrorNotOnRunningWorker: a running worker keeps an empty
// APIError even when a setting of its seat holds a value.
func TestBuildTeamAPIErrorNotOnRunningWorker(t *testing.T) {
	settings := map[string]string{"seat.code-writer.api-error": "503"}
	runs := []runInfo{{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "qwen", Pane: "w1"}}
	team := buildTeam(settings, runs, nil, nil, testRoles, testNow)
	if len(team) != 2 || team[0].Seat != "code-writer" || team[0].APIError != "" {
		t.Fatalf("worker row = %+v, want no APIError", team)
	}
}
