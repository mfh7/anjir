package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
// output does not block the wait, and kills the child afterwards.
func TestGoalEvidenceBackgroundChild(t *testing.T) {
	stdout, failure, err := runGoalEvidence(context.Background(), t.TempDir(),
		"sleep 60 & echo $! ; echo 7", 10*time.Second)
	first := strings.Split(strings.TrimSpace(stdout), "\n")[0]
	if pid, perr := strconv.Atoi(strings.TrimSpace(first)); perr == nil && pid > 0 {
		defer func() {
			if p, ferr := os.FindProcess(pid); ferr == nil {
				_ = p.Kill()
			}
		}()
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
	pidFile := filepath.Join(t.TempDir(), "pid")
	command := fmt.Sprintf("sleep 60 & echo $! > '%s'; wait", pidFile)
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
	pid := waitPID(t, pidFile)
	waitGone(t, New(Opts{}), pid, 10*time.Second)
}

// TestGoalEvidenceCanceled checks a context canceled during the run and one
// canceled before the call.
func TestGoalEvidenceCanceled(t *testing.T) {
	t.Run("during the run", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "pid")
		repo := t.TempDir()
		command := fmt.Sprintf("sleep 60 & echo $! > '%s'; wait", pidFile)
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
		pid := waitPID(t, pidFile)
		cancel()
		res := <-done
		if res.stdout != "" || res.failure != "" {
			t.Errorf("stdout, failure = %q, %q; want both empty", res.stdout, res.failure)
		}
		if !errors.Is(res.err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", res.err)
		}
		waitGone(t, New(Opts{}), pid, 10*time.Second)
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

// waitGone polls gateAlive for up to limit until pid is gone.
func waitGone(t *testing.T, a *App, pid int, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if !a.gateAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a.gateAlive(pid) {
		t.Errorf("pid %d is still alive after %s", pid, limit)
	}
}
