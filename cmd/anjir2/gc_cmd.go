package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

const gcUsage = `usage: anjir2 gc [--project DIR] [--closed]`

// cmdGc lists the anjir2 worktrees root by project and by task with sizes, and
// with --closed removes the worktrees and branches of the done and closed
// tickets of the repository it works on: without asking for the current
// repository, one y/N per removal for a --project repository.
func cmdGc(_ context.Context, args []string) error {
	project, hasProject, closed, rest, err := gcArgs(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New(gcUsage)
	}
	repo := ""
	if hasProject {
		if repo, err = filepath.Abs(project); err != nil {
			return err
		}
		fi, serr := os.Stat(repo)
		if serr != nil || !fi.IsDir() {
			return fmt.Errorf("gc: --project %s is not a directory", project)
		}
	} else {
		if repo, err = repoRoot(); err != nil {
			return err
		}
	}
	return app.New(app.Opts{}).GC(repo, closed, hasProject, yesReader(os.Stdin), os.Stdout)
}

// yesReader is the command's y/N reader: it prompts on stderr and confirms a
// removal only on a line that reads y alone (case-insensitive). EOF or any
// other answer is a no.
func yesReader(r io.Reader) func(worktree, id string) bool {
	in := bufio.NewReader(r)
	return func(worktree, id string) bool {
		fmt.Fprintf(os.Stderr, "anjir2: gc: remove %s (%s)? [y/N] ", worktree, id)
		line, err := in.ReadString('\n')
		return err == nil && strings.EqualFold(strings.TrimSpace(line), "y")
	}
}

// gcArgs splits the arguments into the optional --project value, the --closed
// flag and the rest. A flag never becomes a --project value.
func gcArgs(args []string) (project string, hasProject, closed bool, rest []string, err error) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--closed":
			closed = true
		case "--project":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return "", false, false, nil, errors.New("--project needs a value; " + gcUsage)
			}
			project, hasProject = args[i+1], true
			i++
		default:
			rest = append(rest, args[i])
		}
	}
	return project, hasProject, closed, rest, nil
}
