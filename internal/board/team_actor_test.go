package board

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakeActors is the project's [[actors]] for the lookup tests: ada and bob have
// different models, and carol and dan share one.
func fakeActors() []config.Actor {
	return []config.Actor{
		{Name: "ada", Model: "qwen", Workstations: []string{"pi"}},
		{Name: "bob", Model: "nemotron", Workstations: []string{"opencode"}},
		{Name: "carol", Model: "sonnet", Workstations: []string{"claude"}},
		{Name: "dan", Model: "sonnet", Workstations: []string{"claude"}},
	}
}

// memberByRole returns the first member with the seat, failing when none is.
func memberByRole(t *testing.T, team []Member, seat string) Member {
	t.Helper()
	for _, m := range team {
		if m.Seat == seat {
			return m
		}
	}
	t.Fatalf("no %s in team %+v", seat, team)
	return Member{}
}

// TestBuildTeamRunWithStoredActor: a running run's stored actor is its name,
// even when a single actor has the run's model.
func TestBuildTeamRunWithStoredActor(t *testing.T) {
	runs := []runInfo{{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "qwen", Actor: "zed", Pane: "p1"}}
	team := buildTeam(nil, runs, nil, actorsByModel(fakeActors()), testRoles, testNow)
	if got := memberByRole(t, team, "code-writer").Actor; got != "zed" {
		t.Errorf("stored actor: got %q, want zed", got)
	}
}

// TestBuildTeamRunWithoutActorUsesModel: a run with no stored actor takes the
// name of the one actor that has its model.
func TestBuildTeamRunWithoutActorUsesModel(t *testing.T) {
	runs := []runInfo{{ID: 1, Task: "T-1", Role: "code-writer", Harness: "pi", Model: "qwen", Pane: "p1"}}
	team := buildTeam(nil, runs, nil, actorsByModel(fakeActors()), testRoles, testNow)
	m := memberByRole(t, team, "code-writer")
	if m.Actor != "ada" || m.Model != "qwen" {
		t.Errorf("run without actor: got actor %q model %q, want ada qwen", m.Actor, m.Model)
	}
}

// TestBuildTeamTwoActorsSameModelNoName: two actors with one model give no name,
// and the model stays.
func TestBuildTeamTwoActorsSameModelNoName(t *testing.T) {
	runs := []runInfo{{ID: 1, Task: "T-1", Role: "code-writer", Harness: "claude", Model: "sonnet", Pane: "p1"}}
	team := buildTeam(nil, runs, nil, actorsByModel(fakeActors()), testRoles, testNow)
	m := memberByRole(t, team, "code-writer")
	if m.Actor != "" || m.Model != "sonnet" {
		t.Errorf("shared model: got actor %q model %q, want no actor and sonnet", m.Actor, m.Model)
	}
}

// TestActorsByModel: a model with exactly one actor maps to its name; a model
// two or more actors share, and the empty model, have no entry.
func TestActorsByModel(t *testing.T) {
	got := actorsByModel(fakeActors())
	want := map[string]string{"qwen": "ada", "nemotron": "bob"}
	if len(got) != len(want) {
		t.Fatalf("actorsByModel = %v, want %v", got, want)
	}
	for model, name := range want {
		if got[model] != name {
			t.Errorf("model %q: got %q, want %q", model, got[model], name)
		}
	}
	if _, ok := got["sonnet"]; ok {
		t.Errorf("shared model sonnet has an entry: %v", got)
	}
	if len(actorsByModel(nil)) != 0 {
		t.Errorf("no actors give a non-empty lookup")
	}
}

