package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestGoalEvidenceOutput checks stdout, failure and err for the usual ends of
// the evidence command, and that the temporary directory is removed.
func TestGoalEvidenceOutput(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "answer.txt"), []byte("from the repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	tests := []struct {
		name           string
		repo           string
		command        string
		wantOut        string
		wantFailure    string
		wantFailPrefix string
		wantClamped    bool
		wantErr        bool
	}{
		{
			name:    "two lines with status 0",
			command: "printf 'one\\ntwo\\n'",
			wantOut: "one\ntwo\n",
		},
		{
			name:    "runs in the repo directory",
			command: "cat answer.txt",
			wantOut: "from the repo\n",
		},
		{
			name:        "exit 3 without stderr",
			command:     "exit 3",
			wantFailure: "the command ended with exit status 3",
		},
		{
			name:        "exit 3 with two stderr lines",
			command:     "echo first >&2; echo second >&2; exit 3",
			wantFailure: `the command ended with exit status 3; last error line: "second"`,
		},
		{
			name:        "stderr with a quote sign",
			command:     `echo 'say "boom"' >&2; exit 1`,
			wantFailure: `the command ended with exit status 1; last error line: "say \"boom\""`,
		},
		{
			name:        "stderr line of 300 characters",
			command:     "printf '%0300d\\n' 0 >&2; exit 1",
			wantClamped: true,
		},
		{
			name:           "repo directory missing",
			repo:           missing,
			command:        "echo hi",
			wantFailPrefix: "the command did not start: ",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := tc.repo
			if dir == "" {
				dir = repo
			}
			stdout, failure, err := runGoalEvidence(context.Background(), dir, tc.command, 30*time.Second)
			if stdout != tc.wantOut {
				t.Errorf("stdout = %q, want %q", stdout, tc.wantOut)
			}
			if tc.wantClamped {
				if got := len([]rune(failure)); got != 200 {
					t.Errorf("failure has %d runes, want 200: %q", got, failure)
				}
				if !strings.HasSuffix(failure, "…") {
					t.Errorf("failure = %q, want it to end with …", failure)
				}
				if !strings.HasPrefix(failure, `the command ended with exit status 1; last error line: "`) {
					t.Errorf("failure = %q, want the exit and last error line prefix", failure)
				}
			} else if tc.wantFailPrefix != "" {
				if !strings.HasPrefix(failure, tc.wantFailPrefix) {
					t.Errorf("failure = %q, want prefix %q", failure, tc.wantFailPrefix)
				}
			} else if failure != tc.wantFailure {
				t.Errorf("failure = %q, want %q", failure, tc.wantFailure)
			}
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatalf("read TMPDIR: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("TMPDIR has %d entries after the runs, want none", len(entries))
	}
}

// TestGoalEvidenceTail checks the 64 KiB tail of the stdout file and the
// failure when that piece holds no whole line.
func TestGoalEvidenceTail(t *testing.T) {
	repo := t.TempDir()
	stdout, failure, err := runGoalEvidence(context.Background(), repo,
		"yes lineoftext | head -n 6000; echo 42", 30*time.Second)
	if err != nil || failure != "" {
		t.Fatalf("runGoalEvidence = %q, %q, %v; want status 0", stdout[:min(len(stdout), 80)], failure, err)
	}
	if !strings.HasSuffix(stdout, "42\n") {
		tail := stdout
		if len(tail) > 80 {
			tail = tail[len(tail)-80:]
		}
		t.Errorf("stdout ends %q, want it to end with the line 42", tail)
	}
	if len(stdout) > 64<<10 {
		t.Errorf("stdout is %d bytes, want at most 64 KiB", len(stdout))
	}
	if !strings.HasPrefix(stdout, "lineoftext\n") {
		head := stdout
		if len(head) > 80 {
			head = head[:80]
		}
		t.Errorf("stdout begins %q, want a whole line", head)
	}

	stdout, failure, err = runGoalEvidence(context.Background(), repo,
		`awk 'BEGIN { for (i = 0; i < 70000; i++) printf "x" }'`, 30*time.Second)
	if err != nil {
		t.Fatalf("runGoalEvidence: %v", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout[:min(len(stdout), 80)])
	}
	if want := "the last 64 KiB of the output hold no whole line"; failure != want {
		t.Errorf("failure = %q, want %q", failure, want)
	}
}

// TestGoalEvidenceBackgroundChild checks that a background child holding the
// output does not block the wait. It kills the child afterwards, except on
// Windows, where $! is not a Windows process number.
func TestGoalEvidenceBackgroundChild(t *testing.T) {
	stdout, failure, err := runGoalEvidence(context.Background(), t.TempDir(),
		"sleep 60 & echo $! ; echo 7", 10*time.Second)
	if runtime.GOOS != "windows" {
		first := strings.Split(strings.TrimSpace(stdout), "\n")[0]
		if pid, perr := strconv.Atoi(strings.TrimSpace(first)); perr == nil && pid > 0 {
			defer func() {
				if p, ferr := os.FindProcess(pid); ferr == nil {
					_ = p.Kill()
				}
			}()
		}
	}
	if err != nil || failure != "" {
		t.Fatalf("runGoalEvidence = %q, %q, %v; want status 0", stdout, failure, err)
	}
	if !strings.HasSuffix(strings.TrimSpace(stdout), "7") {
		t.Errorf("stdout = %q, want it to end with 7", stdout)
	}
}

// TestGoalEvidenceTimeout checks the timeout failure and that the process tree
// is gone.
func TestGoalEvidenceTimeout(t *testing.T) {
	beat := filepath.Join(t.TempDir(), "beat")
	command := heartbeatCommand(beat) + " & wait"
	stdout, failure, err := runGoalEvidence(context.Background(), t.TempDir(), command, time.Second)
	if err != nil {
		t.Fatalf("runGoalEvidence: %v", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if want := "the command did not finish within 1s"; failure != want {
		t.Errorf("failure = %q, want %q", failure, want)
	}
	waitHeartbeat(t, beat)
	waitStill(t, beat)
}

// TestGoalEvidenceCanceled checks a context canceled during the run and one
// canceled before the call.
func TestGoalEvidenceCanceled(t *testing.T) {
	t.Run("during the run", func(t *testing.T) {
		beat := filepath.Join(t.TempDir(), "beat")
		repo := t.TempDir()
		command := heartbeatCommand(beat) + " & wait"
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		type result struct {
			stdout, failure string
			err             error
		}
		done := make(chan result, 1)
		go func() {
			stdout, failure, err := runGoalEvidence(ctx, repo, command, 15*time.Second)
			done <- result{stdout, failure, err}
		}()
		waitHeartbeat(t, beat)
		cancel()
		res := <-done
		if res.stdout != "" || res.failure != "" {
			t.Errorf("stdout, failure = %q, %q; want both empty", res.stdout, res.failure)
		}
		if !errors.Is(res.err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", res.err)
		}
		waitStill(t, beat)
	})
	t.Run("before the call", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "marker")
		repo := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		command := fmt.Sprintf("echo made > '%s'", marker)
		stdout, failure, err := runGoalEvidence(ctx, repo, command, 10*time.Second)
		if stdout != "" || failure != "" {
			t.Errorf("stdout, failure = %q, %q; want both empty", stdout, failure)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Errorf("the command created %s though the context was canceled", marker)
		}
	})
}

// heartbeatCommand returns a shell command that appends one line to path about
// every 0.1 s and ends by itself after about 60 s, without a process number.
func heartbeatCommand(path string) string {
	return fmt.Sprintf("(n=0; while [ \"$n\" -lt 600 ]; do echo tick >> '%s'; sleep 0.1; n=$((n+1)); done)", path)
}

// waitHeartbeat waits up to five seconds for path to hold the first line
// written by the background child.
func waitHeartbeat(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the background child wrote no line to %s", path)
}

// waitStill waits up to ten seconds for every file in paths to stop growing
// for one second, which shows the background children have gone.
func waitStill(t *testing.T, paths ...string) {
	t.Helper()
	type progress struct {
		size  int64
		since time.Time
	}
	seen := make(map[string]progress, len(paths))
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		allStill := true
		for _, path := range paths {
			var size int64
			if info, err := os.Stat(path); err == nil {
				size = info.Size()
			}
			p, ok := seen[path]
			if !ok || p.size != size {
				seen[path] = progress{size: size, since: time.Now()}
				allStill = false
				continue
			}
			if time.Since(p.since) < time.Second {
				allStill = false
			}
		}
		if allStill {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("the background children are still writing after 10s: %v", paths)
}
