package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/flagcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/runcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/textcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/unlisted"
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
// briefcheck package reads the brief's text: the five contract sections, the
// prose count and the one anjir2 run line. When that line's flags parsed, the
// checks that read the repository run here, in the report's order: every flag
// value named elsewhere
// in the brief, run's own scope findings and warnings, the required tests
// against the project's test files, the acceptance filter names against the
// test files (warnings only), the quoted texts of the Pins sections
// against the test files, the acceptance diff form against the base branch, and
// the quoted go test commands against the packages that declare their tests,
// the size estimate and the scope's package sizes, the uses of the names the
// diff block declares in files neither the diff nor the brief names
// (briefUnlisted, warnings only), and last the brief's diff block, applied to
// the base branch and tested with the project's test_cmd (briefApply).
// A line that leaves no flags parsed skips the scope, tests, names, pins and
// acceptance checks with one skip line each, reads nothing of the repository
// and applies no diff block.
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
			briefcheck.Line{Tag: briefcheck.TagSkip, Text: "names: no launch flags"},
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
	newTests := briefcheck.NewTests(text)
	rep.Lines = append(rep.Lines, briefTests(repo, l, newTests, p)...)
	rep.Lines = append(rep.Lines, briefAcceptance(repo, text, l, newTests, p)...)
	rep.Lines = append(rep.Lines, textcheck.Pins(text, l, briefPinRepo(repo, p))...)
	rep.Lines = append(rep.Lines, briefDiffForm(repo, text, l, p)...)
	rep.Lines = append(rep.Lines, runcheck.Runs(text, l, runcheck.Repo{
		GrepFixed: func(text string) ([]string, error) { return gitx.GrepFixed(repo, text, p) },
		IsTest:    p.IsTest,
	})...)
	rep.Lines = append(rep.Lines, briefcheck.SizeLine(text, p.TicketLineCap()))
	rep.Lines = append(rep.Lines, briefPackages(repo, l.Scope, p)...)
	rep.Lines = append(rep.Lines, briefUnlisted(repo, text, p)...)
	rep.Lines = append(rep.Lines, briefApply(repo, text, p)...)
	return rep, nil
}

// briefScope runs run's own scope checks on the launch line's flags: the
// findings and warnings CheckScope makes, then the identifier warnings run
// prints when it starts. With no --scope there are no paths to guard, so the
// scope line is a skip, which the launch line already warns about; run's seat
// refusals still apply and follow it.
func briefScope(repo string, text []byte, l BriefLaunch, p config.Project) ([]briefcheck.Line, error) {
	if len(l.Scope) == 0 {
		out := []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "scope: no --scope"}}
		for _, e := range briefSeatScope(l, p) {
			out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: e})
		}
		return out, nil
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
	for _, e := range briefSeatScope(l, p) {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: e})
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

// briefUnlisted warns about tracked files that use a name a source file of the
// diff block declares and that neither the diff nor the brief names (D-1786);
// test files give no names, and a brief with no diff block gives no lines.
func briefUnlisted(repo string, text []byte, p config.Project) []briefcheck.Line {
	diff, ok := briefcheck.DiffBlock(text)
	if !ok {
		return nil
	}
	return unlisted.Lines(diff, string(text), p.IsSourceNotTest, func(name string) ([]string, error) {
		return gitx.Grep(repo, name, p)
	})
}

// briefSeatScope returns run's seat refusals of the launch line
// (resolveRequest: pickWriterSeat, then checkScopeReserved), one per line.
func briefSeatScope(l BriefLaunch, p config.Project) []string {
	writer, _, err := pickWriterSeat(p, flow.Request{Seat: l.Seat, Scope: l.Scope, Tier: l.Tier, TierForced: l.TierForced})
	if err == nil {
		err = checkScopeReserved(l.Scope, writer.Name, reservedPaths(p, writer.Name))
	}
	if err == nil {
		return nil
	}
	return strings.Split(err.Error(), "\n")
}

// The bounds of the package warning: how many scope directories one check
// counts, and how many warnings it prints before one summary line.
const (
	maxPackageDirs  = 64
	maxPackageWarns = 20
)

