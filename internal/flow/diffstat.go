package flow

// recordDiffstat stores the diffstat of branch against base in the ledger,
// before the branch lands, so the summary can show it after the branch is
// gone. A diffstat that git cannot produce records nothing and never blocks
// the landing; only a ledger write failure is returned.
func (d Deps) recordDiffstat(id, repo, base, branch string) error {
	stat, err := d.Git.DiffStat(repo, base, branch)
	if err != nil {
		return nil
	}
	return d.Ledger.SetDiffstat(id, stat)
}

// reviewDiffstat is the diffstat of the worktree's branch against base, as the
// reviewer reads it. A git failure is named in its place, so the review still
// runs on the diff itself.
func (d Deps) reviewDiffstat(dir, base string) string {
	stat, err := d.Git.DiffStat(dir, base, "HEAD")
	if err != nil {
		return "(unavailable: " + err.Error() + ")"
	}
	if stat == "" {
		return "(no changes)"
	}
	return stat
}
