package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// gapChecks is the five contract sections, each with a line of text.
const gapChecks = `## Goal

Deliver the thing.

## Behaviour and boundaries

The rule holds.

## Scope

a.go.

## Required tests

One test.

## Acceptance

The command passes.

`

// briefQuestions is gapChecks and a Brief questions section with ten answers.
// Answer 6 names the launch line's --scope path, as the launch cross-check
// asks.
const briefQuestions = gapChecks + `## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: a.go
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten

## Size

Estimate: 10 changed lines (code 4, tests 6).

`

// briefRepo makes a repository for a brief check and chdirs into it. a.go is
// committed, so the launch line's --scope a.go exists, and the project config
// is committed too, so the check's config load reads it and the tree stays
// clean.
func briefRepo(t *testing.T) string {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "project")
	t.Chdir(repo)
	return repo
}

// writeBrief writes a brief file outside the repository and returns its path.
func writeBrief(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// cleanBriefText is a brief that passes every check of this part: ten answers
// and one launch line whose task file exists and whose decision is real.
func cleanBriefText(t *testing.T) string {
	t.Helper()
	task := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(task, []byte("do it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return briefQuestions + "## Pins\n\n- \"package a\"\n\n```\n" +
		`anjir2 run "$(cat ` + filepath.ToSlash(task) + `)" --scope a.go --decision D-749` + "\n```\n"
}

// gitStatus is git status --porcelain in dir.
func gitStatus(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	return string(out)
}

// TestBriefCheckCleanExitsZero: a brief that passes every check of this part
// exits 0, prints the ok lines and the counts, and writes nothing to stderr.
func TestBriefCheckCleanExitsZero(t *testing.T) {
	briefRepo(t)
	path := writeBrief(t, cleanBriefText(t))
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	for _, want := range []string{
		"brief: " + path + " sha256 ",
		"ok    contract: 5 sections",
		"ok    prose: 17 lines",
		`ok    pins: "package a" is in no test file`,
		"ok    tmp: no line names a shared temp path",
		"brief check: no findings, no warnings",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	for _, want := range []string{"questions:", "gaps:"} {
		if strings.Contains(out, want) {
			t.Errorf("stdout holds %q:\n%s", want, out)
		}
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want empty", errOut)
	}
}

// TestBriefCheckContractMissing: the clean brief with only its Scope section
// removed exits 1 and names that one contract heading.
func TestBriefCheckContractMissing(t *testing.T) {
	briefRepo(t)
	text := strings.Replace(cleanBriefText(t), "## Scope\n\na.go.\n\n", "", 1)
	path := writeBrief(t, text)
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	want := []string{`contract: no "## Scope" section`}
	if got := findingLines(out); !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q\nstdout:\n%s", got, want, out)
	}
	if !strings.Contains(out, "brief check: 1 finding, no warnings") {
		t.Errorf("stdout lacks the count:\n%s", out)
	}
}

// TestBriefCheckOldSectionsNotRequired: a brief with the five contract
// sections and neither old section passes; a brief in the old format gets one
// contract finding for each missing heading and no questions or gaps line.
func TestBriefCheckOldSectionsNotRequired(t *testing.T) {
	task := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(task, []byte("do it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	launch := `anjir2 run "$(cat ` + filepath.ToSlash(task) + `)" --scope a.go --decision D-749`
	extras := "\n## Size\n\nEstimate: 10 changed lines.\n\n## Pins\n\nnone quoted\n\n" + launch + "\n"

	t.Run("contract sections only", func(t *testing.T) {
		briefRepo(t)
		path := writeBrief(t, `## Goal

Do it.

## Behaviour and boundaries

The rule holds.

## Scope

a.go.

## Required tests

One test.

## Acceptance

The command passes.
`+extras)
		code, out, errOut := executeBoth(t, "brief", "check", path)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		for _, want := range []string{"ok    contract: 5 sections", "ok    prose: 8 lines", "brief check: no findings, no warnings"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout lacks %q:\n%s", want, out)
			}
		}
	})

	t.Run("old format", func(t *testing.T) {
		briefRepo(t)
		path := writeBrief(t, `## Gap checks

1 Contract: one
2 Boundaries: two
3 Reach: three
4 Ripple: four
5 Pins: five

## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: a.go
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten
`+extras)
		code, out, errOut := executeBoth(t, "brief", "check", path)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		want := []string{
			`contract: no "## Goal" section`,
			`contract: no "## Behaviour and boundaries" section`,
			`contract: no "## Scope" section`,
			`contract: no "## Required tests" section`,
			`contract: no "## Acceptance" section`,
		}
		if got := findingLines(out); !slices.Equal(got, want) {
			t.Fatalf("findings = %q, want %q\nstdout:\n%s", got, want, out)
		}
		for _, notWant := range []string{"questions:", "gaps:"} {
			if strings.Contains(out, notWant) {
				t.Errorf("stdout holds %q:\n%s", notWant, out)
			}
		}
	})
}

// TestBriefCheckFindingExitsOne: a brief with a finding exits 1 and names it.
func TestBriefCheckFindingExitsOne(t *testing.T) {
	briefRepo(t)
	path := writeBrief(t, briefQuestions)
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	for _, want := range []string{
		"FAIL  launch: no anjir2 run line",
		"skip  scope: no launch flags",
		"skip  tests: no launch flags",
		"skip  pins: no launch flags",
		"skip  acceptance: no launch flags",
		"brief check: 1 finding, no warnings",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want empty", errOut)
	}
}

// TestBriefCheckUsageExitsTwo: a wrong command line and an unreadable file exit
// 2 with one line on stderr.
func TestBriefCheckUsageExitsTwo(t *testing.T) {
	briefRepo(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no args", []string{"brief"}, briefUsage},
		{"no file", []string{"brief", "check"}, briefUsage},
		{"two files", []string{"brief", "check", "a.md", "b.md"}, briefUsage},
		{"wrong word", []string{"brief", "foo", "x.md"}, briefUsage},
		{"missing file", []string{"brief", "check", filepath.Join(t.TempDir(), "nope.md")}, "anjir2: brief check: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := executeBoth(t, tc.args...)
			if code != 2 {
				t.Fatalf("exit code = %d, want 2\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty", out)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr = %q, want it to hold %q", errOut, tc.want)
			}
		})
	}
}

// TestBriefCheckUsesRunParser: the launch flags are read by run's own parser,
// so a bad flag and a bad --scope come back in the flag package's and flow's
// own texts, and the one allowed cat form passes only as the task word.
func TestBriefCheckUsesRunParser(t *testing.T) {
	briefRepo(t)
	for _, tc := range []struct {
		name, line, want, notWant string
		code                      int
	}{
		{
			name: "unknown flag",
			line: `anjir2 run "do it" --bogus`,
			want: "flag provided but not defined: -bogus",
			code: 1,
		},
		{
			name: "bad scope",
			line: `anjir2 run "do it" --scope a,,b`,
			want: "flow: scope has an empty path",
			code: 1,
		},
		{
			// The verify's case: a second cat form is a finding even when its
			// text equals the task (D-754).
			name: "a second cat form",
			line: `anjir2 run "$(cat /dev/null)" --scope a.go --test-cmd "$(cat /dev/null)"`,
			want: "uses a shell expansion $(cat /dev/null)",
			code: 1,
		},
		{
			// The flags parsed and named no task, so no flag stopped the line:
			// the cat form is still a finding (only D-755's flag failure is not).
			name: "a cat form on a line with no task",
			line: `anjir2 run --test-cmd "$(cat /dev/null)" --scope a.go`,
			want: "uses a shell expansion $(cat /dev/null)",
			code: 1,
		},
		{
			name:    "one cat form as the task",
			line:    `anjir2 run "$(cat /dev/null)" --scope a.go`,
			notWant: "uses a shell expansion",
			code:    0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeBrief(t, briefQuestions+tc.line+"\n")
			code, out, _ := executeBoth(t, "brief", "check", path)
			if code != tc.code {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s", code, tc.code, out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("stdout lacks %q:\n%s", tc.want, out)
			}
			if tc.notWant != "" && strings.Contains(out, tc.notWant) {
				t.Errorf("stdout holds %q:\n%s", tc.notWant, out)
			}
		})
	}
}

// TestBriefCheckRequireTestsCap: the 30-test cap is run's own, reported with
// its own text.
func TestBriefCheckRequireTestsCap(t *testing.T) {
	briefRepo(t)
	names := make([]string, 31)
	for i := range names {
		names[i] = fmt.Sprintf("Test%02d", i)
	}
	line := `anjir2 run "do it" --scope a.go --require-tests ` + strings.Join(names, ",")
	path := writeBrief(t, briefQuestions+line+"\n")
	code, out, _ := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
	}
	if want := "at most 30 required tests, got 31"; !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
}

// TestBriefCheckAcceptanceRequireTestsForms: run's parser reads the
// --require-tests flag in its space, equals and one-dash forms, and the names
// it lists are skipped by the acceptance check. The same text inside a
// --test-cmd value is no flag, so TestB is still checked and warned.
func TestBriefCheckAcceptanceRequireTestsForms(t *testing.T) {
	briefRepo(t)
	for _, tc := range []struct {
		name string
		flag string
		warn []string
	}{
		{"space", "--require-tests TestA,TestB", nil},
		{"equals", "--require-tests=TestA,TestB", nil},
		{"one dash", "-require-tests TestA,TestB", nil},
		{"quoted flag value", `--test-cmd "--require-tests=TestB"`, []string{
			"names: TestA in the acceptance command is in no test file and is not declared new",
			"names: TestB in the acceptance command is in no test file and is not declared new",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(briefQuestions, "The command passes.",
				"Run `go test -run 'TestA|TestB'`.", 1)
			text += `anjir2 run "do it" --scope a.go ` + tc.flag + "\n"
			path := writeBrief(t, text)
			_, out, errOut := executeBoth(t, "brief", "check", path)
			if errOut != "" {
				t.Errorf("stderr = %q, want empty", errOut)
			}
			var warns []string
			for _, line := range strings.Split(out, "\n") {
				if w, ok := strings.CutPrefix(line, "warn  "); ok && strings.HasPrefix(w, "names: ") {
					warns = append(warns, w)
				}
			}
			if !slices.Equal(warns, tc.warn) {
				t.Errorf("names warnings = %q, want %q\nstdout:\n%s", warns, tc.warn, out)
			}
			if tc.warn == nil && !strings.Contains(out, "skip  names: no acceptance filter names") {
				t.Errorf("stdout lacks the names skip line:\n%s", out)
			}
		})
	}
}

// TestBriefCheckWritesNothing: the check leaves the working tree and the ledger
// alone.
func TestBriefCheckWritesNothing(t *testing.T) {
	repo := briefRepo(t)
	path := writeBrief(t, cleanBriefText(t))
	before := gitStatus(t, repo)
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if after := gitStatus(t, repo); after != before {
		t.Errorf("git status changed from %q to %q", before, after)
	}
	if before != "" {
		t.Errorf("git status = %q before the check, want a clean tree", before)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Errorf("the check created .anjir2/ledger.db: %v", err)
	}
}

// TestBriefCheckRunRefusals: the refusals run makes before it launches are
// findings, in run's order and with run's own texts. A flag that does not parse
// stops the refusals after it, and the one cat form is then left to the flag
// finding (D-755).
func TestBriefCheckRunRefusals(t *testing.T) {
	briefRepo(t)
	t.Run("three refusals", func(t *testing.T) {
		want := []string{
			runErrText(t, "one", "two"),
			runErrText(t, "work", "--tier", "bogus"),
			runErrText(t, "work", "--reviewer-over-cap"),
		}
		line := `anjir2 run "$(cat ` + filepath.ToSlash(filepath.Join(t.TempDir(), "t.md")) + `)" extra --tier bogus --reviewer-over-cap`
		path := writeBrief(t, briefQuestions+line+"\n")
		code, out, _ := executeBoth(t, "brief", "check", path)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
		}
		if got := findingLines(out); !slices.Equal(got, want) {
			t.Fatalf("findings = %q, want %q", got, want)
		}
	})
	t.Run("a flag error", func(t *testing.T) {
		line := `anjir2 run "$(cat /x)" --bogus`
		path := writeBrief(t, briefQuestions+line+"\n")
		code, out, _ := executeBoth(t, "brief", "check", path)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
		}
		got := findingLines(out)
		if len(got) != 1 || !strings.Contains(got[0], "flag provided but not defined: -bogus") {
			t.Fatalf("findings = %q, want only the flag finding", got)
		}
		if strings.Contains(out, "unknown --tier") || strings.Contains(out, "--reviewer-over-cap") {
			t.Errorf("stdout carries a refusal after the flag error:\n%s", out)
		}
	})
	t.Run("a flag parse error", func(t *testing.T) {
		// R3: the flag error stops the run refusals after it, so the bad tier
		// is never read and the line gives that one finding.
		line := `anjir2 run "task" --tier bogus --bogus`
		path := writeBrief(t, briefQuestions+line+"\n")
		code, out, _ := executeBoth(t, "brief", "check", path)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
		}
		got := findingLines(out)
		if len(got) != 1 || !strings.Contains(got[0], "flag provided but not defined: -bogus") {
			t.Fatalf("findings = %q, want only the flag finding", got)
		}
		if strings.Contains(out, "unknown --tier") || strings.Contains(out, "--reviewer-over-cap") {
			t.Errorf("stdout carries a tier or over-cap finding:\n%s", out)
		}
	})
}

