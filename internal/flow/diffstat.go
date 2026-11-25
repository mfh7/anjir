package flow

import (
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
