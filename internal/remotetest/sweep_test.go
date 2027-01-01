package remotetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func skipSweepOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot run the sweep loop in /bin/sh")
	}
}

func sweepCommand(r, d string) string {
	return "r=" + shellQuote(r) + "; d=" + shellQuote(d) + "; " + sweepRuns()
}

func writeFakeTool(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755) == nil, "write fake %s", name)
}

func TestSweepEntryVanishes(t *testing.T) {
	skipSweepOnWindows(t)
	realRM, err := exec.LookPath("rm")
	require(t, err == nil, "find real rm: %v", err)
	for _, tc := range []struct {
		name, tool, body string
	}{
		{"fake find removes entry and exits 1", "find", `rm -rf "$1"; exit 1`},
		{"fake rm removes entry and exits 1", "rm", fmt.Sprintf(`%s -rf "$2"; exit 1`, shellQuote(realRM))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			r := filepath.Join(base, "tree")
			d := filepath.Join(r, "runs", "this")
			entry := filepath.Join(r, "runs", "old")
			require(t, os.MkdirAll(d, 0o755) == nil, "mkdir d")
			require(t, os.MkdirAll(entry, 0o755) == nil, "mkdir entry")
			require(t, os.WriteFile(filepath.Join(entry, "file"), []byte("x"), 0o644) == nil, "write entry file")
			bin := filepath.Join(base, "bin")
			require(t, os.MkdirAll(bin, 0o755) == nil, "mkdir bin")
			writeFakeTool(t, bin, tc.tool, tc.body)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			out, err := exec.Command("/bin/sh", "-c", sweepCommand(r, d)).CombinedOutput()
			require(t, err == nil, "sweep failed: %v\n%s", err, out)
			_, statErr := os.Lstat(entry)
			require(t, os.IsNotExist(statErr), "entry still exists: %v", statErr)
		})
	}
}

func TestSweepEntryStays(t *testing.T) {
	skipSweepOnWindows(t)
	base := t.TempDir()
	r := filepath.Join(base, "tree")
	d := filepath.Join(r, "runs", "this")
	entry := filepath.Join(r, "runs", "old")
	require(t, os.MkdirAll(d, 0o755) == nil, "mkdir d")
	require(t, os.MkdirAll(entry, 0o755) == nil, "mkdir entry")
	bin := filepath.Join(base, "bin")
	require(t, os.MkdirAll(bin, 0o755) == nil, "mkdir bin")
	count := filepath.Join(base, "count")
	writeFakeTool(t, bin, "rm", `printf x >> "$SWEEP_COUNT"; exit 1`)
	writeFakeTool(t, bin, "sleep", `exit 0`)
	t.Setenv("SWEEP_COUNT", count)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out, err := exec.Command("/bin/sh", "-c", sweepCommand(r, d)).CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	require(t, ok && exitErr.ExitCode() == 9, "sweep err = %v, output:\n%s", err, out)
	require(t, strings.Contains(string(out), "cannot remove"), "output lacks cannot remove:\n%s", out)
	tries, readErr := os.ReadFile(count)
	require(t, readErr == nil && len(tries) == 5, "rm tries = %d, %v; want 5", len(tries), readErr)
	_, statErr := os.Lstat(entry)
	require(t, statErr == nil, "entry vanished: %v", statErr)
}

func TestSweepKeepsOwnFolder(t *testing.T) {
	skipSweepOnWindows(t)
	base := t.TempDir()
	r := filepath.Join(base, "tree")
	runs := filepath.Join(r, "runs")
	d := filepath.Join(runs, "this")
	old := filepath.Join(runs, "old")
	locked := filepath.Join(old, "locked")
	target := filepath.Join(base, "target")
	link := filepath.Join(runs, "link")
	require(t, os.MkdirAll(d, 0o755) == nil, "mkdir d")
	require(t, os.MkdirAll(locked, 0o755) == nil, "mkdir locked")
	require(t, os.MkdirAll(target, 0o755) == nil, "mkdir target")
	require(t, os.WriteFile(filepath.Join(old, "file"), []byte("x"), 0o644) == nil, "write old file")
	require(t, os.WriteFile(filepath.Join(target, "keep"), []byte("keep"), 0o644) == nil, "write target file")
	require(t, os.Chmod(locked, 0) == nil, "chmod locked")
	defer os.Chmod(locked, 0o700)
	require(t, os.Symlink(target, link) == nil, "symlink link")

	out, err := exec.Command("/bin/sh", "-c", sweepCommand(r, d)).CombinedOutput()
	require(t, err == nil, "sweep failed: %v\n%s", err, out)
	for _, gone := range []string{old, link} {
		_, statErr := os.Lstat(gone)
		require(t, os.IsNotExist(statErr), "%s still exists: %v", gone, statErr)
	}
	_, statErr := os.Lstat(d)
	require(t, statErr == nil, "own folder gone: %v", statErr)
	data, readErr := os.ReadFile(filepath.Join(target, "keep"))
	require(t, readErr == nil && string(data) == "keep", "link target changed: %q, %v", data, readErr)
}
