package app

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/flagcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/textcheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// BriefLaunch is what a brief's one `anjir2 run` line says.
type BriefLaunch = briefcheck.Launch

// BriefFlagError marks the error of a run flag that did not parse: run's parser
// reads no task then, so the launch check leaves the first whole-word cat form
// to that finding (D-755). Its text stays the flag package's own.
type BriefFlagError = briefcheck.FlagError

// BriefReport is the result of one brief check: the file's sha256 and one line
// per check.
type BriefReport = briefcheck.Report

// BriefMaxBytes is the most a brief may hold: it becomes one command-line
// argument of `anjir2 run`, and Linux limits one argument to 128 KiB.
const BriefMaxBytes = briefcheck.MaxBytes

// BriefCheck runs the mechanical checks of a brief before its launch. The
// briefcheck package reads the brief's text: the Brief questions and the one
// anjir2 run line. When that line's flags parsed, the checks that read the
// repository run here, in the report's order: every flag value named elsewhere
// in the brief, run's own scope findings and warnings, the required tests
// against the project's test files, the quoted texts of the Pins sections
// against the test files, and the acceptance diff form against the base branch.
// A line that leaves no flags parsed skips the scope, tests, pins and
// acceptance checks with one skip line each, and reads nothing of the
// repository.
//
// repo is the checkout those checks read; parse is run's own parser, so the
// launch line is read exactly as `anjir2 run` reads it. The error return is the
// project config load; every brief problem is a finding.
func BriefCheck(repo string, text []byte, parse func(args []string) (BriefLaunch, []error)) (BriefReport, error) {
	rep, l, ok := briefcheck.Check(text, parse)
	if !ok {
		rep.Lines = append(rep.Lines,
			briefcheck.Line{Tag: briefcheck.TagSkip, Text: "scope: no launch flags"},
			briefcheck.Line{Tag: briefcheck.TagSkip, Text: "tests: no launch flags"},
			briefcheck.Line{Tag: briefcheck.TagSkip, Text: "pins: no launch flags"},
			briefcheck.Line{Tag: briefcheck.TagSkip, Text: "acceptance: no launch flags"})
		return rep, nil
	}
	rep.Lines = append(rep.Lines, flagcheck.Named(text, l)...)
	p, err := config.Load(repo)
	if err != nil {
		return rep, err
	}
	scope, err := briefScope(repo, text, l, p)
	rep.Lines = append(rep.Lines, scope...)
	if err != nil {
		return rep, err
	}
	rep.Lines = append(rep.Lines, briefTests(repo, l, p)...)
	rep.Lines = append(rep.Lines, textcheck.Pins(text, l, briefPinRepo(repo, p))...)
	rep.Lines = append(rep.Lines, briefDiffForm(repo, text, l, p)...)
	return rep, nil
}

// briefScope runs run's own scope checks on the launch line's flags: the
// findings and warnings CheckScope makes, then the identifier warnings run
// prints when it starts. With no --scope there is nothing to guard, so the line
// is a skip: the launch line already warns about it.
func briefScope(repo string, text []byte, l BriefLaunch, p config.Project) ([]briefcheck.Line, error) {
	if len(l.Scope) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "scope: no --scope"}}, nil
	}
	errs, warns, err := scopecheck.Findings(repo, string(text), l.Scope, l.New)
	var out []briefcheck.Line
	for _, e := range errs {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: e})
	}
	for _, w := range warns {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: w})
	}
	if err != nil {
		return out, err
	}
	for _, w := range scopecheck.Warnings(repo, string(text), l.Scope, p) {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: w})
	}
	if len(out) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
			"scope: %d paths, %d new", len(l.Scope), len(l.New))}}, nil
	}
	return out, nil
}

// briefTests checks the required tests: the project's [required_tests] section,
// then each name against the repository's test files.
func briefTests(repo string, l BriefLaunch, p config.Project) []briefcheck.Line {
	if len(l.RequiredTests) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "tests: no --require-tests"}}
	}
	var out []briefcheck.Line
	if err := flow.CheckRequiredTestsSection(p, l.RequiredTests); err != nil {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: err.Error()})
	}
	return append(out, flagcheck.Tests(l, flagcheck.Repo{
		Grep:   func(name string) ([]string, error) { return gitx.Grep(repo, name, p) },
		IsTest: p.IsTest,
		IsDir: func(rel string) bool {
			info, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel)))
			return err == nil && info.IsDir()
		},
	})...)
}

// briefPinRepo is the repository the pins check reads: the two searches over
// the project's file kinds, and the test-file rule.
func briefPinRepo(repo string, p config.Project) textcheck.Repo {
	return textcheck.Repo{
		Grep:      func(name string) ([]string, error) { return gitx.Grep(repo, name, p) },
		GrepFixed: func(text string) ([]string, error) { return gitx.GrepFixed(repo, text, p) },
		IsTest:    p.IsTest,
	}
}

// briefDiffForm checks the brief's acceptance diff spans against the base
// branch: the project's base_branch, else the branch the checkout has now. A
// checkout with no branch is one finding, and the spans are not read.
func briefDiffForm(repo string, text []byte, l BriefLaunch, p config.Project) []briefcheck.Line {
	branch := p.BaseBranch
	if branch == "" {
		current, err := gitx.CurrentBranch(repo)
		if err != nil {
			return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "acceptance: no base branch: " + err.Error()}}
		}
		branch = current
	}
	return textcheck.DiffForm(text, l.Line, branch)
}

// BriefOverSize is the report of a brief over BriefMaxBytes: the file is not
// read whole, so it has no sha256 and the check stops with one finding.
func BriefOverSize(path string) BriefReport {
	return briefcheck.OverSize(path)
}
