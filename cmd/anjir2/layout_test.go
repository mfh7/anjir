package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const oldLayoutPrefix = "anjir2: this repository still uses .anjir/ (anjir2 now uses .anjir2/): run 'mkdir -p .anjir2 && git mv .anjir/project.toml .anjir2/project.toml'"

// oldLayoutRepo makes a temp git repository that keeps an anjir2 project.toml
// in the old folder, and works from inside it.
func oldLayoutRepo(t *testing.T, content string) string {
	t.Helper()
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".anjir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	return repo
}

// executeCapture runs one command line and returns the exit code and what it
// wrote to stderr.
func executeCapture(t *testing.T, args ...string) (int, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	code := execute(args)
	os.Stderr = old
	w.Close()
	b, _ := io.ReadAll(r)
	r.Close()
	return code, string(b)
}

// Every command of the dispatcher refuses a repository that still uses the old
// folder, before doing anything else; version and the help text do not.
func TestEveryCommandRefusesOldLayout(t *testing.T) {
	if len(commands) == 0 {
		t.Fatal("no commands")
	}
	for name := range commands {
		t.Run(name, func(t *testing.T) {
			// A fresh repository and home per command: a command that is not
			// refused must neither leave state for the next one nor write to the
			// user's home.
			testenv.Home(t, t.TempDir())
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			oldLayoutRepo(t, "test_cmd = \"true\"\n")
			code, stderr := executeCapture(t, name)
			if code != 1 || !strings.HasPrefix(stderr, oldLayoutPrefix) {
				t.Errorf("code %d, stderr %q: want the old-layout refusal", code, stderr)
			}
		})
	}
}

func TestVersionAndHelpIgnoreOldLayout(t *testing.T) {
	oldLayoutRepo(t, "test_cmd = \"true\"\n")
	for _, name := range []string{"version", "--version", "help", "--help"} {
		code, stderr := executeCapture(t, name)
		if code != 0 || stderr != "" {
			t.Errorf("%s: code %d, stderr %q, want 0 and nothing", name, code, stderr)
		}
	}
}

func TestV1FileWithoutAnjir2KeysIsNotRefused(t *testing.T) {
	oldLayoutRepo(t, "name = \"x\"\n")
	if err := checkLayout(); err != nil {
		t.Errorf("checkLayout = %v, want nil", err)
	}
	_, stderr := executeCapture(t, "ls")
	if strings.Contains(stderr, "still uses .anjir/") {
		t.Errorf("ls refused a v1-style file: %q", stderr)
	}
}

func TestNewFolderIsNotRefused(t *testing.T) {
	repo := oldLayoutRepo(t, "test_cmd = \"true\"\n")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := checkLayout(); err != nil {
		t.Errorf("checkLayout = %v, want nil", err)
	}
}
