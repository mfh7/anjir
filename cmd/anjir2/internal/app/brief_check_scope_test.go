package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// scopeBrief is a brief whose answer 6 names the given text and whose launch
// line carries the given flags. The launch line itself names the flags' values,
// so a check that reads the brief's text finds them. Its Pins section quotes no
// text, so the pins check is a skip line and adds no warning. Its size section
// holds an estimate under the default ticket cap, so the size check is an ok
// line.
func scopeBrief(named, flags string) []byte {
	answers := contractSections + "## Brief questions\n\n" +
		"1 Goal: one\n2 Order: two\n3 Errors: three\n4 Change: four\n5 Tests: five\n" +
		"6 Scope: " + named + "\n7 Pins: seven\n8 Size: eight\n9 Risks: nine\n10 Acceptance: ten\n"
	return []byte(answers + sizeSection + "\n## Pins\n\nnone quoted\n\nanjir2 run \"do it\" " + flags + "\n")
}

// contractSections is the five contract sections, each with text, so the
// contract check is an ok line.
const contractSections = "## Goal\n\nDo it.\n\n## Behaviour and boundaries\n\nThe rule holds.\n\n" +
	"## Scope\n\na.go.\n\n## Required tests\n\nOne test.\n\n## Acceptance\n\nThe command passes.\n\n"

// sizeSection is a size section whose estimate sits under the default ticket
// cap, so a check of it is an ok line.
const sizeSection = "\n## Size\n\nEstimate: 10 changed lines (code 4, tests 6).\n"

// launchReturning is a parser that hands back the given launch and no error.
func launchReturning(l app.BriefLaunch) func([]string) (app.BriefLaunch, []error) {
	return func([]string) (app.BriefLaunch, []error) { return l, nil }
}

