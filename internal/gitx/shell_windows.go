//go:build windows

package gitx

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
)

// shellPath returns the sh to run commands in: sh on PATH, else Git's
// bin\sh.exe in the first folder above git --exec-path that holds one. It
// returns ErrNoShell when neither is there. bin\sh.exe and not usr\bin\sh.exe:
// only the first puts Git's tools (grep, rm, mktemp) on the command's PATH.
func shellPath() (string, error) {
	if path, err := exec.LookPath("sh"); err == nil {
		return path, nil
	}
	execPath, err := exec.Command("git", "--exec-path").Output()
	if err == nil {
		folder := shellFolderFromExecPath(strings.TrimSpace(string(execPath)), pathExists)
		if folder != "" {
			return filepath.Join(folder, "bin", "sh.exe"), nil
		}
	}
	return "", ErrNoShell
}

// shellCommand returns the command that runs command in Git's sh. The command
// follows a space so Go's EscapeArg quotes the whole argument: Go leaves an
// argument with no space or tab bare, and Git's sh expands wildcards in such
// an argument before it reads -c. The text also goes through quoteForMsys, so
// msys2's command-line parser gives the shell the same backslashes.
// cmd.Err carries ErrNoShell when there is no sh, so Start and CombinedOutput
// both return it.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	sh, err := shellPath()
	if err != nil {
		c := exec.CommandContext(ctx, "sh", "-c", command)
		c.Err = err
		return c
	}
	return exec.CommandContext(ctx, sh, "-c", " "+quoteForMsys(command))
}

// quoteForMsys doubles each backslash run that Go's EscapeArg leaves alone and
// msys2's command-line parser would halve. Go doubles a run before a quote and
// at the end of the argument, where msys2 strips one level and so gives the
// original run back; a run followed by anything else reaches msys2 undoubled
// and loses every second backslash. Doubling it here, before EscapeArg, makes
// msys2 give the run back unchanged.
func quoteForMsys(command string) string {
	if !strings.Contains(command, `\`) {
		return command
	}
	var b strings.Builder
	b.Grow(len(command))
	for i := 0; i < len(command); {
		if command[i] != '\\' {
			b.WriteByte(command[i])
			i++
			continue
		}
		j := i
		for j < len(command) && command[j] == '\\' {
			j++
		}
		run := command[i:j]
		if j < len(command) && command[j] != '"' {
			b.WriteString(run)
		}
		b.WriteString(run)
		i = j
	}
	return b.String()
}

// checkShell reports whether the builder finds a sh.
func checkShell() error {
	_, err := shellPath()
	return err
}