// TestBriefCheckMergeRefusals: brief check reports run's own merge refusals,
// with run's texts, and it never resolves the revision: only run does, at
// launch. A line without --merge keeps its old findings.
func TestBriefCheckMergeRefusals(t *testing.T) {
	briefRepo(t)
	task := "$(cat " + filepath.ToSlash(filepath.Join(t.TempDir(), "t.md")) + ")"
	launch := func(args ...string) string {
		words := []string{"anjir2", "run", strconv.Quote(task)}
		for _, arg := range args {
			words = append(words, strconv.Quote(arg))
		}
		return strings.Join(words, " ")
	}

	cases := []struct {
		name string
		args []string
	}{
		{"empty value", []string{"--merge="}},
		{"blank value", []string{"--merge", " "}},
		{"option shaped", []string{"--merge", "-x"}},
		{"reviewed tier", []string{"--merge", "main", "--tier", "reviewed"}},
		{"facts above one-shot", []string{"--merge", "main", "--facts", "multi-session"}},
		{"brief only", []string{"--merge", "main", "--brief-only"}},
		{"bad tier without merge", []string{"--tier", "bogus"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeBrief(t, briefQuestions+launch(tc.args...)+"\n")
			code, out, _ := executeBoth(t, "brief", "check", path)
			if code != 1 {
				t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
			}
			want := []string{runErrText(t, append([]string{task}, tc.args...)...)}
			if got := findingLines(out); !slices.Equal(got, want) {
				t.Fatalf("findings = %q, want %q", got, want)
			}
		})
	}

	t.Run("unknown rev not resolved", func(t *testing.T) {
		path := writeBrief(t, briefQuestions+launch("--merge", "nosuch")+"\n")
		_, out, _ := executeBoth(t, "brief", "check", path)
		for _, line := range findingLines(out) {
			if strings.Contains(line, "--merge") || strings.Contains(line, "names no commit") {
				t.Fatalf("findings = %q, want no merge finding: only run resolves the revision", findingLines(out))
			}
		}
	})
}