// TestBuildTeamNoActorsNoNames: with no actors (or a nil lookup) no member has
// a name, and the models are as they were.
func TestBuildTeamNoActorsNoNames(t *testing.T) {
	settings := map[string]string{
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	for name, actors := range map[string]map[string]string{"nil": nil, "empty": actorsByModel(nil)} {
		team := buildTeam(settings, nil, nil, actors, testRoles, testNow)
		for _, m := range team {
			if m.Actor != "" {
				t.Errorf("%s lookup: %s has actor %q", name, m.Seat, m.Actor)
			}
		}
		if team[0].Model != "qwen" || team[1].Model != "sonnet" {
			t.Errorf("%s lookup: models changed: %+v", name, team)
		}
	}
}

// TestBuildTeamIdleSeatsUseModelLookup: an idle code-writer and code-reviewer
// take the name of the actor with their configured model.
func TestBuildTeamIdleSeatsUseModelLookup(t *testing.T) {
	settings := map[string]string{
		"seat.code-writer.harness":   "pi",
		"seat.code-writer.model":     "qwen",
		"seat.code-reviewer.harness": "claude",
		"seat.code-reviewer.model":   "sonnet",
	}
	team := buildTeam(settings, nil, nil, actorsByModel(fakeActors()), testRoles, testNow)
	if w := memberByRole(t, team, "code-writer"); w.Actor != "ada" || w.State != "idle" {
		t.Errorf("idle writer: got %+v, want actor ada idle", w)
	}
	if r := memberByRole(t, team, "code-reviewer"); r.Actor != "" || r.Model != "sonnet" {
		t.Errorf("idle reviewer with a shared model: got %+v, want no actor and sonnet", r)
	}
}

// TestBuildTeamManagerAndArchitectObservedModel: manager and architect take the
// model from seat.<seat>.observed-model, and its actor; unset keeps both empty.
func TestBuildTeamManagerAndArchitectObservedModel(t *testing.T) {
	settings := map[string]string{
		"manager.pane":                "m1",
		"architect.pane":              "a1",
		"seat.manager.observed-model": "qwen",
	}
	probe := map[string]PaneStatus{"m1": {Exists: true, HasAgent: true, Status: "idle"}, "a1": {Exists: true, HasAgent: true, Status: "idle"}}
	team := buildTeam(settings, nil, probe, actorsByModel(fakeActors()), testRoles, testNow)
	mgr := memberByRole(t, team, "manager")
	if mgr.Model != "qwen" || mgr.Actor != "ada" {
		t.Errorf("manager with observed model: got model %q actor %q, want qwen ada", mgr.Model, mgr.Actor)
	}
	arch := memberByRole(t, team, "architect")
	if arch.Model != "" || arch.Actor != "" {
		t.Errorf("architect with no observed model: got model %q actor %q, want empty", arch.Model, arch.Actor)
	}

	// The architect reads its own key, not the manager's.
	settings = map[string]string{
		"manager.pane":                  "m1",
		"architect.pane":                "a1",
		"seat.architect.observed-model": "nemotron",
	}
	team = buildTeam(settings, nil, probe, actorsByModel(fakeActors()), testRoles, testNow)
	if m := memberByRole(t, team, "manager"); m.Model != "" {
		t.Errorf("manager read the architect's key: model %q", m.Model)
	}
	if a := memberByRole(t, team, "architect"); a.Model != "nemotron" || a.Actor != "bob" {
		t.Errorf("architect with observed model: got %+v, want nemotron bob", a)
	}
}

// TestLoadTeamActorsAndObservedModels: Load reads the project's actors and the
// settings of the ledger, and the stored actor of a running run.
func TestLoadTeamActorsAndObservedModels(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := `test_cmd = "go test ./..."

[[actors]]
name = "ada"
model = "qwen"
workstations = ["pi"]

[[actors]]
name = "bob"
model = "nemotron"
workstations = ["opencode"]
`
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("add the board", "one-shot", "t/1-board")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "qwen", "p1", "zed"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	for key, val := range map[string]string{
		"manager.pane":                "m1",
		"seat.manager.observed-model": "nemotron",
	} {
		if err := l.SetSetting(key, val); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	snap, err := Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	mgr := memberByRole(t, snap.Team, "manager")
	if mgr.Model != "nemotron" || mgr.Actor != "bob" {
		t.Errorf("manager: got model %q actor %q, want nemotron bob", mgr.Model, mgr.Actor)
	}
	w := memberByRole(t, snap.Team, "code-writer")
	if w.Actor != "zed" || w.State != "working" {
		t.Errorf("running writer: got %+v, want stored actor zed", w)
	}
	// The idle reviewer has no configured model, so no name.
	if r := memberByRole(t, snap.Team, "code-reviewer"); r.Actor != "" {
		t.Errorf("idle reviewer: got actor %q, want none", r.Actor)
	}
}

// TestTeamActorsBadConfigGivesNoNames: a config that cannot be loaded gives no
// names and does not fail the board.
func TestTeamActorsBadConfigGivesNoNames(t *testing.T) {
	repo := t.TempDir()
	if got := teamActors(teamProject(repo)); len(got) != 0 {
		t.Errorf("missing config: got %v, want nil", got)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("this is not = [toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := teamActors(teamProject(repo)); len(got) != 0 {
		t.Errorf("broken config: got %v, want nil", got)
	}
}
