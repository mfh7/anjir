// Package flagcheck checks the flag lists of a brief's launch line against the
// repository and against the brief: the required tests against the test files,
// and every --scope, --new and --require-tests value against the brief's text.
package flagcheck

import (
	"fmt"
	"path"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// Repo is what the required-test lookup needs from the repository: the search
// for one name, the test-file rule, and the directory rule. It takes and
// returns repository-relative paths, as the scope entries are.
type Repo struct {
	Grep   func(name string) ([]string, error)
	IsTest func(path string) bool
	IsDir  func(path string) bool
}

// maxTestCandidates is how many paths a "can go in" line names before the rest
// becomes a count.
const maxTestCandidates = 3

// Tests checks each required test name against the repository's test files, in
// the launch's order. A name held by a test file inside --scope is a pass; one
// held only outside is a warning; one no test file holds is a finding unless the
// brief's Required tests section declares it new, in which case a --new or
// --scope path can hold it.
func Tests(l briefcheck.Launch, newTests map[string]bool, r Repo) []briefcheck.Line {
	var out []briefcheck.Line
	for _, name := range l.RequiredTests {
		out = append(out, testLine(name, l, newTests, r)...)
	}
	return out
}

// testLine is the one check of one required test name.
func testLine(name string, l briefcheck.Launch, newTests map[string]bool, r Repo) []briefcheck.Line {
	files, err := r.Grep(name)
	if err != nil {
		return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "tests: grep failed: " + err.Error()}}
	}
	var tests []string
	for _, f := range files {
		if r.IsTest(f) {
			tests = append(tests, f)
		}
	}
	for _, f := range tests {
		if ScopeHolds(l.Scope, f) {
			text := fmt.Sprintf("tests: %s in %s", name, f)
			if rest := len(tests) - 1; rest > 0 {
				text += fmt.Sprintf(", +%d", rest)
			}
			return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: text}}
		}
	}
	if len(tests) > 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
			"tests: %s is in %s, outside --scope (fine if it runs unchanged)", name, tests[0])}}
	}
	if !newTests[name] {
		return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: fmt.Sprintf(
			"tests: %s is in no test file and \"## Required tests\" does not declare it new", name)}}
	}
	candidates := testCandidates(l, r)
	if len(candidates) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: fmt.Sprintf(
			"tests: %s is in no test file, and no --new or --scope path can hold a new test", name)}}
	}
	return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
		"tests: %s is in no test file yet; it can go in %s", name, candidateList(candidates))}}
}

// testCandidates lists the --new and --scope paths that can hold a new test: a
// test file, a --scope directory, or a new directory named by --new. Each path
// appears once, in the launch's order.
func testCandidates(l briefcheck.Launch, r Repo) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, p := range l.New {
		if r.IsTest(p) {
			add(p)
		}
	}
	for _, p := range l.Scope {
		if r.IsTest(p) {
			add(p)
		}
	}
	for _, p := range l.Scope {
		if r.IsDir(p) {
			add(p)
		}
	}
	for _, p := range l.New {
		if path.Ext(p) == "" {
			add(p)
		}
	}
	return out
}

// candidateList names up to maxTestCandidates candidates, the rest a count.
func candidateList(c []string) string {
	if len(c) <= maxTestCandidates {
		return strings.Join(c, ", ")
	}
	return strings.Join(c[:maxTestCandidates], ", ") + fmt.Sprintf(", +%d", len(c)-maxTestCandidates)
}

// maxAcceptanceNames is how many acceptance filter names one check searches
// before the rest becomes one warning.
const maxAcceptanceNames = 30

// Acceptance checks acceptance filter names against the repository's test files
// and reports a warning for each name no test file holds and the brief does not
// declare new. It never returns a finding: a token may be a package name or a
// flag value. The grep runs first, so a grep error warns even for a name the
// brief declares new, and the next name is still checked.
func Acceptance(names []string, newTests map[string]bool, r Repo) []briefcheck.Line {
	if len(names) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "names: no acceptance filter names"}}
	}
	checked := names
	var more int
	if len(checked) > maxAcceptanceNames {
		more = len(checked) - maxAcceptanceNames
		checked = checked[:maxAcceptanceNames]
	}
	var out []briefcheck.Line
	for _, name := range checked {
		files, err := r.Grep(name)
		if err != nil {
			out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn,
				Text: "names: grep failed for " + name + ": " + err.Error()})
			continue
		}
		found := false
		for _, f := range files {
			if r.IsTest(f) {
				found = true
				break
			}
		}
		if found || newTests[name] {
			continue
		}
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
			"names: %s in the acceptance command is in no test file and is not declared new", name)})
	}
	if more > 0 {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
			"names: %d more names not checked", more)})
	}
	if len(out) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
			"names: %d acceptance names found", len(checked))}}
	}
	return out
}

// ScopeHolds reports whether file equals a scope entry or sits under a
// directory entry at a "/" boundary: the rule scopecheck and the flow use. An
// empty scope holds every path, as run's own guard reads it.
func ScopeHolds(scope []string, file string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		dir := path.Clean(s)
		if file == dir || strings.HasPrefix(file, dir+"/") {
			return true
		}
	}
	return false
}
