// Package quota checks a lane's remaining capacity through a configured command
// and picks the first lane that is at or above the configured threshold.
package quota

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Default timeout for the quota command run.
const defaultTimeout = 10 * time.Second

// Maximum stdout bytes accepted from the quota command.
const maxStdout = 64 * 1024

// Checker runs the configured quota command for a lane.
// The command prints the remaining percent on line 1 and may print `reset <RFC3339>` later.
type Checker struct {
	// Cmd is the quota command. Split into argv without a shell (whitespace
	// split, with simple double-quote support). Empty means no check.
	Cmd string
	// Threshold is the minimum percent remaining for a lane to qualify.
	Threshold int
	// Run executes argv with the given extra environment and returns stdout.
	// When nil, os/exec is used with a 10 second timeout.
	Run func(ctx context.Context, argv []string, env []string) (stdout string, err error)
}

// Reading is one quota command result: the remaining percent, plus the time
// the lane's limiting window is back when the command reports it.
type Reading struct {
	Percent  int
	Reset    time.Time
	HasReset bool
}

// resetPrefix marks the optional output line that carries the reset time.
const resetPrefix = "reset "

// Read runs the quota command and parses the percent plus an optional reset line.
// checked is false when Cmd is empty; a malformed reset line is an error.
func (c Checker) Read(ctx context.Context, lane config.Lane) (Reading, bool, error) {
	stdout, argv0, checked, err := c.runCmd(ctx, lane)
	if !checked || err != nil {
		return Reading{}, checked, err
	}
	r, err := parseReading(stdout)
	if err != nil {
		return Reading{}, true, fmt.Errorf("quota: %s: %w", argv0, err)
	}
	return r, true, nil
}

// Percent runs the quota command for the lane and parses the remaining percent.
// It returns (percent, checked, err): checked is false when Cmd is empty
// (no check configured). It ignores any reset line and never fails on one.
func (c Checker) Percent(ctx context.Context, lane config.Lane) (int, bool, error) {
	stdout, argv0, checked, err := c.runCmd(ctx, lane)
	if !checked || err != nil {
		return 0, checked, err
	}
	pct, err := parsePercent(stdout)
	if err != nil {
		return 0, true, fmt.Errorf("quota: %s: %w", argv0, err)
	}
	return pct, true, nil
}

// runCmd executes the quota command and returns its stdout and argv[0].
// checked is false when Cmd is empty (no check configured).
func (c Checker) runCmd(ctx context.Context, lane config.Lane) (stdout, argv0 string, checked bool, err error) {
	if strings.TrimSpace(c.Cmd) == "" {
		return "", "", false, nil
	}
	argv, err := SplitArgv(c.Cmd)
	if err != nil {
		return "", "", true, fmt.Errorf("quota: split %q: %w", c.Cmd, err)
	}
	env := []string{
		"ANJIR_LANE_HARNESS=" + lane.Harness,
		"ANJIR_LANE_MODEL=" + lane.Model,
		"ANJIR_LANE_EFFORT=" + lane.Effort,
	}
	run := c.Run
	if run == nil {
		run = runExec
	}
	stdout, err = run(ctx, argv, env)
	if err != nil {
		return "", argv[0], true, fmt.Errorf("quota: %s: %w", argv[0], err)
	}
	return stdout, argv[0], true, nil
}

// Pick returns the first lane whose remaining quota is at or above Threshold,
// plus a skip reason for every lane it passed over. When no lane qualifies it
// returns an error listing the skip reasons. With an empty Cmd every lane is
// assumed fine and the first lane is returned.
func (c Checker) Pick(ctx context.Context, lanes []config.Lane) (config.Lane, []string, error) {
	if strings.TrimSpace(c.Cmd) == "" {
		if len(lanes) == 0 {
			return config.Lane{}, nil, errors.New("quota: no lanes")
		}
		return lanes[0], nil, nil
	}
	skipped := make([]string, 0, len(lanes))
	for _, lane := range lanes {
		pct, checked, err := c.Percent(ctx, lane)
		if err != nil {
			return config.Lane{}, nil, err
		}
		if !checked || pct >= c.Threshold {
			return lane, skipped, nil
		}
		skipped = append(skipped, skipReason(lane, pct, c.Threshold))
	}
	return config.Lane{}, skipped, fmt.Errorf("quota: no lane at or above %d percent: %s", c.Threshold, strings.Join(skipped, "; "))
}

