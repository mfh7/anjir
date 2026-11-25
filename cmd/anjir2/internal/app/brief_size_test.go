package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// sizeBrief is a brief with the given size section text (empty for none) and
// the given launch flags. Its Pins section quotes nothing, so the pins check
// is a skip line.
func sizeBrief(size, flags string) []byte {
	text := "## Brief questions\n\n" +
		"1 Goal: one\n2 Order: two\n3 Errors: three\n4 Change: four\n5 Tests: five\n" +
		"6 Scope: pkg\n7 Pins: seven\n8 Size: eight\n9 Risks: nine\n10 Acceptance: ten\n" +
		size
	return []byte(text + "\n## Pins\n\nnone quoted\n\nanjir2 run \"do it\" " + flags + "\n")
}

// sizeSectionText is a size section estimating n changed lines.
func sizeSectionText(n int) string {
	return fmt.Sprintf("\n## Size\n\nEstimate: %d changed lines\n", n)
}

// writeSizeConfig writes .anjir2/project.toml with the default test command and
// the given extra tables, such as a [size] table.
func writeSizeConfig(t *testing.T, repo, extra string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\n%s", t.TempDir(), extra)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repoLines returns n lines of Go source: a package clause and comments.
func repoLines(n int) string {
	return "package pkg\n" + strings.Repeat("// line\n", n-1)
}

// sizeTexts returns the texts of the report's lines with the given tag whose
// text starts "size: ".
func sizeTexts(rep app.BriefReport, tag string) []string {
	var out []string
	for _, l := range rep.Lines {
		if l.Tag == tag && strings.HasPrefix(l.Text, "size: ") {
			out = append(out, l.Text)
		}
	}
	return out
}

// sizeTaskCount is how many tasks the repository's ledger holds.
func sizeTaskCount(t *testing.T, repo string) int {
	t.Helper()
	tasks, err := openLedger(t, repo).Tasks()
	if err != nil {
		t.Fatal(err)
	}
	return len(tasks)
}

// TestBriefCheckSizeLines: the report's size line follows the project's ticket
// cap: a missing section and an estimate over the cap are findings, an estimate
// under it is an ok line, and a cap of 0 turns the check into a skip.
func TestBriefCheckSizeLines(t *testing.T) {
	const missing = `size: no "## Size" section with "Estimate: N changed lines"; every brief estimates its changed lines, code and tests`
	tests := []struct {
		name  string
		extra string
		size  string
		tag   string
		want  string
	}{
		{
			name: "no size section",
			size: "",
			tag:  "FAIL",
			want: missing,
		},
		{
			name: "over the cap",
			size: sizeSectionText(700),
			tag:  "FAIL",
			want: "size: the estimate of 700 changed lines is over the ticket cap 600; split the ticket by testable behaviour",
		},
		{
			name: "under the cap",
			size: sizeSectionText(300),
			tag:  "ok",
			want: "size: estimate 300 of 600 changed lines",
		},
		{
			name:  "the cap is off",
			extra: "[size]\nmax_changed_lines = 0\n",
			size:  sizeSectionText(700),
			tag:   "skip",
			want:  "size: the ticket cap is off",
		},
	}
	repo := initRepo(t)
	writeRepoFile(t, repo, "pkg/a.go", "package pkg\n")
	writeSizeConfig(t, repo, "")
	commitAll(t, repo, "project")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			writeSizeConfig(t, repo, tc.extra)
			rep, err := app.BriefCheck(repo, sizeBrief(tc.size, "--scope pkg"), launchReturning(app.BriefLaunch{
				Scope: []string{"pkg"},
			}))
			if err != nil {
				t.Fatalf("BriefCheck: %v", err)
			}
			if got := sizeTexts(rep, tc.tag); len(got) != 1 || got[0] != tc.want {
				t.Fatalf("%s size lines = %q, want [%q]", tc.tag, got, tc.want)
			}
			if tag := tc.tag; tag != "FAIL" {
				if got := sizeTexts(rep, "FAIL"); len(got) != 0 {
					t.Errorf("size findings = %q, want none", got)
				}
			}
		})
	}
}