// findingLines returns the texts of the report's finding lines, in order.
func findingLines(report string) []string {
	var out []string
	for _, l := range strings.Split(report, "\n") {
		if text, ok := strings.CutPrefix(l, "FAIL  "); ok {
			out = append(out, text)
		}
	}
	return out
}

// TestBriefCheckLaunchQuoting: a launch line is read the way a shell reads it,
// and the one cat form passes only as the task word.
func TestBriefCheckLaunchQuoting(t *testing.T) {
	briefRepo(t)
	for _, tc := range []struct {
		name    string
		line    string
		code    int
		want    []string
		finding int
	}{
		{
			name:    "escaped quotes in the title",
			line:    `anjir2 run "fix the \"quoted\" text" --scope a.go`,
			code:    1,
			want:    []string{`passes only the title "fix the \"quoted\" text"`},
			finding: 1,
		},
		{
			name:    "cat form as a flag value",
			line:    `anjir2 run "$(cat /dev/null)" --scope a.go --test-cmd "$(cat /dev/null)"`,
			code:    1,
			want:    []string{"uses a shell expansion $(cat /dev/null); write the values literally"},
			finding: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeBrief(t, briefQuestions+tc.line+"\n")
			code, out, _ := executeBoth(t, "brief", "check", path)
			if code != tc.code {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s", code, tc.code, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("stdout lacks %q:\n%s", want, out)
				}
			}
			if n := strings.Count(out, "FAIL  "); n != tc.finding {
				t.Errorf("%d findings, want %d:\n%s", n, tc.finding, out)
			}
		})
	}
}

