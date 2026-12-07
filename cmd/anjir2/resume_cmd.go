package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["resume"] = cmdResume
}

// usageResume is the one line a bad resume command line returns. A resume
// takes exactly one task id.
const usageResume = "usage: anjir2 resume T-n [--no-notify]"

// resumeApp builds the App cmdResume runs on. A test replaces it, so the
// command can be driven in process without a herdr; production builds the real
// App, exactly as cmdRun does.
var resumeApp = func(opts app.Opts) appResumer { return app.New(opts) }

// appResumer is the one operation a resume needs from the App.
type appResumer interface {
	Resume(ctx context.Context, repo, id string) (string, error)
}

// cmdResume picks a task up again after the client that ran it died: the
// writer's pane still holds its agent and no report is filed yet. Every other
// state is refused by flow.Resume, whose message is printed as it is and exits
// 1. A success prints the task id on stdout and exits 0. The command launches
// nothing and never touches the worktree itself.
func cmdResume(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	// The flag package's own diagnostics ("flag provided but not defined",
	// its usage block) would escape the one-line contract: every bad command
	// line returns usageResume and nothing else.
	fs.SetOutput(io.Discard)
	noNotify := fs.Bool("no-notify", false, "do not send result notification to the manager pane")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return errors.New(usageResume)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New(usageResume)
	}
	id := strings.TrimSpace(pos[0])
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	landed, err := resumeApp(app.Opts{NoNotify: *noNotify, ResultOut: resultOut()}).Resume(ctx, repo, id)
	if err != nil {
		return err
	}
	fmt.Println(landed)
	return nil
}
