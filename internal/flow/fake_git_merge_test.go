package flow

// The merge-land seams of fakeGit (HasMerge, IsAncestor, LandMergeCommit).
// fakeGit's fields live in fake_git_test.go, which this ticket leaves as it is,
// so the state sits in a map keyed by the fake.

// fakeMergeCommit is one LandMergeCommit call as the fake saw it.
type fakeMergeCommit struct {
	repo, base, message, tree, first, merged string
}

// fakeMergeState holds the answers and the recorded calls of the three
// merge-land methods of one fakeGit.
type fakeMergeState struct {
	hasMerge     bool
	hasMergeErr  error
	hasMergeFn   func(dir, base, merged string) (bool, error)
	hasMergeArgs [][3]string

	ancestor     bool
	ancestorErr  error
	ancestorFn   func(repo, commit, branch string) (bool, error)
	ancestorArgs [][3]string

	commitSHA string
	commitErr error
	commitFn  func(call fakeMergeCommit) (string, error)
	commits   []fakeMergeCommit
	// onCommit runs at the start of each LandMergeCommit, after the call is
	// recorded, so a test can read what the ledger holds at that moment.
	onCommit func()
}

// fakeMerges is the per-fake merge-land state, created on first use.
var fakeMerges = map[*fakeGit]*fakeMergeState{}

// mergeSeams returns the merge-land seams of g, creating them when absent.
func (g *fakeGit) mergeSeams() *fakeMergeState {
	m := fakeMerges[g]
	if m == nil {
		m = &fakeMergeState{commitSHA: "sha-merge-commit"}
		fakeMerges[g] = m
	}
	return m
}

// HasMerge answers the merge proof of the worktree: a merge commit in
// base..HEAD whose second parent is merged.
func (g *fakeGit) HasMerge(dir, base, merged string) (bool, error) {
	g.call("hasMerge")
	m := g.mergeSeams()
	m.hasMergeArgs = append(m.hasMergeArgs, [3]string{dir, base, merged})
	if m.hasMergeFn != nil {
		return m.hasMergeFn(dir, base, merged)
	}
	return m.hasMerge, m.hasMergeErr
}

// IsAncestor answers whether the merged commit already sits on the base.
func (g *fakeGit) IsAncestor(repo, commit, branch string) (bool, error) {
	g.call("isAncestor")
	m := g.mergeSeams()
	m.ancestorArgs = append(m.ancestorArgs, [3]string{repo, commit, branch})
	if m.ancestorFn != nil {
		return m.ancestorFn(repo, commit, branch)
	}
	return m.ancestor, m.ancestorErr
}

// LandMergeCommit records the merge commit call and answers its sha. A test that
// needs the fake's base to move sets commitFn, since the run reads that head next.
func (g *fakeGit) LandMergeCommit(repo, base, message, tree, first, merged string) (string, error) {
	g.call("landMergeCommit")
	m := g.mergeSeams()
	call := fakeMergeCommit{repo: repo, base: base, message: message, tree: tree, first: first, merged: merged}
	m.commits = append(m.commits, call)
	if m.onCommit != nil {
		m.onCommit()
	}
	if m.commitFn != nil {
		return m.commitFn(call)
	}
	return m.commitSHA, m.commitErr
}
