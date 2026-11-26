package runcheck

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// diffSpans is a brief whose Acceptance section quotes the given spans in
// backticks, with a launch line below it.
func diffSpans(spans ...string) ([]byte, int) {
	lines := []string{"## Acceptance", ""}
	for _, sp := range spans {
		lines = append(lines, "`"+sp+"`")
	}
	lines = append(lines, "", `anjir2 run "do it" --scope a.go`)
	return []byte(strings.Join(lines, "\n") + "\n"), len(lines)
}

// runsRepo is a fake repository: path to content. Its fixed-string search
// lists the paths whose content holds the text, in path order.
func runsRepo(files map[string]string) Repo {
	return Repo{
		GrepFixed: func(text string) ([]string, error) {
			var out []string
			for _, p := range slices.Sorted(maps.Keys(files)) {
				if strings.Contains(files[p], text) {
					out = append(out, p)
				}
			}
			return out, nil
		},
		IsTest: func(p string) bool { return strings.HasSuffix(p, "_test.go") },
	}
}

// runsFiles declares TestA in a/, TestB in b/, TestDeep in a/deep/, TestRoot
// at the root and TestHidden in .hidden/; src.go only names TestB, so it is no
// declaration.
var runsFiles = map[string]string{
	"a/a_test.go":            "func TestA(t *testing.T) {}",
	"b/b_test.go":            "func TestB(t *testing.T) {}",
	"a/deep/deep_test.go":    "func TestDeep(t *testing.T) {}",
	"root_test.go":           "func TestRoot(t *testing.T) {}",
	".hidden/hidden_test.go": "func TestHidden(t *testing.T) {}",
	"a/src.go":               "// func TestB( is not a declaration in a test file",
}