// briefPackages warns about each directory the launch line's scope names that
// already holds more source lines at HEAD than the package limit. It is a
// signal, not a gate (D-1031 P7 a): the count comes from the committed tree
// through the same git grep the diffstat's package lines use, so no file is
// opened on disk, a FIFO or a symlink is just a blob, and a git failure is one
// warning line and never a finding.
func briefPackages(repo string, scope []string, p config.Project) []briefcheck.Line {
	limit := p.PackageLineCap()
	if limit == 0 {
		return nil
	}
	dirs := briefScopeDirs(repo, scope)
	if len(dirs) == 0 {
		return nil
	}
	counts, err := gitx.PackageLinesAt(repo, "HEAD", dirs, p)
	if err != nil {
		return []briefcheck.Line{{Tag: briefcheck.TagWarn, Text: "size: package lines unavailable: " + err.Error()}}
	}
	type packageOver struct {
		dir   string
		lines int
	}
	var over []packageOver
	for _, dir := range dirs {
		lines := 0
		for name, count := range counts {
			if path.Dir(name) != dir || p.SizeExcluded(name) {
				continue
			}
			lines += count
		}
		if lines > limit {
			over = append(over, packageOver{dir: dir, lines: lines})
		}
	}
	var out []briefcheck.Line
	for i, o := range over {
		if i == maxPackageWarns {
			out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
				"size: ... and %d more packages over the limit", len(over)-maxPackageWarns)})
			break
		}
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
			"size: package %s holds %d source lines, over the package limit %d (a signal, not a gate)",
			o.dir, o.lines, limit)})
	}
	return out
}

// briefScopeDirs is one directory per scope entry: an entry with a trailing
// "/", or one that is a directory, is that directory, and any other entry is
// its parent. They are deduplicated, sorted and cut at maxPackageDirs.
func briefScopeDirs(repo string, scope []string) []string {
	seen := make(map[string]bool)
	var dirs []string
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}
	for _, entry := range scope {
		entry = strings.TrimSpace(entry)
		switch {
		case entry == "":
		case strings.HasSuffix(entry, "/"):
			add(strings.TrimSuffix(entry, "/"))
		case isRepoDir(repo, entry):
			add(entry)
		default:
			add(path.Dir(entry))
		}
	}
	sort.Strings(dirs)
	if len(dirs) > maxPackageDirs {
		dirs = dirs[:maxPackageDirs]
	}
	return dirs
}

// isRepoDir reports whether rel is a directory of the checkout. It is the only
// read of the working tree the package warning makes.
func isRepoDir(repo, rel string) bool {
	info, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel)))
	return err == nil && info.IsDir()
}

// briefTests checks the required tests: the project's [required_tests] section,
// then each name against the repository's test files.
func briefTests(repo string, l BriefLaunch, newTests map[string]bool, p config.Project) []briefcheck.Line {
	if len(l.RequiredTests) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "tests: no --require-tests"}}
	}
	var out []briefcheck.Line
	if err := flow.CheckRequiredTestsSection(p, l.RequiredTests); err != nil {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: err.Error()})
	}
	return append(out, flagcheck.Tests(l, newTests, briefFlagRepo(repo, p))...)
}

// briefAcceptance checks the filter names of the Acceptance section against the
// repository's test files, warnings only.
func briefAcceptance(repo string, text []byte, l BriefLaunch, newTests map[string]bool, p config.Project) []briefcheck.Line {
	return flagcheck.Acceptance(briefcheck.AcceptanceNames(text, l.RequiredTests), newTests, briefFlagRepo(repo, p))
}

// briefFlagRepo is the repository the flag checks read: the word search over
// the project's file kinds, the test-file rule and the directory rule.
func briefFlagRepo(repo string, p config.Project) flagcheck.Repo {
	return flagcheck.Repo{
		Grep:   func(name string) ([]string, error) { return gitx.Grep(repo, name, p) },
		IsTest: p.IsTest,
		IsDir: func(rel string) bool {
			info, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel)))
			return err == nil && info.IsDir()
		},
	}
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
	branch, err := briefBase(repo, p)
	if err != nil {
		return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "acceptance: no base branch: " + err.Error()}}
	}
	return textcheck.DiffForm(text, l.Line, branch)
}

// briefBase is the branch a brief is checked against: the project's
// base_branch, else the branch the checkout has now.
func briefBase(repo string, p config.Project) (string, error) {
	if p.BaseBranch != "" {
		return p.BaseBranch, nil
	}
	return gitx.CurrentBranch(repo)
}

// BriefOverSize is the report of a brief over BriefMaxBytes: the file is not
// read whole, so it has no sha256 and the check stops with one finding.
func BriefOverSize(path string) BriefReport {
	return briefcheck.OverSize(path)
}