// skipReason explains why a lane was skipped.
func skipReason(lane config.Lane, pct, threshold int) string {
	return fmt.Sprintf("%s/%s: %d percent under %d", lane.Harness, lane.Model, pct, threshold)
}

// parseReading parses the percent line and the first later `reset <RFC3339>` line.
// Other lines are ignored; a malformed reset line is an error.
func parseReading(stdout string) (Reading, error) {
	pct, err := parsePercent(stdout)
	if err != nil {
		return Reading{}, err
	}
	r := Reading{Percent: pct}
	scanner := bufio.NewScanner(strings.NewReader(stdout))
	scanner.Buffer(make([]byte, maxStdout), maxStdout)
	scanner.Scan()
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, resetPrefix) {
			continue
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(strings.TrimPrefix(line, resetPrefix)))
		if err != nil {
			return Reading{}, fmt.Errorf("bad reset line %q", line)
		}
		r.Reset = t
		r.HasReset = true
		break
	}
	return r, nil
}

// parsePercent reads the first line of stdout and parses a leading integer
// 0-100; anything after the integer on the line (such as a percent sign) is
// ignored. Leading text is rejected.
func parsePercent(stdout string) (int, error) {
	scanner := bufio.NewScanner(strings.NewReader(stdout))
	scanner.Buffer(make([]byte, maxStdout), maxStdout)
	if !scanner.Scan() {
		return 0, errors.New("empty output")
	}
	line := scanner.Text()
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	if j == i {
		return 0, fmt.Errorf("output does not start with an integer: %q", line)
	}
	pct, err := strconv.Atoi(line[i:j])
	if err != nil {
		return 0, fmt.Errorf("output does not start with an integer: %q", line)
	}
	if pct < 0 || pct > 100 {
		return 0, fmt.Errorf("percent out of range 0-100: %d", pct)
	}
	return pct, nil
}

// runExec executes argv without a shell, with a 10 second timeout, capped
// stdout and the extra environment appended to the parent environment.
func runExec(ctx context.Context, argv []string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(cmd.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{buf: &out, limit: maxStdout}
	cmd.Stderr = nil
	// A command that exits but leaves a background child holding stdout would
	// make Wait block until that child closes the pipe. WaitDelay bounds that
	// wait; the output read so far is still valid when the command succeeded.
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", err
	}
	return out.String(), nil
}

// waitDelay is how long runExec waits for stdout to close after the command
// exited or was cancelled. Grandchildren are not killed, only no longer waited
// for. It is a variable so tests can shorten it.
var waitDelay = 2 * time.Second

// limitedWriter stops accepting bytes after limit bytes.
type limitedWriter struct {
	buf   *bytes.Buffer
	limit int
	full  bool
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.full {
		return len(p), nil // discard the rest
	}
	space := w.limit - w.buf.Len()
	if len(p) > space {
		w.buf.Write(p[:space])
		w.full = true
		return len(p), nil
	}
	w.buf.Write(p)
	return len(p), nil
}

// SplitArgv splits a command string into argv without a shell: whitespace
// separated, with simple double-quote support (quotes group tokens and may
// contain spaces; escaped quotes are not supported).
func SplitArgv(s string) ([]string, error) {
	var argv []string
	var cur strings.Builder
	inToken, inQuote := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			inToken = true
		case !inQuote && (r == ' ' || r == '\t'):
			if inToken {
				argv = append(argv, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if inQuote {
		return nil, errors.New("unterminated double quote")
	}
	if inToken {
		argv = append(argv, cur.String())
	}
	if len(argv) == 0 {
		return nil, errors.New("empty command")
	}
	return argv, nil
}
