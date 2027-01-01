package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

const (
	goalEvidenceTailBytes = 64 << 10
	goalEvidenceErrBytes  = 4 << 10
	goalEvidenceMaxRunes  = 200
)

// runGoalEvidence runs the goal's evidence command in repo under timeout. It
// writes stdout and stderr to files of a temporary directory of their own, so
// a background child that holds a pipe cannot block the wait. failure is the
// detail of an error check; err means there is nothing to store.
func runGoalEvidence(ctx context.Context, repo, command string, timeout time.Duration) (stdout, failure string, err error) {
	dir, err := os.MkdirTemp("", "anjir2-goal-evidence-")
	if err != nil {
		return "", "", fmt.Errorf("goal check: %w", err)
	}
	defer os.RemoveAll(dir)
	outPath := filepath.Join(dir, "stdout")
	errPath := filepath.Join(dir, "stderr")
	outFile, err := os.Create(outPath)
	if err != nil {
		return "", "", fmt.Errorf("goal check: %w", err)
	}
	defer outFile.Close()
	errFile, err := os.Create(errPath)
	if err != nil {
		return "", "", fmt.Errorf("goal check: %w", err)
	}
	defer errFile.Close()

	var p config.Project
	if loaded, _, loadErr := config.LoadForRead(repo); loadErr == nil {
		p = loaded
	}
	cmd := gitx.ShellCommand(context.Background(), command)
	cmd.Dir = repo
	cmd.Stdout = outFile
	cmd.Stderr = errFile
	cmd.SysProcAttr = gateProcAttr()
	cmd.Env = p.Environ(os.Environ())
	timedOut, runErr := runTreeCtx(ctx, cmd, timeout)
	_ = outFile.Close()
	_ = errFile.Close()
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return "", "", runErr
	}
	if timedOut {
		return "", clampFailure(fmt.Sprintf("the command did not finish within %s", timeout)), nil
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return "", clampFailure(fmt.Sprintf("the command did not start: %v", runErr)), nil
		}
		failure = fmt.Sprintf("the command ended with %v", runErr)
		line, err := lastStderrLine(errPath)
		if err != nil {
			return "", "", fmt.Errorf("goal check: %w", err)
		}
		if line != "" {
			failure += fmt.Sprintf("; last error line: %q", line)
		}
		return "", clampFailure(failure), nil
	}
	tail, failure, err := stdoutTail(outPath)
	if err != nil {
		return "", "", fmt.Errorf("goal check: %w", err)
	}
	return tail, clampFailure(failure), nil
}

// stdoutTail returns the last 64 KiB of the stdout file. When the file is
// longer, the partial first line of that piece is dropped; a piece with no
// whole line left makes a failure.
func stdoutTail(path string) (tail, failure string, err error) {
	data, cut, err := readTail(path, goalEvidenceTailBytes)
	if err != nil {
		return "", "", err
	}
	if !cut {
		return string(data), "", nil
	}
	i := bytes.IndexByte(data, '\n')
	if i < 0 || i+1 >= len(data) {
		return "", "the last 64 KiB of the output hold no whole line", nil
	}
	return string(data[i+1:]), "", nil
}

// lastStderrLine returns the last non-blank line of the last 4 KiB of path.
func lastStderrLine(path string) (string, error) {
	data, _, err := readTail(path, goalEvidenceErrBytes)
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(data), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) != "" {
			return line, nil
		}
	}
	return "", nil
}

// readTail returns the last limit bytes of path. cut is true when the file is
// longer than limit, so the first byte of the result may be mid-line.
func readTail(path string, limit int64) (data []byte, cut bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	size := info.Size()
	if size > limit {
		if _, err := f.Seek(size-limit, io.SeekStart); err != nil {
			return nil, false, err
		}
		cut = true
	}
	data, err = io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, false, err
	}
	return data, cut, nil
}

// clampFailure makes s one line of at most 200 runes.
func clampFailure(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	runes := []rune(s)
	if len(runes) <= goalEvidenceMaxRunes {
		return s
	}
	return string(runes[:goalEvidenceMaxRunes-1]) + "…"
}
