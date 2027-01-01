package gitx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// commitFiles writes files in dir, commits them with subject and returns the
// new commit's sha.
func commitFiles(t *testing.T, dir, subject string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		writeFile(t, dir, name, body)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", subject)
	return git(t, dir, "rev-parse", "HEAD")
}

// landedFixture builds a repo where main holds one squash-equivalent commit
// for the ticket branch from fork, and returns the fork, verified and landed
// shas and the commit subject.
func landedFixture(t *testing.T) (r, fork, verified, candidate, message string) {
	t.Helper()
	r = repo(t)
	fork = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "-b", "ticket", fork)
	verified = commitFiles(t, r, "ticket work", map[string]string{
		"file.txt": "task\n",
		"new.txt":  "new\n",
	})
	git(t, r, "checkout", "main")
	message = "T-1189: land task"
	candidate = commitFiles(t, r, message, map[string]string{
		"file.txt": "task\n",
		"new.txt":  "new\n",
	})
	return r, fork, verified, candidate, message
}

// realGitPath finds the real git before a test replaces PATH with a fake.
func realGitPath(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find the real git: %v", err)
	}
	return path
}

// fakeGit puts a git executable carrying script on PATH for the rest of the
// test.
func fakeGit(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// TestLandedCommit covers the read-only search for a held squash commit: it
// finds the matching commit by subject and new blob set, fails closed on every
// mismatch and malformed read, and reports absence only when no exact subject
// exists.
func TestLandedCommit(t *testing.T) {
	t.Run("finds earlier commit at head and with later commits", func(t *testing.T) {
		r := repo(t)
		fork := git(t, r, "rev-parse", "HEAD")
		// The base moves on another file after the fork; the content proof
		// compares the candidate's own diff, so that move still matches.
		commitFiles(t, r, "base moved", map[string]string{"base_move.txt": "moved\n"})
		git(t, r, "checkout", "-b", "ticket", fork)
		verified := commitFiles(t, r, "ticket work", map[string]string{
			"file.txt": "task\n",
			"new.txt":  "new\n",
		})
		git(t, r, "checkout", "main")
		message := "T-1189: land task"
		landed := commitFiles(t, r, message, map[string]string{
			"file.txt": "task\n",
			"new.txt":  "new\n",
		})

		got, found, err := LandedCommit(r, "main", fork, verified, message)
		if err != nil || !found || got != landed {
			t.Fatalf("LandedCommit at current head = %q, %v, %v; want %q, true, nil", got, found, err, landed)
		}
		commitFiles(t, r, "later work", map[string]string{"later.txt": "later\n"})
		got, found, err = LandedCommit(r, "main", fork, verified, message)
		if err != nil || !found || got != landed {
			t.Fatalf("LandedCommit under a later commit = %q, %v, %v; want %q, true, nil", got, found, err, landed)
		}
	})

	t.Run("whitespace difference is a mismatch", func(t *testing.T) {
		r := repo(t)
		fork := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "ticket", fork)
		verified := commitFiles(t, r, "ticket work", map[string]string{"file.txt": "a b\n"})
		git(t, r, "checkout", "main")
		const message = "T-1189: whitespace"
		candidate := commitFiles(t, r, message, map[string]string{"file.txt": "ab\n"})

		_, found, err := LandedCommit(r, "main", fork, verified, message)
		want := fmt.Sprintf("commit %s has the task's subject and its content does not match verified %s", candidate, verified)
		if err == nil || err.Error() != want {
			t.Fatalf("LandedCommit = %v, want %q", err, want)
		}
		if found {
			t.Fatal("LandedCommit reported found on a content mismatch")
		}
	})

	t.Run("two matching candidates are ambiguous", func(t *testing.T) {
		r := repo(t)
		fork := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "ticket", fork)
		verified := commitFiles(t, r, "ticket work", map[string]string{
			"file.txt": "task\n",
			"new.txt":  "new\n",
		})
		git(t, r, "checkout", "main")
		const message = "T-1189: double"
		first := commitFiles(t, r, message, map[string]string{
			"file.txt": "task\n",
			"new.txt":  "new\n",
		})
		writeFile(t, r, "file.txt", "base\n")
		if err := os.Remove(filepath.Join(r, "new.txt")); err != nil {
			t.Fatal(err)
		}
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "reset")
		second := commitFiles(t, r, message, map[string]string{
			"file.txt": "task\n",
			"new.txt":  "new\n",
		})

		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("two matching candidates = %v, found %v; want an ambiguous error", err, found)
		}
		if !strings.Contains(err.Error(), first) || !strings.Contains(err.Error(), second) {
			t.Fatalf("ambiguous error %q does not name both commits %s and %s", err, first, second)
		}
	})

	for _, mismatchNewer := range []bool{false, true} {
		name := "mismatch older than match"
		if mismatchNewer {
			name = "mismatch newer than match"
		}
		t.Run(name, func(t *testing.T) {
			r := repo(t)
			fork := git(t, r, "rev-parse", "HEAD")
			git(t, r, "checkout", "-b", "ticket", fork)
			verified := commitFiles(t, r, "ticket work", map[string]string{"file.txt": "task\n"})
			git(t, r, "checkout", "main")
			const message = "T-1189: mixed"
			reset := func() {
				writeFile(t, r, "file.txt", "base\n")
				git(t, r, "add", "-A")
				git(t, r, "commit", "-m", "reset")
			}
			var mismatch string
			if mismatchNewer {
				commitFiles(t, r, message, map[string]string{"file.txt": "task\n"})
				reset()
				mismatch = commitFiles(t, r, message, map[string]string{"file.txt": "wrong\n"})
			} else {
				mismatch = commitFiles(t, r, message, map[string]string{"file.txt": "wrong\n"})
				reset()
				commitFiles(t, r, message, map[string]string{"file.txt": "task\n"})
			}

			_, found, err := LandedCommit(r, "main", fork, verified, message)
			want := fmt.Sprintf("commit %s has the task's subject and its content does not match verified %s", mismatch, verified)
			if err == nil || err.Error() != want {
				t.Fatalf("LandedCommit = %v, want %q", err, want)
			}
			if found {
				t.Fatal("LandedCommit reported found on a mixed candidate set")
			}
		})
	}

	t.Run("no matching subject with unrelated commits", func(t *testing.T) {
		r, fork, verified, _, _ := landedFixture(t)
		commitFiles(t, r, "another unrelated", map[string]string{"another.txt": "another\n"})
		got, found, err := LandedCommit(r, "main", fork, verified, "no such subject")
		if err != nil || found || got != "" {
			t.Fatalf("LandedCommit with no matching subject = %q, %v, %v; want empty, false, nil", got, found, err)
		}
	})

	t.Run("subject on the fork itself is excluded", func(t *testing.T) {
		r := repo(t)
		const message = "T-1189: on fork"
		fork := commitFiles(t, r, message, map[string]string{"file.txt": "task\n"})
		commitFiles(t, r, "later", map[string]string{"later.txt": "later\n"})
		got, found, err := LandedCommit(r, "main", fork, fork, message)
		if err != nil || found || got != "" {
			t.Fatalf("LandedCommit finding the fork commit = %q, %v, %v; want empty, false, nil", got, found, err)
		}
	})

	t.Run("empty arguments are errors", func(t *testing.T) {
		r := repo(t)
		head := git(t, r, "rev-parse", "HEAD")
		calls := []struct {
			name                      string
			base, fork, verified, msg string
		}{
			{"base", "", head, head, "m"},
			{"fork", "main", "", head, "m"},
			{"verified", "main", head, "", "m"},
			{"message", "main", head, head, ""},
		}
		for _, call := range calls {
			_, found, err := LandedCommit(r, call.base, call.fork, call.verified, call.msg)
			if err == nil || found {
				t.Errorf("empty %s: found %v, err %v; want an error", call.name, found, err)
			}
		}
	})

	t.Run("unresolvable arguments are errors", func(t *testing.T) {
		r := repo(t)
		head := git(t, r, "rev-parse", "HEAD")
		calls := []struct {
			name                 string
			base, fork, verified string
		}{
			{"base", "no-such-base", head, head},
			{"fork", "main", "no-such-fork", head},
			{"verified", "main", head, "no-such-verified"},
		}
		for _, call := range calls {
			_, found, err := LandedCommit(r, call.base, call.fork, call.verified, "T-1189: land task")
			if err == nil || found {
				t.Errorf("unresolvable %s: found %v, err %v; want an error", call.name, found, err)
			}
		}
	})

	t.Run("malformed log output fails closed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = log ]; then
    printf 'not-a-record\n'
    exit 0
fi
exec %q "$@"
`, realGit))
		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found {
			t.Fatalf("malformed log output: found %v, err %v; want an error", found, err)
		}
	})

	t.Run("malformed diff output fails closed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = diff ]; then
    printf 'bad\000record\000'
    exit 0
fi
exec %q "$@"
`, realGit))
		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found {
			t.Fatalf("malformed diff output: found %v, err %v; want an error", found, err)
		}
	})

	t.Run("unterminated diff record fails closed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		zeroSHA := strings.Repeat("0", 40)
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = diff ]; then
    printf ':100644 100644 %s %s M\000file.txt'
    exit 0
