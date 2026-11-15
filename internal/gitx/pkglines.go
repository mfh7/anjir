package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
)

// PackageLines is one Go package a change touched: the non-test .go line count
// before the change and after it, and the same count for each of its files.
type PackageLines struct {
	Dir    string
	Before int
	After  int
	Files  []FileLines
}

// FileLines is one non-test .go file of a touched package at both revisions.
type FileLines struct {
	Path   string
	Before int
	After  int
}

// PackageLineCounts counts the non-test .go lines of every package that
// differs between base and branch, Before at their merge base and After at branch.
func PackageLineCounts(repo, base, branch string) ([]PackageLines, error) {
	dirs, err := touchedDirs(repo, base, branch)
	if err != nil || len(dirs) == 0 {
		return nil, err
	}
	point, err := mergeBase(repo, base, branch)
	if err != nil {
		return nil, err
	}
	before, err := grepCounts(repo, point, dirs)
	if err != nil {
		return nil, err
	}
	after, err := grepCounts(repo, branch, dirs)
	if err != nil {
		return nil, err
	}
	pkgs := make([]PackageLines, 0, len(dirs))
	for _, dir := range dirs {
		seen := make(map[string]bool)
		for name := range before {
			seen[name] = true
		}
		for name := range after {
			seen[name] = true
		}
		names := make([]string, 0, len(seen))
		for name := range seen {
			if path.Dir(name) == dir {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		p := PackageLines{Dir: dir}
		for _, name := range names {
			p.Before += before[name]
			p.After += after[name]
			p.Files = append(p.Files, FileLines{Path: name, Before: before[name], After: after[name]})
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

// mergeBase is the commit both sides of the diff start from.
func mergeBase(repo, base, branch string) (string, error) {
	cmd := exec.Command("git", "merge-base", base, branch)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git merge-base %s %s: %w", base, branch, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// touchedDirs lists the package directories of the changed .go files, sorted;
// a test-only change and a deleted file's directory both count.
func touchedDirs(repo, base, branch string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--no-renames", "-z", base+"..."+branch)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only %s...%s: %w", base, branch, err)
	}
	seen := make(map[string]bool)
	var dirs []string
	for name := range strings.SplitSeq(string(out), "\x00") {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		dir := path.Dir(name)
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

// grepCounts counts the non-test .go lines of dirs at rev in one git grep
// call; a missing file or directory counts 0, so exit code 1 is not an error.
func grepCounts(repo, rev string, dirs []string) (map[string]int, error) {
	args := []string{"grep", "-c", "-z", "", rev, "--"}
	for _, dir := range dirs {
		args = append(args,
			":(glob)"+path.Join(dir, "*.go"),
			":(exclude,glob)"+path.Join(dir, "*_test.go"),
		)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return nil, fmt.Errorf("git grep -c %s: %w", rev, err)
		}
	}
	// -z prints "<rev>:<path>\0<count>\n" with the path verbatim, so a
	// quoted or non-ASCII name is not lost.
	counts := make(map[string]int)
	prefix := rev + ":"
	data := out
	for len(data) > 0 {
		i := bytes.IndexByte(data, 0)
		if i < 0 {
			break
		}
		head := string(data[:i])
		data = data[i+1:]
		j := bytes.IndexByte(data, '\n')
		if j < 0 {
			j = len(data)
		}
		countText := string(data[:j])
		if j < len(data) {
			data = data[j+1:]
		} else {
			data = nil
		}
		name, ok := strings.CutPrefix(head, prefix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(countText)
		if err != nil {
			continue
		}
		counts[name] = n
	}
	return counts, nil
}
