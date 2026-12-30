package main

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeInitSeams replaces the PATH lookup, the version command and the terminal check of init, so a test
// starts no process. present maps a command to its version output.
func fakeInitSeams(t *testing.T, present map[string]string, terminal bool) {
	t.Helper()
	oldLook, oldRun, oldTerm := initLookPath, initRun, initTerminal
	t.Cleanup(func() { initLookPath, initRun, initTerminal = oldLook, oldRun, oldTerm })
	initLookPath = func(cmd string) (string, error) {
		if _, ok := present[cmd]; ok {
			return "/fake/" + cmd, nil
		}
		return "", errors.New("not found")
	}
	initRun = func(_ context.Context, name string, _ ...string) (string, error) { return present[name], nil }
	initTerminal = func() bool { return terminal }
}

func isolateInitHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// initDir is a temp directory with a temp HOME: no git repository, so these tests start no process.
func initDir(t *testing.T) string {
	t.Helper()
	isolateInitHome(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runInitHarnesses(t *testing.T, present map[string]string, terminal bool, input string) (string, error) {
	t.Helper()
	repo := initDir(t)
	fakeInitSeams(t, present, terminal)
	var out strings.Builder
	err := initHarnesses(t.Context(), app.New(app.Opts{}), repo, bufio.NewReader(strings.NewReader(input)), &out,
		initLookPath, initRun, terminal)
	return out.String(), err
}

func TestInitNoHarnessFound(t *testing.T) {
	out, err := runInitHarnesses(t, nil, false, "")
	if err != nil {
		t.Fatalf("init failed: %v", err)
	}
	want := "no harness found on PATH: install one of claude, codex, opencode, pi, omp; init is done, the project config is written\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestInitPrintsFoundAndQuestionsWithoutTerminal(t *testing.T) {
	out, err := runInitHarnesses(t, map[string]string{"claude": "2.1.325 (Claude Code)\n", "pi": "0.7.1\n"}, false, "")
	if err != nil {
		t.Fatalf("init failed: %v", err)
	}
	for _, want := range []string{
		"harnesses found: claude 2.1.325 (Claude Code), pi 0.7.1\n",
		"Set the code-writer to claude/",
		"to do it later: anjir2 set seat.code-writer.harness claude\n",
		"Set the code-reviewer to ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
