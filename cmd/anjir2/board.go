package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/exewatch"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// usageBoard is the board command's usage line.
const usageBoard = "usage: anjir2 board [--repo DIR] [--once]"

// cmdBoard shows the board of a repository: the live view until q, or one
// frame without escape codes with --once.
func cmdBoard(_ context.Context, args []string) error {
	return runBoard(args, os.Stdout)
}

// runBoard parses the board flags. Without --once it runs the live view; with
// --once it writes one frame to out.
func runBoard(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repoFlag := fs.String("repo", "", "repository whose board to show (default: the repository of the current directory)")
	once := fs.Bool("once", false, "print one frame without escape codes and exit")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return errors.New(usageBoard)
	}
	repo, err := repoFromFlag(*repoFlag)
	if err != nil {
		return err
	}
	if !*once {
		return boardRunWithProbe(repo)
	}
	width, height := view.Size(os.Stdout)
	return boardOnceWithProbe(repo, out, width, height)
}

// boardRunWithProbe runs the live view with a herdr probe for the seat strip
// and the detail view of a task (boardDetail). It re-execs the board when its
// executable file changed.
func boardRunWithProbe(repo string) error {
	exe, err := boardExe()
	if err != nil {
		return view.RunWithDetail(repo, makeBoardProbe(createHerdrClient()), boardDetail(repo))
	}
	w := exewatch.New(exe, nil)
	err = view.RunLive(repo, makeBoardProbe(createHerdrClient()), boardDetail(repo), w.Updated)
	if !errors.Is(err, view.ErrUpdated) {
		return err
	}
	os.Exit(boardReexec(exe, os.Args, os.Environ(), exewatch.Exec, os.Stderr))
	return nil
}

// boardExe is the path of the running executable with its symlinks resolved.
func boardExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// boardReexec replaces the process with exe and returns the exit status when
// it cannot: 0 where a process cannot be replaced in place, 1 otherwise. It
// prints one line on w.
func boardReexec(exe string, argv, env []string, exec func(string, []string, []string) error, w io.Writer) int {
	err := exewatch.Reexec(exe, argv, env, exec)
	if errors.Is(err, exewatch.ErrNoReexec) {
		fmt.Fprintln(w, "anjir2 was updated: restart the board (anjir2 board)")
		return 0
	}
	fmt.Fprintf(w, "anjir2 was updated: restart the board (anjir2 board): %v\n", err)
	return 1
}

// boardDetail is the detail text of a task on the board: the same text that
// anjir2 show T-n prints, made by the same call (App.Show). A failed show is
// the error the board shows in place of the text.
func boardDetail(repo string) view.DetailFunc {
	return func(id string) (string, error) {
		var buf bytes.Buffer
		if err := app.New(app.Opts{Stderr: io.Discard}).Show(repo, id, &buf); err != nil {
			return "", err
		}
		return buf.String(), nil
	}
}

// boardOnceWithProbe writes one frame with a herdr probe for the seat strip.
func boardOnceWithProbe(repo string, out io.Writer, width, height int) error {
	return view.OnceWith(repo, out, width, height, makeBoardProbe(createHerdrClient()))
}

// createHerdrClient returns a herdr client that reads the environment. The
// anchor is HERDR_PANE_ID: the anjir2 process runs in the manager pane, and
// herdr exports that pane's id, which keeps the manager its width. When herdr
// is missing, the client's calls fail and the seat strip marks the manager and
// architect "?" (state unknown).
func createHerdrClient() *herdr.Client {
	c := herdr.New(herdr.NewRunner(""))
	c.WorkerColumn = os.Getenv("HERDR_PANE_ID")
	return c
}

// repoFromFlag is the repository a command works on: --repo as an absolute
// path, else the repository of the current directory. The board and the
// watchdog take --repo this way, so anjir2 run starts the watchdog with the
// same argument it uses for the board.
func repoFromFlag(dir string) (string, error) {
	if dir == "" {
		return repoRoot()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := config.CheckLayout(abs); err != nil {
		return "", err
	}
	return abs, nil
}