// writeRepoFile writes a repository-relative file, creating its directories.
func writeRepoFile(t *testing.T, repo, name, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lineTexts returns the texts of the report's lines with the given tag.
func lineTexts(rep app.BriefReport, tag string) []string {
	var out []string
	for _, l := range rep.Lines {
		if l.Tag == tag {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestBriefCheckScopeFindings: the brief check lists run's scope findings, with
// run's text, as findings of the report.
func TestBriefCheckScopeFindings(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/app.go", "package app\n")
	text := scopeBrief("internal/app/missing.go", "--scope internal/app/missing.go")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"internal/app/missing.go"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "scope: internal/app/missing.go does not exist; list it in --new if the ticket creates it"
	got := lineTexts(rep, "FAIL")
	if len(got) != 1 || got[0] != want {
		t.Errorf("findings = %q, want [%q]", got, want)
	}
	if rep.Findings() != 1 {
		t.Errorf("Report.Findings() = %d, want 1", rep.Findings())
	}
}

// TestBriefCheckScopeWarnsOnly: a path the brief names outside --scope is one
// warn line and no finding.
func TestBriefCheckScopeWarnsOnly(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/app.go", "package app\n")
	writeRepoFile(t, repo, "internal/other/other.go", "package other\n")
	commitAll(t, repo, "scope files")
	text := scopeBrief("internal/app and internal/other/other.go", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "scope: the task names internal/other/other.go, outside --scope (fine if only read)"
	if got := lineTexts(rep, "warn"); len(got) != 1 || got[0] != want {
		t.Errorf("warnings = %q, want [%q]", got, want)
	}
	if rep.Findings() != 0 {
		t.Errorf("Report.Findings() = %d, want none", rep.Findings())
	}
}

// TestBriefCheckScopeUntracked: a scope entry git does not track is one FAIL
// line with run's refusal text, so the brief and the launch agree.
func TestBriefCheckScopeUntracked(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/notes.md", "notes\n")
	text := scopeBrief("internal/app/notes.md", "--scope internal/app/notes.md")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"internal/app/notes.md"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "scope: internal/app/notes.md is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope"
	got := lineTexts(rep, "FAIL")
	if len(got) != 1 || got[0] != want {
		t.Errorf("findings = %q, want [%q]", got, want)
	}
	if rep.Findings() != 1 {
		t.Errorf("Report.Findings() = %d, want 1", rep.Findings())
	}
}

// TestBriefCheckIdentifierWarnings: the identifier warnings run prints when it
// starts are warn lines of the report too.
func TestBriefCheckIdentifierWarnings(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/thing.go", "package app\n\nfunc Exported() {}\n")
	writeRepoFile(t, repo, "internal/other/use.go", "package other\n\nfunc use() { Exported() }\n")
	commitAll(t, repo, "scope files")
	text := scopeBrief("`Exported` lives in internal/app", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "scope: Exported (defined in internal/app/thing.go) is used outside the scope: internal/other/use.go"
	if got := lineTexts(rep, "warn"); len(got) != 1 || got[0] != want {
		t.Errorf("warnings = %q, want [%q]", got, want)
	}
}

// TestBriefCheckRequiredSectionMissing: a launch line with required tests and a
// project without a [required_tests] section is one finding with flow's text.
func TestBriefCheckRequiredSectionMissing(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	text := scopeBrief("TestFoo is the test", "--require-tests TestFoo")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		RequiredTests: []string{"TestFoo"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "required tests need a [required_tests] section in .anjir2/project.toml"
	if got := lineTexts(rep, "FAIL"); len(got) == 0 || !strings.HasPrefix(got[0], want+": add cmd, ") {
		t.Errorf("findings = %q, want the first one to start with %q", got, want)
	}
	if !strings.Contains(strings.Join(lineTexts(rep, "FAIL"), "\n"), want) {
		t.Errorf("report lacks the required-section finding:\n%#v", rep.Lines)
	}
}

// TestBriefCheckSeatScopeFinding: a scope entry that belongs to another write seat is
// a finding with run's own refusal text, so a brief that anjir2 run would
// refuse fails its brief check; the same path under --seat of its own seat is
// no finding.
func TestBriefCheckSeatScopeFinding(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/app.go", "package app\n")
	writeRepoFile(t, repo, "README.md", "# readme\n")
	commitAll(t, repo, "scope files")

	text := scopeBrief("internal/app/app.go and README.md", "--scope internal/app/app.go,README.md")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"internal/app/app.go", "README.md"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := "scope: README.md belongs to the doc-writer seat; this run is in the code-writer seat. Drop it from --scope and give that change to a ticket of the doc-writer seat (--seat doc-writer)"
	if got := lineTexts(rep, "FAIL"); len(got) != 1 || got[0] != want {
		t.Errorf("findings = %q, want [%q]", got, want)
	}

	text = scopeBrief("README.md", "--seat doc-writer --scope README.md")
	rep, err = app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Seat:  "doc-writer",
		Scope: []string{"README.md"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	if got := lineTexts(rep, "FAIL"); len(got) != 0 {
		t.Errorf("doc-writer brief findings = %q, want none", got)
	}
}

// TestBriefCheckAcceptanceNameMissing: a Python acceptance filter name held by
// a committed test file passes, and a missing one is one names warning with no
// finding.
func TestBriefCheckAcceptanceNameMissing(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "tests/test_a.py", "def test_a():\n    pass\n")
	commitAll(t, repo, "test file")
	text := scopeBrief("tests/test_a.py", "--scope tests/test_a.py")
	text = []byte(strings.Replace(string(text), "The command passes.",
		"- `pytest -k \"test_a or test_b\"`", 1))
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Scope: []string{"tests/test_a.py"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{"names: test_b in the acceptance command is in no test file and is not declared new"}
	if got := lineTexts(rep, "warn"); len(got) != 1 || got[0] != want[0] {
		t.Errorf("warnings = %q, want %q", got, want)
	}
	if rep.Findings() != 0 {
		t.Errorf("Report.Findings() = %d, want none", rep.Findings())
	}
}
