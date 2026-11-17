package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setupTempHome creates a temp HOME and CLAUDE_CONFIG_DIR, points the XDG
// variables inside it, keeps the real Go caches, and returns a cleanup function.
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

// Main sets up temp HOME and CLAUDE_CONFIG_DIR, runs tests, and cleans up.
// Usage: func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
func Main(m *testing.M) int {
	dropGoTmpdir()
	_, cleanup, err := setupTempHome()
	if err != nil {
		panic(err)
	}
	defer cleanup()
	return m.Run()
}
