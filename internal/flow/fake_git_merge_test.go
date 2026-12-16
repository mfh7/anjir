package flow

import "slices"

// The merge seams of fakeGit: the merge-land calls in fake_git_test.go's
// fields, and here the merge-state and adopt calls (MergeState,
// CarryMergePaths, SameFiles, AbortMerge). fakeGit's fields live in
// fake_git_test.go, which stays as it is, so the state sits in a map keyed by
// the fake.

// fakeMergeCommit is one LandMergeCommit call as the fake saw it.
type fakeMergeCommit struct {
	repo, base, message, tree, first, merged string
}

// fakeCarry is one CarryMergePaths call as the fake saw it, with copies of the
// two lists.
type fakeCarry struct {
	repo, dir, base string
	unmerged        []string
	changed         []string
}

// fakeSame is one SameFiles call as the fake saw it, with a copy of paths.
type fakeSame struct {
	repo, dir string
	paths     []string
}

// fakeMergeState holds the answers and the recorded calls of the merge calls
// of one fakeGit.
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

	// stateFn answers MergeState; nil answers three nil lists. stateRepos is
	// the repo of each call, in order.
	stateFn    func(repo string) (unmerged, changed, refused []string, err error)
	stateRepos []string
	// sameFn answers SameFiles; nil answers no differing path. sameCalls is one
	// record per call.
	sameFn    func(repo, dir string, paths []string) ([]string, error)
	sameCalls []fakeSame
	// carryErr is CarryMergePaths' error; carries is one record per call.
	carryErr error
	carries  []fakeCarry
	// abortErr is AbortMerge's error; aborts is the repo of each call; onAbort
	// runs at the start of each call, after the call is recorded, so a test can
	// read the ledger before the abort happens.
	abortErr error
	aborts   []string
	onAbort  func()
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

// MergeState records the repo and answers the fake's merge state: the stateFn
// answer when one is set, three nil lists otherwise.
func (g *fakeGit) MergeState(repo string) (unmerged, changed, refused []string, err error) {
	g.call("mergeState")
	m := g.mergeSeams()
	m.stateRepos = append(m.stateRepos, repo)
	if m.stateFn != nil {
		return m.stateFn(repo)
	}
	return nil, nil, nil, nil
}

// CarryMergePaths records the call with copies of both lists and answers
// carryErr.
func (g *fakeGit) CarryMergePaths(repo, dir, base string, unmerged, changed []string) error {
	g.call("carryMergePaths")
	m := g.mergeSeams()
	m.carries = append(m.carries, fakeCarry{
		repo: repo, dir: dir, base: base,
		unmerged: slices.Clone(unmerged), changed: slices.Clone(changed),
	})
	return m.carryErr
}

// SameFiles records the call with a copy of paths and answers sameFn, or no
// differing path.
func (g *fakeGit) SameFiles(repo, dir string, paths []string) ([]string, error) {
	g.call("sameFiles")
	m := g.mergeSeams()
	m.sameCalls = append(m.sameCalls, fakeSame{repo: repo, dir: dir, paths: slices.Clone(paths)})
	if m.sameFn != nil {
		return m.sameFn(repo, dir, paths)
	}
	return nil, nil
}

// AbortMerge records the repo, runs onAbort and answers abortErr.
func (g *fakeGit) AbortMerge(repo string) error {
	g.call("abortMerge")
	m := g.mergeSeams()
	m.aborts = append(m.aborts, repo)
	if m.onAbort != nil {
		m.onAbort()
	}
	return m.abortErr
}
