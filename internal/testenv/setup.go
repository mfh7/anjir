package testenv

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tempRootMark marks an environment that already has the temp root
// setupTempRoot made. A binary a test starts again inherits it and keeps that
// root: the guards refuse a ledger outside os.TempDir(), so the child must not
// move os.TempDir() to a folder of its own.
const tempRootMark = "ANJIR_TEST_TEMP_ROOT"

// setupTempRoot makes a temp root the test binary owns and points TMPDIR, TMP
// and TEMP at it, so what production code leaves under os.TempDir() goes when
// the binary ends. When tempRootMark is already set, as in a binary a test
// starts again (TestConcurrentOpenAcrossProcesses in internal/ledger), it
// changes nothing and returns a cleanup that does nothing. The prefix "a2-"
// stays short: socket paths have a length limit.
func setupTempRoot() (cleanup func(), err error) {
	if os.Getenv(tempRootMark) != "" {
		return func() {}, nil
	}
	root, err := os.MkdirTemp("", "a2-")
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		if err := os.Setenv(name, root); err != nil {
			os.RemoveAll(root)
			return nil, err
		}
	}
	if err := os.Setenv(tempRootMark, "1"); err != nil {
		os.RemoveAll(root)
		return nil, err
	}
	return func() { os.RemoveAll(root) }, nil
}

// setupTempHome creates a temp home and CLAUDE_CONFIG_DIR, points HOME,
// USERPROFILE and the XDG variables inside it, keeps the real Go caches, and
// returns a cleanup function.
func setupTempHome() (home string, cleanup func(), err error) {
	realCache, realModcache := GoCaches()
	realGopath, err := realGOPATH()
	if err != nil {
		realGopath = ""
	}

	home, err = os.MkdirTemp("", "anjir2-home-")
	if err != nil {
		return "", nil, err
	}
	claude, err := os.MkdirTemp("", "anjir2-claude-")
	if err != nil {
		os.RemoveAll(home)
		return "", nil, err
	}

	if err := os.Setenv("HOME", home); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}
	if err := os.Setenv("USERPROFILE", home); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}
	if err := os.Setenv("CLAUDE_CONFIG_DIR", claude); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}

	xdgConfig := filepath.Join(home, ".config")
	xdgData := filepath.Join(home, ".local", "share")
	xdgState := filepath.Join(home, ".local", "state")
	xdgCache := filepath.Join(home, ".cache")
	for _, d := range []string{xdgConfig, xdgData, xdgState, xdgCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			os.RemoveAll(home)
			os.RemoveAll(claude)
			return "", nil, err
		}
	}
	if err := os.Setenv("XDG_CONFIG_HOME", xdgConfig); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}
	if err := os.Setenv("XDG_DATA_HOME", xdgData); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}
	if err := os.Setenv("XDG_STATE_HOME", xdgState); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}
	if err := os.Setenv("XDG_CACHE_HOME", xdgCache); err != nil {
		os.RemoveAll(home)
		os.RemoveAll(claude)
		return "", nil, err
	}

	if realCache != "" {
		if err := os.Setenv("GOCACHE", realCache); err != nil {
			os.RemoveAll(home)
			os.RemoveAll(claude)
			return "", nil, err
		}
	}
	if realModcache != "" {
		if err := os.Setenv("GOMODCACHE", realModcache); err != nil {
			os.RemoveAll(home)
			os.RemoveAll(claude)
			return "", nil, err
		}
	}
	if realGopath != "" {
		if err := os.Setenv("GOPATH", realGopath); err != nil {
			os.RemoveAll(home)
			os.RemoveAll(claude)
			return "", nil, err
		}
	}

	cleanup = func() {
		os.RemoveAll(home)
		os.RemoveAll(claude)
	}
	return home, cleanup, nil
}

// realGOPATH returns GOPATH from `go env`, respecting GOENV configuration.
func realGOPATH() (string, error) {
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// dropGoTmpdir removes GOTMPDIR from the environment of the test binary.
// Since Go 1.27 t.TempDir creates its folders under GOTMPDIR when it is set,
// and GOTMPDIR does not follow a TMPDIR that a test sets, so a folder made
// after TempDir would land beside the new temp directory instead of inside it.
// Dropping it once at the start of the binary makes t.TempDir follow TMPDIR
// again, and Go's own temp folders use os.TempDir too.
func dropGoTmpdir() {
	os.Unsetenv("GOTMPDIR")
}

// setupGitQuiet sets environment config for the test process and every child:
// maintenance.auto=false and gc.auto=0 so a commit starts no background
// "git maintenance run --auto" that can prune a half-made worktree entry of a
// running test, and core.autocrlf=false so tests see the line endings git
// writes, not what Windows' system config makes git convert them to. Entries
// already in GIT_CONFIG_COUNT stay; the three entries follow them. A
// GIT_CONFIG_COUNT that is not a number is an error.
func setupGitQuiet() error {
	count := 0
	if raw, ok := os.LookupEnv("GIT_CONFIG_COUNT"); ok {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return fmt.Errorf("testenv: GIT_CONFIG_COUNT %q is not a number", raw)
		}
		count = n
	}
	entries := [][2]string{
		{"maintenance.auto", "false"},
		{"gc.auto", "0"},
		{"core.autocrlf", "false"},
	}
	for i, entry := range entries {
		n := strconv.Itoa(count + i)
		if err := os.Setenv("GIT_CONFIG_KEY_"+n, entry[0]); err != nil {
			return err
		}
		if err := os.Setenv("GIT_CONFIG_VALUE_"+n, entry[1]); err != nil {
			return err
		}
	}
	return os.Setenv("GIT_CONFIG_COUNT", strconv.Itoa(count+len(entries)))
}

// Main sets up temp HOME and CLAUDE_CONFIG_DIR, runs tests, and cleans up.
// Usage: func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
func Main(m *testing.M) int {
	dropGoTmpdir()
	if err := setupGitQuiet(); err != nil {
		panic(err)
	}
	rootCleanup, err := setupTempRoot()
	if err != nil {
		panic(err)
	}
	defer rootCleanup()
	_, cleanup, err := setupTempHome()
	if err != nil {
		panic(err)
	}
	defer cleanup()
	return m.Run()
}
