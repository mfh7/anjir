package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNoMergeFound is returned when no merge commit in base..HEAD has merged as
// its second parent.
var ErrNoMergeFound = errors.New("no merge found")

// mergeCommitOf returns the sha of the merge commit in base..HEAD whose second
// parent is merged. rev-list prints one line per merge, newest first, with the
// fields "merge P1 P2"; the first line whose P2 is merged is the ticket's
// merge. A merge that already sits on the base is not in base..HEAD and is
// never read. No such line is ErrNoMergeFound, never a fall back to a
// whole-branch read.
func mergeCommitOf(dir, base, merged string) (string, error) {
	out, err := runMerge(dir, "rev-list", "--merges", "--parents", base+"..HEAD")
	if err != nil {
		return "", err
	}
	if merge := secondParentMerge(out, merged); merge != "" {
		return merge, nil
	}
	return "", fmt.Errorf("gitx: no merge of %s found in %s..HEAD: %w", merged, base, ErrNoMergeFound)
}

// secondParentMerge returns the first merge sha in rev-list --parents output
// whose second parent is merged, and "" when there is none.
func secondParentMerge(out, merged string) string {
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[2] == merged {
			return fields[0]
		}
	}
	return ""
}

// HasMerge reports whether base..HEAD holds a merge commit whose second parent
// is merged. An ordinary branch has none; a git failure is an error, not a
// false answer.
func HasMerge(dir, base, merged string) (bool, error) {
	if err := checkObjectID("has merge base", base); err != nil {
		return false, err
	}
	if err := checkObjectID("has merge merged", merged); err != nil {
		return false, err
	}
	out, err := runMerge(dir, "rev-list", "--merges", "--parents", base+"..HEAD")
	if err != nil {
		return false, err
	}
	return secondParentMerge(out, merged) != "", nil
}

// ResolutionPaths lists the paths a merge ticket resolves: the paths of the
// merge's combined diff (git diff-tree --cc, which keeps the conflicted paths
// and drops a path resolved to exactly one parent's content and every
// one-side-only path) plus every path changed in merge..HEAD, so a fix commit
// after the merge still counts. base and merged are full hex object ids.
func ResolutionPaths(dir, base, merged string) ([]string, error) {
	_, paths, err := resolutionPathList(dir, base, merged)
	return paths, err
}

// resolutionPathList is ResolutionPaths plus the sha of the merge it found, so
// ResolutionLinesByFile needs one rev-list read, not two.
func resolutionPathList(dir, base, merged string) (string, []string, error) {
	if err := checkObjectID("resolution base", base); err != nil {
		return "", nil, err
	}
	if err := checkObjectID("resolution merged", merged); err != nil {
		return "", nil, err
	}
	merge, err := mergeCommitOf(dir, base, merged)
	if err != nil {
		return "", nil, err
	}
	combined, err := runMerge(dir, "diff-tree", "--cc", "--name-only", "-z", merge)
	if err != nil {
		return "", nil, err
	}
	after, err := runMerge(dir, "diff", "--name-only", "-z", merge+"..HEAD")
	if err != nil {
		return "", nil, err
	}
	seen := make(map[string]bool)
	var paths []string
	// diff-tree prints the merge commit itself as the first NUL field, then the
	// NUL-terminated paths.
	for i, path := range strings.Split(combined, "\x00") {
		if i == 0 || path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	for path := range strings.SplitSeq(after, "\x00") {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return merge, paths, nil
}

// ResolutionLinesByFile counts the changed lines of each path of the
// resolution set, from git diff --numstat against the merge's first parent,
// parsed by parseNumstatZ so the rules match ChangedLinesByFile: renames count
// under the new path, a binary file counts 0.
//
// The argv is fixed: git diff runs with no path arguments and the parse is
// restricted to the selected paths in Go, because this git rejects
// --pathspec-from-file for diff. Stated limit: the diff is <P1> HEAD, so a
// selected file's count also holds the upstream's non-conflict hunks in that
// file; only whole files that exist on one side only are kept out.
func ResolutionLinesByFile(dir, base, merged string) (map[string]int, error) {
	merge, paths, err := resolutionPathList(dir, base, merged)
	if err != nil {
		return nil, err
	}
	first, err := runMerge(dir, "rev-parse", merge+"^1")
	if err != nil {
		return nil, err
	}
	out, err := runMerge(dir, "diff", "--numstat", "-z", first, "HEAD")
	if err != nil {
		return nil, err
	}
	changed, err := parseNumstatZ(out)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]int, len(paths))
	for _, path := range paths {
		if lines, ok := changed[path]; ok {
			selected[path] = lines
		}
	}
	return selected, nil
}
