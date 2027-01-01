package gitx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// ErrNoShell is returned on Windows when no sh can be found: neither sh on
// PATH nor Git's bin\sh.exe above git --exec-path.
var ErrNoShell = errors.New("no sh found: install Git for Windows, or put Git's bin folder on PATH")

// ShellCommand returns the command that runs command in the system shell: sh
// -c on macOS and Linux, Git's bin\sh.exe on Windows. The caller sets Dir,
// Env, SysProcAttr and where the output goes.
func ShellCommand(ctx context.Context, command string) *exec.Cmd {
	return shellCommand(ctx, command)
}

// CheckShell returns ErrNoShell on Windows when the builder finds no sh, and
// nil on macOS and Linux. Run, Continue and Resume refuse a task on it before
// the task records anything.
func CheckShell() error { return checkShell() }

// shellFolderFromExecPath walks up from git's exec path and returns the first
// folder that holds bin/sh.exe; exists reports whether a path is there. It
// returns "" when the walk reaches the root with none.
func shellFolderFromExecPath(execPath string, exists func(string) bool) string {
	for dir := filepath.Clean(execPath); ; {
		if exists(filepath.Join(dir, "bin", "sh.exe")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// pathExists reports whether path exists on disk.
func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