fi
exec %q "$@"
`, zeroSHA, zeroSHA, realGit))
		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found || !strings.Contains(err.Error(), "not terminated") {
			t.Fatalf("unterminated diff output: found %v, err %v; want an unterminated record error", found, err)
		}
	})

	t.Run("stderr past total cap fails closed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		chunk := strings.Repeat("e", 60000)
		count := landedMaxTotalBytes/len(chunk) + 2
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = log ]; then
    i=0
    while [ "$i" -lt %d ]; do
        printf '%%s' %q >&2
        i=$((i+1))
    done
    exit 0
fi
exec %q "$@"
`, count, chunk, realGit))
		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found || !strings.Contains(err.Error(), "in total") {
			t.Fatalf("stderr past cap: found %v, err %v; want the total cap error", found, err)
		}
	})

	t.Run("git error fails closed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = log ]; then
    printf 'fatal: boom\n' >&2
    exit 128
fi
exec %q "$@"
`, realGit))
		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found {
			t.Fatalf("failing git log: found %v, err %v; want an error", found, err)
		}
	})
}

// TestLandedCommitTimeout proves a hung git is killed by the overridden
// package timeout and that oversized output hits the per-record and total
// caps, each as an error rather than absence.
func TestLandedCommitTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	shorten := func(t *testing.T) {
		t.Helper()
		old := landedCommitTimeout
		landedCommitTimeout = 100 * time.Millisecond
		t.Cleanup(func() { landedCommitTimeout = old })
	}

	for _, block := range []string{"rev-parse", "log", "diff"} {
		t.Run("blocked "+block, func(t *testing.T) {
			r, fork, verified, _, message := landedFixture(t)
			realGit := realGitPath(t)
			fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = %q ]; then
    exec /bin/sleep 600
fi
exec %q "$@"
`, block, realGit))
			shorten(t)

			_, found, err := LandedCommit(r, "main", fork, verified, message)
			if err == nil || found || !strings.Contains(err.Error(), "timed out") {
				t.Fatalf("blocked %s: found %v, err %v; want a timeout error", block, found, err)
			}
		})
	}

	t.Run("oversized record", func(t *testing.T) {
		r, fork, verified, _, message := landedFixture(t)
		realGit := realGitPath(t)
		chunk := strings.Repeat("a", 512)
		count := landedMaxRecordBytes/len(chunk) + 2
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
if [ "$1" = log ]; then
    i=0
    while [ "$i" -lt %d ]; do
        printf '%%s' %q
        i=$((i+1))
    done
    printf '\n'
    exit 0
fi
exec %q "$@"
`, count, chunk, realGit))

		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found || !strings.Contains(err.Error(), "record exceeds") {
			t.Fatalf("oversized record: found %v, err %v; want the per-record cap error", found, err)
		}
	})

	t.Run("many small records past total cap", func(t *testing.T) {
		r, fork, verified, candidate, message := landedFixture(t)
		realGit := realGitPath(t)
		zeroSHA := strings.Repeat("0", 40)
		fillerSubject := strings.Repeat("x", 600)
		logLineBytes := len(zeroSHA) + 1 + len(fillerSubject) + 1
		logCount := landedMaxTotalBytes*6/10/logLineBytes + 1
		header := ":100644 100644 " + zeroSHA + " " + zeroSHA + " M"
		diffRecordBytes := len(header) + 3 // header NUL path "p" NUL
		diffCount := landedMaxTotalBytes*6/10/diffRecordBytes + 1
		fakeGit(t, fmt.Sprintf(`#!/bin/sh
case "$1" in
rev-parse) exec %q "$@" ;;
log)
    i=0
    while [ "$i" -lt %d ]; do
        printf '%%s\000%%s\n' %q %q
        i=$((i+1))
    done
    printf '%%s\000%%s\n' %q %q
    exit 0
    ;;
diff)
    i=0
    while [ "$i" -lt %d ]; do
        printf '%%s\000p\000' %q
        i=$((i+1))
    done
    exit 0
    ;;
esac
exit 1
`, realGit, logCount, zeroSHA, fillerSubject, candidate, message, diffCount, header))

		_, found, err := LandedCommit(r, "main", fork, verified, message)
		if err == nil || found || !strings.Contains(err.Error(), "in total") {
			t.Fatalf("many small records: found %v, err %v; want the total cap error", found, err)
		}
	})
}
