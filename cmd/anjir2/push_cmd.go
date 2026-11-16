package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func init() {
	commands["push"] = cmdPush
}

// usagePush and usagePushLs are the lines a bad push command line returns.
const (
	usagePush   = "usage: anjir2 push [--approval D-n]  or  anjir2 push ls [--json]"
	usagePushLs = "usage: anjir2 push ls [--json]"
)

// pushDeps is what the push command calls. cmdPush passes the real repository
// and app functions; a test passes fakes or the real app in a temp directory.
type pushDeps struct {
	repo func() (string, error)
	// lsRepo finds the repository for `push ls`: the main worktree, like `decision ls`.
	lsRepo func() (string, error)
	push   func(repo string, approval int64) (app.PushResult, error)
	// pushFree pushes without an approval (D-40).
	pushFree func(repo string) (app.PushResult, error)
	list     func(repo string) ([]ledger.Push, error)
}

// cmdPush runs `anjir2 push [--approval D-n]` and `anjir2 push ls`.
func cmdPush(_ context.Context, args []string) error {
	return runPush(args, os.Stdout, realPushDeps())
}

// realPushDeps is the wiring cmdPush uses; a test runs the real command
// through it.
func realPushDeps() pushDeps {
	a := app.New(app.Opts{})
	return pushDeps{repo: pushRepo, lsRepo: repoRoot, push: a.Push, pushFree: a.PushNoApproval, list: a.Pushes}
}

// pushRepo is the git working tree that holds the current directory, as it is:
// unlike repoRoot it does not turn a linked worktree into the main one, so a
// push run from a linked worktree reaches the app as that worktree and is
// refused there.
func pushRepo() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", errors.New("not in a git repository: run anjir2 inside one")
	}
	return strings.TrimSpace(string(out)), nil
}

// runPush pushes the base branch and prints one line; `ls` lists the pushes.
// The only flag is --approval. The repository is found only after the command
// line is valid.
func runPush(args []string, stdout io.Writer, d pushDeps) error {
	if len(args) > 0 && args[0] == "ls" {
		return runPushLs(args[1:], stdout, d)
	}
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	approval := fs.String("approval", "", "the decision that approves this push (optional)")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usagePush)
	}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "approval" })
	var id int64
	if given {
		num, ok := strings.CutPrefix(*approval, "D-")
		id, err = strconv.ParseInt(num, 10, 64)
		if !ok || err != nil || id < 1 {
			return fmt.Errorf("%q is not a decision id like D-3", *approval)
		}
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	if !given {
		res, err := d.pushFree(repo)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "pushed %s to %s/%s (no approval needed, D-40)\n", res.SHA[:7], res.Remote, res.Branch)
		return nil
	}
	res, err := d.push(repo, id)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "pushed %s to %s/%s (approval D-%d)\n", res.SHA[:7], res.Remote, res.Branch, res.Approval)
	return nil
}

// pushJSON is one push in the --json output; Approval is null for a push that
// needed none.
type pushJSON struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	Approval *int64    `json:"approval"`
	SHA      string    `json:"sha"`
	Remote   string    `json:"remote"`
	Branch   string    `json:"branch"`
	State    string    `json:"state"`
	Error    string    `json:"error"`
}

// runPushLs lists the recorded pushes, oldest first: a table, or indented JSON
// with --json. It reads the ledger only.
func runPushLs(args []string, stdout io.Writer, d pushDeps) error {
	fs := flag.NewFlagSet("push ls", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonFlag := fs.Bool("json", false, "print the pushes as indented JSON")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usagePushLs)
	}
	repo, err := d.lsRepo()
	if err != nil {
		return err
	}
	pushes, err := d.list(repo)
	if err != nil {
		return err
	}
	if *jsonFlag {
		rows := make([]pushJSON, 0, len(pushes))
		for _, p := range pushes {
			row := pushJSON{ID: p.ID, Time: p.Time.UTC(), SHA: p.SHA, Remote: p.Remote, Branch: p.Branch, State: p.State, Error: p.Error}
			if p.Approval != 0 {
				n := p.Approval
				row.Approval = &n
			}
			rows = append(rows, row)
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(pushes) == 0 {
		fmt.Fprintln(stdout, "no pushes recorded")
		return nil
	}
	for _, p := range pushes {
		approval := "-"
		if p.Approval != 0 {
			approval = fmt.Sprintf("D-%d", p.Approval)
		}
		sha := p.SHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		line := fmt.Sprintf("%d  %s  %s  %s  %s/%s  %s", p.ID, p.Time.UTC().Format(time.RFC3339), approval, sha, p.Remote, p.Branch, p.State)
		if p.Error != "" {
			line += "  " + strings.Join(strings.Fields(p.Error), " ")
		}
		fmt.Fprintln(stdout, line)
	}
	return nil
}
