package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// pinQuestions is a Brief questions section with ten answers; answer 6 names
// the --scope path the pin tests use.
const pinQuestions = `## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: internal/app
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten

## Size

Estimate: 10 changed lines (code 4, tests 6).

`

// pinBrief builds a brief with the given Pins and Acceptance bullets and the
// given launch flags, and returns it with the launch line's number.
func pinBrief(pins, acceptance, flags string) ([]byte, int) {
	text := pinQuestions + "## Pins\n\n" + pins + "\n\n## Acceptance\n\n" + acceptance +
		"\n\n" + `anjir2 run "do it" ` + flags + "\n"
	return []byte(text), strings.Count(text, "\n")
}

// pinProject writes .anjir2/project.toml with a fixed test command and the
// given base branch, inside the test's temp space.
func pinProject(t *testing.T, repo, baseBranch string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nbase_branch = %q\n",
		t.TempDir(), baseBranch)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pinReportTexts returns the texts of the report's lines with the given tag
// whose text starts with prefix.
func pinReportTexts(rep app.BriefReport, tag, prefix string) []string {
	var out []string
	for _, l := range rep.Lines {
		if l.Tag == tag && strings.HasPrefix(l.Text, prefix) {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestBriefCheckPinInScope: a quoted text held by a test file inside --scope is
// one ok line naming it.
func TestBriefCheckPinInScope(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/pin_test.go", "package app\n\nconst old = \"pinned text\"\n")
	commitAll(t, repo, "pin file")
	text, launch := pinBrief("- `pinned text`\n", "", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{`pins: "pinned text" in internal/app/pin_test.go`}
	if got := pinReportTexts(rep, "ok", "pins: "); !slices.Equal(got, want) {
		t.Errorf("pins ok lines = %q, want %q", got, want)
	}
	if got := pinReportTexts(rep, "FAIL", "pins: "); len(got) != 0 {
		t.Errorf("pins findings = %q, want none", got)
	}
}

// TestBriefCheckPinNamed: a text held only by a test file outside --scope that
// the brief names by its base name is an ok line marked named.
func TestBriefCheckPinNamed(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/other/pin_named_test.go", "package other\n\nconst old = \"named pin text\"\n")
	commitAll(t, repo, "pin file")
	text, launch := pinBrief("- `named pin text` in pin_named_test.go\n", "", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{`pins: "named pin text" in internal/other/pin_named_test.go (named)`}
	if got := pinReportTexts(rep, "ok", "pins: "); !slices.Equal(got, want) {
		t.Errorf("pins ok lines = %q, want %q", got, want)
	}
}

// TestBriefCheckPinOutsideFinding: a text held by test files outside --scope
// that the brief does not name is one finding, with the first file and a count
// of the others.
func TestBriefCheckPinOutsideFinding(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/other/a_test.go", "package other\n\nconst old = \"outside pin text\"\n")
	writeRepoFile(t, repo, "internal/other/b_test.go", "package other\n\nconst old = \"outside pin text\"\n")
	commitAll(t, repo, "pin files")
	text, launch := pinBrief("- `outside pin text`\n", "", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{`pins: "outside pin text" is in internal/other/a_test.go, +1, ` +
		"outside --scope and not named in the brief"}
	if got := pinReportTexts(rep, "FAIL", "pins: "); !slices.Equal(got, want) {
		t.Errorf("pins findings = %q, want %q", got, want)
	}
}

// TestBriefCheckPinNoHit: a quoted text in no test file is an ok line, not a
// finding: a pin only records an old text.
func TestBriefCheckPinNoHit(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	commitAll(t, repo, "empty")
	text, launch := pinBrief("- `never held text`\n", "", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{`pins: "never held text" is in no test file`}
	if got := pinReportTexts(rep, "ok", "pins: "); !slices.Equal(got, want) {
		t.Errorf("pins ok lines = %q, want %q", got, want)
	}
}

// TestBriefCheckPinSourceFileIgnored: a text only a source file holds is in no
// test file, so it is an ok line.
func TestBriefCheckPinSourceFileIgnored(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "internal/app/thing.go", "package app\n\nconst old = \"source only text\"\n")
	commitAll(t, repo, "source file")
	text, launch := pinBrief("- `source only text`\n", "", "--scope internal/app")
	rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"internal/app"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	want := []string{`pins: "source only text" is in no test file`}
	if got := pinReportTexts(rep, "ok", "pins: "); !slices.Equal(got, want) {
		t.Errorf("pins ok lines = %q, want %q", got, want)
	}
}

// TestBriefCheckDiffFormBase: the base branch a bare revision is compared with
// is the checkout's branch when the project sets none, and the project's
// base_branch when it does.
func TestBriefCheckDiffFormBase(t *testing.T) {
	t.Run("no base_branch", func(t *testing.T) {
		repo := initRepo(t)
		writeProject(t, repo, "true", t.TempDir())
		commitAll(t, repo, "project")
		text, launch := pinBrief("", "- `git diff --name-only main`\n", "--scope internal/app")
		rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
			Line: launch, Scope: []string{"internal/app"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		want := []string{fmt.Sprintf(
			"acceptance: %q compares with main, which moves under a running task; "+
				`use "$(git merge-base HEAD main)" or main...HEAD`,
			"git diff --name-only main")}
		if got := pinReportTexts(rep, "FAIL", "acceptance: "); !slices.Equal(got, want) {
			t.Errorf("acceptance findings = %q, want %q", got, want)
		}
	})
	t.Run("base_branch trunk", func(t *testing.T) {
		repo := initRepo(t)
		pinProject(t, repo, "trunk")
		commitAll(t, repo, "project")
		text, launch := pinBrief("",
			"- `git diff --name-only main`\n- `git diff --name-only trunk`\n",
			"--scope internal/app")
		rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{
			Line: launch, Scope: []string{"internal/app"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		want := []string{fmt.Sprintf(
			"acceptance: %q compares with trunk, which moves under a running task; "+
				`use "$(git merge-base HEAD trunk)" or trunk...HEAD`,
			"git diff --name-only trunk")}
		if got := pinReportTexts(rep, "FAIL", "acceptance: "); !slices.Equal(got, want) {
			t.Errorf("acceptance findings = %q, want %q", got, want)
		}
	})
}