// TestBriefCheckTitleOnlyWithSections: a brief with a section heading whose
// launch line passes only a title is one finding naming the cure; a brief with
// no section heading gets no title finding.
func TestBriefCheckTitleOnlyWithSections(t *testing.T) {
	briefRepo(t)
	title := briefQuestions + `anjir2 run "do it" --scope a.go` + "\n"
	code, out, _ := executeBoth(t, "brief", "check", writeBrief(t, title))
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
	}
	want := fmt.Sprintf(`FAIL  launch: line %d passes only the title "do it", not the brief file; use "$(cat <brief file>)" as the task: a launch that passes only a title carries no brief to the writer`, strings.Count(title, "\n"))
	if !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}

	// A brief with no section heading keeps today's silence on the title.
	noSections := "# a brief\n\n" + `anjir2 run "do it" --scope a.go` + "\n"
	_, out, _ = executeBoth(t, "brief", "check", writeBrief(t, noSections))
	if strings.Contains(out, "passes only the title") {
		t.Errorf("no-section brief got the title finding:\n%s", out)
	}
}

// TestBriefCheckScopeLinesMatchRun: the brief check prints the same scope
// warnings `anjir2 run` prints, for the same flags and the same task text.
func TestBriefCheckScopeLinesMatchRun(t *testing.T) {
	repo := briefRepo(t)
	for _, name := range []string{"internal/app/app.go", "internal/other/other.go"} {
		p := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "scope files")
	text := briefQuestions + "The task reads internal/app and internal/other/other.go.\n" +
		`anjir2 run "$(cat /dev/null)" --scope internal/app` + "\n"
	path := writeBrief(t, text)
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	f := withRunApp(t)
	runCode, _, runErr := executeBoth(t, "run", text, "--scope", "internal/app")
	if runCode != 0 {
		t.Fatalf("run exit code = %d, want 0\nstderr:\n%s", runCode, runErr)
	}
	if f.req.Prompt != strings.TrimSpace(text) {
		t.Fatalf("run task = %q, want the brief's text", f.req.Prompt)
	}
	var warns, stderr []string
	for _, line := range strings.Split(out, "\n") {
		if w, ok := strings.CutPrefix(line, "warn  "); ok && strings.HasPrefix(w, "scope: ") {
			warns = append(warns, w)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(runErr), "\n") {
		if line != "" {
			stderr = append(stderr, line)
		}
	}
	if len(warns) == 0 {
		t.Fatalf("the brief check printed no warning:\n%s", out)
	}
	if !slices.Equal(warns, stderr) {
		t.Errorf("brief check warnings = %q, run stderr = %q", warns, stderr)
	}
}

// TestBriefCheckUntrackedScopeMatchesRun: an ignored file in --scope is one
// FAIL line of the brief check, and run refuses it with the same text.
func TestBriefCheckUntrackedScopeMatchesRun(t *testing.T) {
	repo := briefRepo(t)
	p := filepath.Join(repo, "docs", "plan.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("docs/plan.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := briefQuestions + "The task reads docs/plan.md.\n" +
		`anjir2 run "do it" --scope docs/plan.md` + "\n"
	path := writeBrief(t, text)
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	want := "scope: docs/plan.md is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope"
	if !strings.Contains(out, "FAIL  "+want) {
		t.Errorf("stdout lacks %q:\n%s", "FAIL  "+want, out)
	}
	if got := runErrText(t, want, "--scope", "docs/plan.md"); got != want {
		t.Errorf("run error = %q, want %q", got, want)
	}
}

// runErrText is the error cmdRun returns for the given words.
func runErrText(t *testing.T, words ...string) string {
	t.Helper()
	err := cmdRun(context.Background(), words)
	if err == nil {
		t.Fatalf("cmdRun(%q) = nil, want an error", words)
	}
	return err.Error()
}

// TestBriefCheckOversizeRefused: a brief over 128 KiB gets that one finding
// and no other check runs.
func TestBriefCheckOversizeRefused(t *testing.T) {
	briefRepo(t)
	path := writeBrief(t, strings.Repeat("x", 128<<10+1))
	code, out, errOut := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	want := "FAIL  brief: " + path + " is over 128 KiB, the limit of one command-line argument on Linux"
	if !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
	if n := strings.Count(out, "FAIL  "); n != 1 {
		t.Errorf("%d findings, want 1:\n%s", n, out)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want empty", errOut)
	}
}

// TestBriefCheckLongLineNotTruncated: a launch line of about 100 KB is read
// whole, so the expansion at its end is still found.
func TestBriefCheckLongLineNotTruncated(t *testing.T) {
	briefRepo(t)
	line := `anjir2 run "do it" ` + strings.Repeat("x", 100_000) + ` $SCOPE`
	path := writeBrief(t, briefQuestions+line+"\n")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() >= 128<<10 {
		t.Fatalf("the brief is %d bytes, want it under the cap", fi.Size())
	}
	code, out, _ := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
	}
	if want := "uses a shell expansion $SCOPE"; !strings.Contains(out, want) {
		t.Errorf("stdout lacks %q:\n%s", want, out)
	}
}

// TestBriefCheckSeatScope: run's seat refusals of the launch line are the
// brief check's FAIL lines, whole and in run's text (pinned for run in
// internal/app/seat_scope_test.go and seatpick_test.go), with exit code 1; the
// line's --seat and --tier reach the check. A line without --scope keeps its
// skip line and still gets the seat refusals.
func TestBriefCheckSeatScope(t *testing.T) {
	repo := briefRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "readme")
	owned := "scope: README.md belongs to the doc-writer seat; this run is in the code-writer seat. Drop it from --scope and give that change to a ticket of the doc-writer seat (--seat doc-writer)"
	briefWriter := `seat "brief-writer" writes briefs only through anjir2 brief write: --seat takes a seat that writes a run's work`
	for _, tc := range []struct {
		flags string
		code  int
		fails []string
	}{
		{"--scope a.go,README.md", 1, []string{owned}},
		{"--seat code-writer --scope README.md", 1, []string{owned}},
		{"--tier one-shot --seat doc-writer --scope README.md", 1, []string{`--tier one-shot is below the minimum tier reviewed of seat "doc-writer": use --tier reviewed or higher`}},
		{"--seat nosuch --scope a.go", 1, []string{`unknown seat "nosuch": the seats are manager, code-writer, code-reviewer, spec-writer, plan-writer, architect, doc-writer, doc-reviewer, brief-reviewer, brief-writer`}},
		{"--seat code-reviewer --scope a.go", 1, []string{`seat "code-reviewer" does "review": --seat takes a seat with does = "write"`}},
		{"--seat brief-writer --scope a.go", 1, []string{briefWriter}},
		{"--seat brief-writer", 1, []string{briefWriter}},
		{"--seat nosuch", 1, []string{`unknown seat "nosuch": the seats are manager, code-writer, code-reviewer, spec-writer, plan-writer, architect, doc-writer, doc-reviewer, brief-reviewer, brief-writer`}},
		{"", 0, nil},
		{"--scope README.md", 0, nil},
		{"--tier reviewed --seat doc-writer --scope README.md", 0, nil},
	} {
		text := briefQuestions + "The task changes a.go and README.md.\n" + `anjir2 run "$(cat /dev/null)" ` + tc.flags + "\n"
		code, out, errOut := executeBoth(t, "brief", "check", writeBrief(t, text))
		var fails []string
		for _, line := range strings.Split(out, "\n") {
			if f, ok := strings.CutPrefix(line, "FAIL  "); ok {
				fails = append(fails, f)
			}
		}
		if code != tc.code || !slices.Equal(fails, tc.fails) {
			t.Errorf("%s: exit %d, FAIL lines %q; want exit %d, %q\nstdout:\n%s\nstderr:\n%s", tc.flags, code, fails, tc.code, tc.fails, out, errOut)
		}
		if !strings.Contains(tc.flags, "--scope") && !strings.Contains(out, "skip  scope: no --scope\n") {
			t.Errorf("%s: stdout lacks the skip line:\n%s", tc.flags, out)
		}
	}
}

