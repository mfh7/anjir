package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/app"
	"github.com/mfh7/anjir/v2/internal/board/view"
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

// boardRunWithProbe runs the live view with a herdr probe for the TEAM section
// and the detail view of a task (boardDetail).
func boardRunWithProbe(repo string) error {
	return view.RunWithDetail(repo, makeBoardProbe(createHerdrClient()), boardDetail(repo))
}

// boardDetail is the detail text of a task on the board: the same text that
// anjir2 show T-n prints, made by the same call (App.Show). A failed show is
// the error the board shows in place of the text.
func boardDetail(repo string) view.DetailFunc {
	return func(id string) (string, error) {
		var buf bytes.Buffer
		if err := app.New(app.Opts{}).Show(repo, id, &buf); err != nil {
			return "", err
		}
		return buf.String(), nil
	}
}

// boardOnceWithProbe writes one frame with a herdr probe for the TEAM section.
func boardOnceWithProbe(repo string, out io.Writer, width, height int) error {
	return view.OnceWith(repo, out, width, height, makeBoardProbe(createHerdrClient()))
}

// createHerdrClient returns a herdr client that reads the environment. The
// anchor is HERDR_PANE_ID: the anjir2 process runs in the manager pane, and
// herdr exports that pane's id, which keeps the manager its width. When herdr
// is missing, the client's calls fail and the TEAM states show "unknown".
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