// TestBriefCheckPackageWarning: a scope directory already over the package
// limit is one warning and never a finding, the count comes from the committed
// tree at HEAD, a test file and an excluded path are left out, and a git that
// cannot count is one warning too.
func TestBriefCheckPackageWarning(t *testing.T) {
	t.Run("a file entry counts its directory", func(t *testing.T) {
		repo := initRepo(t)
		writeSizeConfig(t, repo, "")
		writeRepoFile(t, repo, "pkg/big.go", repoLines(450))
		writeRepoFile(t, repo, "pkg/big_test.go", repoLines(900))
		commitAll(t, repo, "big package")
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg/big.go"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg/big.go"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		want := "size: package pkg holds 450 source lines, over the package limit 400 (a signal, not a gate)"
		if got := sizeTexts(rep, "warn"); len(got) != 1 || got[0] != want {
			t.Errorf("warnings = %q, want [%q]", got, want)
		}
		if got := sizeTexts(rep, "FAIL"); len(got) != 0 {
			t.Errorf("findings = %q, want none", got)
		}
	})

	t.Run("a directory entry counts itself", func(t *testing.T) {
		repo := initRepo(t)
		writeSizeConfig(t, repo, "")
		writeRepoFile(t, repo, "pkg/big.go", repoLines(450))
		commitAll(t, repo, "big package")
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		want := "size: package pkg holds 450 source lines, over the package limit 400 (a signal, not a gate)"
		if got := sizeTexts(rep, "warn"); len(got) != 1 || got[0] != want {
			t.Errorf("warnings = %q, want [%q]", got, want)
		}
	})

	t.Run("the exclude glob removes the warning", func(t *testing.T) {
		repo := initRepo(t)
		writeSizeConfig(t, repo, "[size]\nexclude = [\"pkg/big.go\"]\n")
		writeRepoFile(t, repo, "pkg/big.go", repoLines(450))
		commitAll(t, repo, "big package")
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		if got := sizeTexts(rep, "warn"); len(got) != 0 {
			t.Errorf("warnings = %q, want none", got)
		}
	})

	t.Run("an uncommitted file does not count", func(t *testing.T) {
		repo := initRepo(t)
		writeSizeConfig(t, repo, "")
		writeRepoFile(t, repo, "pkg/small.go", repoLines(10))
		commitAll(t, repo, "small package")
		writeRepoFile(t, repo, "pkg/uncommitted.go", repoLines(900))
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg/small.go"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg/small.go"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		if got := sizeTexts(rep, "warn"); len(got) != 0 {
			t.Errorf("warnings = %q, want none (the count reads HEAD)", got)
		}
	})

	t.Run("a cap of 0 turns the warning off", func(t *testing.T) {
		repo := initRepo(t)
		writeSizeConfig(t, repo, "[size]\nmax_package_lines = 0\n")
		writeRepoFile(t, repo, "pkg/big.go", repoLines(450))
		commitAll(t, repo, "big package")
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		if got := sizeTexts(rep, "warn"); len(got) != 0 {
			t.Errorf("warnings = %q, want none", got)
		}
	})

	t.Run("no commit gives one warning", func(t *testing.T) {
		repo := t.TempDir()
		git(t, repo, "init", "-b", "main")
		git(t, repo, "config", "user.name", "Test")
		git(t, repo, "config", "user.email", "test@example.com")
		writeSizeConfig(t, repo, "base_branch = \"main\"\n")
		rep, err := app.BriefCheck(repo, sizeBrief(sizeSectionText(10), "--scope pkg/x.go --new pkg/x.go"), launchReturning(app.BriefLaunch{
			Scope: []string{"pkg/x.go"}, New: []string{"pkg/x.go"},
		}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		got := sizeTexts(rep, "warn")
		if len(got) != 1 || !strings.HasPrefix(got[0], "size: package lines unavailable: ") {
			t.Errorf("warnings = %q, want one package-lines warning", got)
		}
		if got := sizeTexts(rep, "FAIL"); len(got) != 0 {
			t.Errorf("size findings = %q, want none", got)
		}
	})
}

// TestRunRefusesBriefOverSize: a brief over the project's ticket cap is refused
// with the report's own text before anything is recorded or any pane opened; a
// brief with no size section is refused too; a plain task is never checked.
func TestRunRefusesBriefOverSize(t *testing.T) {
	t.Run("over the cap", func(t *testing.T) {
		a, f, repo := readyRepo(t)
		brief := "## Brief questions\n\n1 Goal: x\n" + sizeSectionText(700)
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: brief})
		if err == nil {
			t.Fatalf("Run of a brief over the cap: no error, id %q", id)
		}
		want := "run: size: the estimate of 700 changed lines is over the ticket cap 600; split the ticket by testable behaviour"
		if err.Error() != want {
			t.Errorf("Run error = %q, want %q", err.Error(), want)
		}
		if id != "" {
			t.Errorf("refused run returned id %q, want none", id)
		}
		if n := sizeTaskCount(t, repo); n != 0 {
			t.Errorf("refused run left %d tasks, want none", n)
		}
		if f.runCmd != "" {
			t.Errorf("refused run opened a worker pane with %q", f.runCmd)
		}
	})

	t.Run("no size section", func(t *testing.T) {
		a, f, repo := readyRepo(t)
		brief := "## Brief questions\n\n1 Goal: x\n"
		_, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: brief})
		if err == nil {
			t.Fatal("Run of a brief with no size section: no error")
		}
		want := `run: size: no "## Size" section with "Estimate: N changed lines"; every brief estimates its changed lines, code and tests`
		if err.Error() != want {
			t.Errorf("Run error = %q, want %q", err.Error(), want)
		}
		if n := sizeTaskCount(t, repo); n != 0 {
			t.Errorf("refused run left %d tasks, want none", n)
		}
		if f.runCmd != "" {
			t.Errorf("refused run opened a worker pane with %q", f.runCmd)
		}
	})

	t.Run("a plain task is never checked", func(t *testing.T) {
		a, _, repo := readyRepo(t)
		_, err := a.Run(context.Background(), repo, flow.Request{Title: "Plain", Prompt: "work"})
		if err != nil && strings.Contains(err.Error(), "size: ") {
			t.Fatalf("Run of a plain task = %v, want no size refusal", err)
		}
	})
}
