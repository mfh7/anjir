package gitx

import (
	"bufio"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ChangedLines counts the changed lines between base and the HEAD of dir,
// from git diff --numstat: added plus deleted per file. A binary file (its
// counts print as "-") counts 0. The output is summed while it streams, and
// git's exit status is checked, so a partial run is never a count.
func ChangedLines(dir, base string) (int, error) {
	cmd := exec.Command("git", "diff", "--numstat", base+"...HEAD")
	cmd.Dir = dir
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, fmt.Errorf("git diff --numstat %s...HEAD: %w", base, err)
	}
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("git diff --numstat %s...HEAD: %w", base, err)
	}
	total := 0
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if added, deleted, ok := numstatCounts(sc.Text()); ok {
			total += added + deleted
		}
	}
	if err := sc.Err(); err != nil {
		_ = cmd.Wait()
		return 0, fmt.Errorf("git diff --numstat %s...HEAD: %w", base, err)
	}
	if err := cmd.Wait(); err != nil {
		return 0, fmt.Errorf("git diff --numstat %s...HEAD: %w", base, err)
	}
	return total, nil
}

// numstatCounts reads the added and deleted counts of one numstat line; a
// binary row or a line without two tab-separated counts is not counted.
func numstatCounts(line string) (added, deleted int, ok bool) {
	addedS, rest, found := strings.Cut(line, "\t")
	if !found {
		return 0, 0, false
	}
	deletedS, _, found := strings.Cut(rest, "\t")
	if !found {
		return 0, 0, false
	}
	a, aerr := strconv.Atoi(addedS)
	d, derr := strconv.Atoi(deletedS)
	if aerr != nil || derr != nil {
		return 0, 0, false
	}
	return a, d, true
}