// TestBriefCheckSharedTmp: a brief with a line that names /tmp fails with the
// tmp line and exit code 1; the clean brief's run line, whose task file may sit
// under /tmp on Linux, is no finding.
func TestBriefCheckSharedTmp(t *testing.T) {
	briefRepo(t)
	text := cleanBriefText(t) + "\n    git apply /tmp/x.diff\n"
	n := strings.Count(text, "\n")
	path := writeBrief(t, text)
	code, out, _ := executeBoth(t, "brief", "check", path)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\nstdout:\n%s", code, out)
	}
	want := "FAIL  tmp: line " + strconv.Itoa(n) + ` names the shared path /tmp/x.diff; a brief names it in words or uses "$TMPDIR", the task's scratch folder`
	for _, w := range []string{want, "brief check: 1 finding, no warnings"} {
		if !strings.Contains(out, w) {
			t.Errorf("stdout lacks %q:\n%s", w, out)
		}
	}
}

// TestBriefParseHoldRefusals: hold refusals are reported alone, and an earlier error wins.
func TestBriefParseHoldRefusals(t *testing.T) {
	for _, tc := range []struct {
		words []string
		want  string
	}{
		{[]string{"work", "--hold", "--merge", "main"}, holdWithMerge},
		{[]string{"work", "--hold", "--brief-only"}, holdWithBriefOnly},
		{[]string{"work", "--hold", "--brief-only", "--brief-fixed", "T-1"}, briefOnlyWithFixed},
	} {
		_, errs := briefParse(tc.words)
		if len(errs) != 1 || errs[0].Error() != tc.want {
			t.Fatalf("briefParse(%q) errors = %v, want exactly %q", tc.words, errs, tc.want)
		}
	}
	if _, errs := briefParse([]string{"work", "--hold"}); len(errs) != 0 {
		t.Fatalf("briefParse(work --hold) errors = %v, want none", errs)
	}
}
