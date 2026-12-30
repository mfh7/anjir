package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// chainRepo is reportRepo with HOME and the Claude config directory moved to
// temp directories, so no test reads or writes the real profiles.
func chainRepo(t *testing.T) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	return reportRepo(t)
}

// chainLane is one [[roster]] table of the project config.
func chainLane(harness, model string) string {
	return "\n[[roster]]\nharness = \"" + harness + "\"\nmodel = \"" + model + "\"\n"
}

// writeProject writes .anjir2/project.toml with the test command that a load
// needs, followed by body.
func writeProject(t *testing.T, repo, body string) {
	t.Helper()
	text := "test_cmd = \"go test ./...\"\n" + body
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReportInitRosterOfOneLaneSetsWriter(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, chainLane("claude", "m1"))
	got := unsetKeys(ReportInit(repo))
	want := []string{"seat.code-reviewer.harness", "seat.code-reviewer.model"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unset = %v, want %v: the roster lane sets the writer, and one lane gives the reviewer nothing", got, want)
	}
}

func TestReportInitRosterOfSameLanesLeavesReviewerUnset(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, chainLane("claude", "m1")+chainLane("claude", "m1"))
	got := unsetKeys(ReportInit(repo))
	want := []string{"seat.code-reviewer.harness", "seat.code-reviewer.model"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unset = %v, want %v: two lanes equal to the writer's are no reviewer", got, want)
	}
}

func TestReportInitRosterOfTwoLanesDifferingByModelSetsReviewer(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, chainLane("claude", "m1")+chainLane("claude", "m2"))
	if got := unsetKeys(ReportInit(repo)); len(got) != 0 {
		t.Fatalf("unset = %v, want none: the second lane differs by model, so it is the reviewer", got)
	}
}

func TestReportInitActorSetsBothFieldsOfItsSeat(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, "\n[[actors]]\nname = \"ada\"\nmodel = \"m1\"\nworkstations = [\"claude\"]\n\n[seats.code-writer]\nactor = \"ada\"\n")
	setSettings(t, repo, map[string]string{"seat.code-reviewer.actor": "ada"})
	if got := unsetKeys(ReportInit(repo)); len(got) != 0 {
		t.Fatalf("unset = %v, want none: an actor of each seat fills its harness and model", got)
	}
}

func TestReportInitOverrideHarnessLeavesOnlyModel(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, "\n[seats.code-reviewer]\nharness = \"pi\"\n")
	want := []string{"seat.code-writer.harness", "seat.code-writer.model", "seat.code-reviewer.model"}
	if got := unsetKeys(ReportInit(repo)); !reflect.DeepEqual(got, want) {
		t.Fatalf("unset = %v, want %v", got, want)
	}
}

func TestReportInitTierModelKeyCountsForWriterModel(t *testing.T) {
	repo := chainRepo(t)
	setSettings(t, repo, map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model.reviewed": "m1"})
	want := []string{"seat.code-reviewer.harness", "seat.code-reviewer.model"}
	if got := unsetKeys(ReportInit(repo)); !reflect.DeepEqual(got, want) {
		t.Fatalf("unset = %v, want %v", got, want)
	}
}

func TestReportInitBadProjectFileReportsAllKeys(t *testing.T) {
	repo := chainRepo(t)
	writeProject(t, repo, "\n[[roster\nharness = ")
	if got := unsetKeys(ReportInit(repo)); !reflect.DeepEqual(got, allSeatKeys) {
		t.Fatalf("unset = %v, want all four: an unreadable project file gives no help", got)
	}
}
