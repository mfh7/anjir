package gitx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// numstatTimeout bounds one ChangedLinesByFile read: a fixed internal safety
// bound like syncTimeout, not a size limit and not a [size] setting. A git
// that hangs past it is an error, which the flow turns into an outside stop.
var numstatTimeout = 2 * time.Minute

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

// ChangedLinesByFile counts the changed lines of each file between base and
// the HEAD of dir, read from the same git diff --numstat that ChangedLines
// reads, so the counts sum to its total. The diff is taken in its
// NUL-separated form (-z) with rename detection on, as ChangedLines leaves it:
// a renamed file counts under its new path and a binary file counts 0.
func ChangedLinesByFile(dir, base string) (map[string]int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), numstatTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--numstat", "-z", base+"...HEAD")
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("git diff --numstat -z %s...HEAD: timed out after %s", base, numstatTimeout)
		}
		return nil, fmt.Errorf("git diff --numstat -z %s...HEAD: %w", base, err)
	}
	return parseNumstatZ(string(out))
}

// parseNumstatZ reads the output of git diff --numstat -z: one NUL-terminated
// field per record, and three fields for a rename, whose path field is empty
// and is followed by the old and the new path. A binary record, both counts
// "-", counts 0 and is kept, so its file still counts as changed. A record
// without two counts is skipped, as ChangedLines skips it. Paths are kept raw:
// -z turns off git's quoting.
func parseNumstatZ(out string) (map[string]int, error) {
	files := make(map[string]int)
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		addedS, rest, found := strings.Cut(fields[i], "\t")
		if !found {
			continue
		}
		deletedS, path, found := strings.Cut(rest, "\t")
		if !found {
			continue
		}
		lines := 0
		if addedS != "-" || deletedS != "-" {
			a, d, ok := numstatCounts(fields[i])
			if !ok {
				continue
			}
			lines = a + d
		}
		if path == "" {
			if i+2 >= len(fields) || fields[i+1] == "" || fields[i+2] == "" {
				return nil, errors.New("git diff --numstat -z: truncated rename record")
			}
			path = fields[i+2]
			i += 2
		}
		files[path] += lines
	}
	return files, nil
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
