package app_test

import (
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestBriefCheckRunsLine: brief check reads the acceptance go test commands of
// a real repository. A required test declared in a package no command runs, and
// a -run name declared outside its command's package, are one warning each.
func TestBriefCheckRunsLine(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/a/a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestInA(t *testing.T) {}\n")
	writeRepoFile(t, repo, "internal/b/b_test.go", "package b\n\nimport \"testing\"\n\nfunc TestInB(t *testing.T) {}\n")
	commitAll(t, repo, "two packages")
	span := "go test ./internal/a/ -count=1 -run '^(TestInA|TestInB)$'"
	text, launch := pinBrief("", "- `"+span+"`", "--scope internal/a --require-tests TestInA,TestInB")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/a"}, RequiredTests: []string{"TestInA", "TestInB"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{
		`runs: TestInB in the -run of "` + span + `" is declared in internal/b, a package that command does not run`,
		"runs: required test TestInB is declared in internal/b, a package no quoted go test command runs",
	}
	if got := pinReportTexts(rep, "warn", "runs: "); !slices.Equal(got, want) {
		t.Errorf("runs warnings = %q, want %q", got, want)
	}
}