// runsTexts returns the texts of the lines with the given tag.
func runsTexts(lines []briefcheck.Line, tag string) []string {
	var out []string
	for _, l := range lines {
		if l.Tag == tag {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestRunsWarnsOnOtherPackage: each -run name declared only outside the
// packages its own command runs is one warning; names inside them, names no
// test file declares, and the launch line are not.
func TestRunsWarnsOnOtherPackage(t *testing.T) {
	span := "go test ./a/ -count=1 -v -run '^(TestA|TestB|TestNew)$'"
	text, launch := diffSpans(span)
	text = []byte(strings.Replace(string(text), "--scope a.go", "--scope a.go `go test ./b/ -run TestA`", 1))
	got := Runs(text, briefcheck.Launch{Line: launch}, runsRepo(runsFiles))
	want := []string{
		`runs: TestB in the -run of "` + span + `" is declared in b, a package that command does not run`,
	}
	if w := runsTexts(got, briefcheck.TagWarn); !slices.Equal(w, want) {
		t.Errorf("warnings = %q, want %q", w, want)
	}
}

// TestRunsRequiredOutsidePackages: a required test declared only outside every
// package the quoted commands run is one warning; a tree pattern that covers it
// turns the check into one ok line.
func TestRunsRequiredOutsidePackages(t *testing.T) {
	l := briefcheck.Launch{RequiredTests: []string{"TestA", "TestB", "TestNew"}}
	text, launch := diffSpans("go test ./a/ -run TestA")
	l.Line = launch
	got := Runs(text, l, runsRepo(runsFiles))
	want := []string{"runs: required test TestB is declared in b, a package no quoted go test command runs"}
	if w := runsTexts(got, briefcheck.TagWarn); !slices.Equal(w, want) {
		t.Errorf("warnings = %q, want %q", w, want)
	}
	text, launch = diffSpans(`test -z "$(gofmt -l .)" && go vet ./... && go test ./...`, "go test ./a/ -run TestA")
	l.Line = launch
	got = Runs(text, l, runsRepo(runsFiles))
	wantOK := []string{"runs: 2 go test commands; every -run name and required test is in a package they run"}
	if ok := runsTexts(got, briefcheck.TagOK); !slices.Equal(ok, wantOK) || len(got) != 1 {
		t.Errorf("lines = %+v, want one ok line %q", got, wantOK)
	}
}

// TestRunsReadsForms: the -run=value and double-quoted forms, a subtest part,
// a "/..." tree, the root package, a value flag whose value is the next word,
// two commands in one span, and a command with a module-path argument, which is
// not read.
func TestRunsReadsForms(t *testing.T) {
	for _, tc := range []struct {
		name string
		span string
		warn []string
	}{
		{"equals form", "go test ./b/ -run=TestA", []string{"TestA"}},
		{"double quotes", `go test ./b/ -run "^TestA$"`, []string{"TestA"}},
		{"subtest", "go test ./b/ -run 'TestA/case_one'", []string{"TestA"}},
		{"tree covers below", "go test ./a/... -run '^(TestA|TestDeep)$'", nil},
		{"dir does not cover below", "go test ./a -run TestDeep", []string{"TestDeep"}},
		{"root", "go test . -run '^(TestRoot|TestA)$'", []string{"TestA"}},
		{"no package is the root", "go test -run TestRoot", nil},
		{"value flag next word", "go test -count 1 ./b/ -run TestB", nil},
		{"second command", "go vet ./... && go test ./b/ -run TestA 2>&1", []string{"TestA"}},
		{"semicolon chain", "go test ./a/ -run TestB; go test ./b/ -run TestB", []string{"TestB"}},
		{"parentheses inside", "go test ./b/ -run 'Test(A)'", []string{"TestA"}},
		{"module path not read", "go test github.com/x/y/b -run TestA", nil},
		{"cleaned path", "go test ././a/../b -run '^(TestB|TestA)$'", []string{"TestA"}},
		{"path leaving the repository not read", "go test ./../b -run TestA", nil},
		{"inside a substitution", `out="$(go test ./b/ -run TestA)"`, []string{"TestA"}},
		{"quoted inside a substitution", `out="$(go test ./b/ -run 'TestA')"`, []string{"TestA"}},
		{"dot directory", "go test ./.hidden -run TestHidden", nil},
	} {
		text, launch := diffSpans(tc.span)
		got := Runs(text, briefcheck.Launch{Line: launch}, runsRepo(runsFiles))
		var names []string
		for _, w := range runsTexts(got, briefcheck.TagWarn) {
			names = append(names, strings.Fields(w)[1])
		}
		if !slices.Equal(names, tc.warn) {
			t.Errorf("%s: %q warns on %q, want %q (lines %+v)", tc.name, tc.span, names, tc.warn, got)
		}
	}
}

// TestRunsAcceptanceLines: plain and fenced lines of the Acceptance section
// are read, a line holding a backtick is read only through its spans, and plain
// lines of other sections are not read.
func TestRunsAcceptanceLines(t *testing.T) {
	text := []byte("## Design\n\ngo test ./b/ -run TestA\n\n## Acceptance\n\n" +
		"go test ./b/ -run TestA\n```\n- go test ./a/ -run TestB\n```\n" +
		"- `go test ./a/ -run TestA` lists TestA and passes.\n\n## Launch\n\nanjir2 run \"do it\"\n")
	got := Runs(text, briefcheck.Launch{Line: strings.Count(string(text), "\n")}, runsRepo(runsFiles))
	want := []string{
		`runs: TestA in the -run of "go test ./b/ -run TestA" is declared in a, a package that command does not run`,
		`runs: TestB in the -run of "go test ./a/ -run TestB" is declared in b, a package that command does not run`,
	}
	if w := runsTexts(got, briefcheck.TagWarn); !slices.Equal(w, want) {
		t.Errorf("warnings = %q, want %q", w, want)
	}
}

// TestRunsNoGoTest: a brief that quotes no go test command, or has one only in
// a fence outside the Acceptance section, gets one skip line; a search error is
// one finding.
func TestRunsNoGoTest(t *testing.T) {
	text, launch := diffSpans("npm test", "pytest -k test_a")
	text = append(text, []byte("## Design\n\n```\ngo test ./b/ -run TestA\n```\n")...)
	want := []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "runs: no go test command"}}
	if got := Runs(text, briefcheck.Launch{Line: launch}, runsRepo(runsFiles)); !slices.Equal(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
	broken := Repo{
		GrepFixed: func(string) ([]string, error) { return nil, errors.New("no git") },
		IsTest:    func(string) bool { return true },
	}
	text, launch = diffSpans("go test ./a/ -run TestA")
	want = []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "runs: grep failed: no git"}}
	if got := Runs(text, briefcheck.Launch{Line: launch}, broken); !slices.Equal(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
}
