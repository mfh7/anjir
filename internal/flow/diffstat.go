package flow

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/report"
)

// recordDiffstat stores the diffstat of branch against base, with the package
// line block, before the branch lands; a git failure records nothing.
func (d Deps) recordDiffstat(id, repo, base, branch string, kinds gitx.FileKinds) error {
	stat, err := d.Git.DiffStat(repo, base, branch)
	if err != nil {
		return nil
	}
	return d.Ledger.SetDiffstat(id, stat+d.packageLines(repo, base, branch, kinds))
}

// recordResolutionDiffstat stores the changed lines of each path a merge
// resolves, then the total; it reads no whole-branch stat and adds no package
// line block. A git read failure records nothing; a ledger failure is returned.
func (d Deps) recordResolutionDiffstat(id, dir, base, merged string) error {
	lines, err := d.Git.ResolutionLinesByFile(dir, base, merged)
	if err != nil {
		return nil
	}
	return d.Ledger.SetDiffstat(id, resolutionDiffstat(lines))
}

// resolutionDiffstat renders the resolution counts sorted by path, one line per
// path and a total, so two lands of the same merge print the same text.
func resolutionDiffstat(lines map[string]int) string {
	paths := make([]string, 0, len(lines))
	total := 0
	for path, n := range lines {
		paths = append(paths, path)
		total += n
	}
	sort.Strings(paths)
	printed := make([]string, 0, len(paths)+1)
	for _, path := range paths {
		printed = append(printed, fmt.Sprintf(" %s | %d", diffstatPath(path), lines[path]))
	}
	printed = append(printed, fmt.Sprintf(" %d paths, %d lines", len(paths), total))
	return strings.Join(printed, "\n") + "\n"
}

// diffstatPath writes path as it is when quoting would only add quotes around
// the same bytes, and quoted otherwise, so a control byte stays on one line.
func diffstatPath(path string) string {
	if strconv.Quote(path) == "\""+path+"\"" {
		return path
	}
	return strconv.Quote(path)
}

// reviewDiffstat is the diffstat of the worktree's branch against base, as the
// reviewer reads it; a git failure is named in its place.
func (d Deps) reviewDiffstat(dir, base string, kinds gitx.FileKinds) string {
	stat, err := d.Git.DiffStat(dir, base, "HEAD")
	if err != nil {
		return "(unavailable: " + err.Error() + ")"
	}
	if stat == "" {
		return "(no changes)"
	}
	return stat + d.packageLines(dir, base, "HEAD", kinds)
}

// packageLines is the package line block appended to a diffstat, or one line
// naming why it is missing; a line count is a signal, never a gate.
func (d Deps) packageLines(repo, base, branch string, kinds gitx.FileKinds) string {
	pkgs, err := d.Git.PackageLines(repo, base, branch, kinds)
	if err != nil {
		return "\nPackage lines: unavailable (" + err.Error() + ")"
	}
	limit := report.DefaultPackageLineSignal
	if c, ok := kinds.(interface{ PackageLineCap() int }); ok {
		limit = c.PackageLineCap()
	}
	block := report.PackageLinesBlockAt(pkgs, limit)
	if block == "" {
		return ""
	}
	return "\n" + block
}
