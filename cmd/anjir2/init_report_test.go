package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsageMentionsClaudeHome(t *testing.T) {
	if !strings.Contains(usage, "seat.<writer seat>.claude-home") {
		t.Errorf("usage lacks seat.<writer seat>.claude-home:\n%s", usage)
	}
}

// TestInitPrintsUnsetAndWarnings runs init in a temp repository whose config is
// git-ignored and whose ledger sets only worker.harness.
func TestInitPrintsUnsetAndWarnings(t *testing.T) {
	isolateInitHome(t)
	fakeInitSeams(t, nil, false)
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".anjir2/project.toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	out := captureStdout(t, func() {
		if err := cmdInit(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"test_cmd: true\n",
		"unset: seat.code-writer.harness   anjir2 set seat.code-writer.harness <claude|pi|opencode|codex|omp>\n",
		"unset: seat.code-reviewer.model   anjir2 set seat.code-reviewer.model <model name>\n",
		"optional: seat.code-writer.claude-home   anjir2 set seat.code-writer.claude-home <absolute path of the Claude profile the claude writers use>\n",
		"warning: .anjir2/project.toml is ignored by git: a fresh worktree will not have it; track it (git add -f .anjir2/project.toml) or the test_cmd and the other keys are lost in the worktrees\n",
		"note: test_cmd runs in a fresh worktree of the base branch: it must work from a clean checkout (install dependencies in the command itself if needed)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// A .gitignore of the user's keeps the warning; the note is for the
	// exclude line init writes itself.
	if strings.Contains(out, "note: .anjir2/project.toml is untracked") {
		t.Errorf("output carries the exclude note for a config a .gitignore ignores:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Errorf("init created a ledger (stat err = %v)", err)
	}
}

// TestInitNotesTheExcludeOfUntrackedConfig: init excludes an untracked
// project.toml itself and says so with one note, not the warning for a
// .gitignore of the user's.
func TestInitNotesTheExcludeOfUntrackedConfig(t *testing.T) {
	isolateInitHome(t)
	fakeInitSeams(t, nil, false)
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	t.Chdir(repo)
	out := captureStdout(t, func() {
		if err := cmdInit(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	})
	const note = "note: .anjir2/project.toml is untracked and excluded by init; anjir2 reads it from this checkout; to share it with the repository, git add -f .anjir2/project.toml\n"
	if !strings.Contains(out, note) {
		t.Errorf("output lacks %q:\n%s", note, out)
	}
	if strings.Contains(out, "warning: .anjir2/project.toml is ignored by git") {
		t.Errorf("output carries the .gitignore warning for the exclude init wrote:\n%s", out)
	}
}

// captureStdout runs fn with os.Stdout redirected and returns what it printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		done <- b.String()
	}()
	func() {
		defer func() { os.Stdout = old; w.Close() }()
		fn()
	}()
	return <-done
}
