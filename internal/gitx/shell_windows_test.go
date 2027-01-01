//go:build windows

package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitRoot returns the Git for Windows install root of the git on PATH: the
// folder that holds bin\sh.exe above git --exec-path.
func gitRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatalf("git --exec-path: %v", err)
	}
	execPath := strings.TrimSpace(string(out))
	root := shellFolderFromExecPath(execPath, pathExists)
	if root == "" {
		t.Fatalf("no folder holding bin\\sh.exe above git --exec-path %q", execPath)
	}
	return root
}

// gitCmdFolder returns <root>\cmd of Git for Windows and fails the test when
// the folder holds no git.exe or holds a sh.exe of its own.
func gitCmdFolder(t *testing.T) string {
	t.Helper()
	cmdDir := filepath.Join(gitRoot(t), "cmd")
	if _, err := os.Stat(filepath.Join(cmdDir, "git.exe")); err != nil {
		t.Fatalf("%s holds no git.exe: %v", cmdDir, err)
	}
	if _, err := os.Stat(filepath.Join(cmdDir, "sh.exe")); err == nil {
		t.Fatalf("%s holds a sh.exe; the test needs a folder without one", cmdDir)
	}
	return cmdDir
}

// TestShellFoundWithoutShOnPath: with only <root>\cmd on PATH (git.exe and no
// sh.exe) the builder picks Git's bin\sh.exe, and that sh finds grep. It fails
// the test, not skips, when the machine has no such folder.
func TestShellFoundWithoutShOnPath(t *testing.T) {
	cmdDir := gitCmdFolder(t)
	root := gitRoot(t)
	t.Setenv("PATH", cmdDir)

	sh, err := shellPath()
	if err != nil {
		t.Fatalf("shellPath with only %s on PATH: %v", cmdDir, err)
	}
	want := filepath.Join(root, "bin", "sh.exe")
	if !strings.EqualFold(filepath.Clean(sh), filepath.Clean(want)) {
		t.Errorf("sh = %q, want %q", sh, want)
	}
	out, err := ShellCommand(context.Background(), "grep --version").CombinedOutput()
	if err != nil {
		t.Fatalf("ShellCommand with the found sh: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "grep") {
		t.Errorf("grep output = %q, want it to name grep", out)
	}
}

// TestShellCommandTextUnchanged: the same command text reaches the shell
// unchanged with only <root>\cmd on PATH and with Git's bin folder on PATH.
// The commands carry the quotes, backslashes, $, newline, wildcard and @ that
// Windows argument quoting and Git's sh could mangle.
func TestShellCommandTextUnchanged(t *testing.T) {
	root := gitRoot(t)
	cmdDir := gitCmdFolder(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("printf ARGREAD"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []struct {
		name string
		path string
	}{
		{"no sh on PATH", cmdDir},
		{"sh on PATH", filepath.Join(root, "bin")},
	}
	commands := []struct {
		name    string
		command string
		want    string
	}{
		{"double quotes", `printf '%s' '"'`, `"`},
		{"single quotes", `printf '%s' "'"`, `'`},
		{"backslash before a quote", `printf '%s' "a\"b"`, `a"b`},
		{"ends in two backslashes", `printf '%s' x\\`, `x\`},
		{"two backslashes mid-text", `printf '%s' 'a\\b'`, `a\\b`},
		{"escaped backslash mid-text", `printf '%s' a\\b`, `a\b`},
		{"dollar", `printf '%s' '$HOME'`, `$HOME`},
		{"newline", "printf '%s' 'one\ntwo'", "one\ntwo"},
		{"wildcard with no space", `x=*;printf${IFS}%s${IFS}"$x"`, `*`},
	}
	run := func(t *testing.T, command string) (string, error) {
		t.Helper()
		c := ShellCommand(context.Background(), command)
		c.Dir = dir
		out, err := c.Output()
		if ee, ok := err.(*exec.ExitError); ok {
			out = append(out, ee.Stderr...)
		}
		return string(out), err
	}
	for _, tc := range paths {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", tc.path)
			for _, c := range commands {
				out, err := run(t, c.command)
				if err != nil {
					t.Errorf("%s: %v\n%s", c.name, err, out)
					continue
				}
				if out != c.want {
					t.Errorf("%s: output = %q, want %q", c.name, out, c.want)
				}
			}
			out, err := run(t, "@f")
			if err == nil {
				t.Errorf("@f succeeded with %q, want not found", out)
			}
			if !strings.Contains(out, "@f") || !strings.Contains(strings.ToLower(out), "not found") {
				t.Errorf("@f output = %q, want @f reported as not found", out)
			}
			if strings.Contains(out, "ARGREAD") {
				t.Errorf("@f output = %q: the file f was read as arguments", out)
			}
		})
	}
}
