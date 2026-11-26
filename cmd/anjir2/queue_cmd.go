package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

const queueRetireUsage = "usage: anjir2 queue retire --ids A-B --reason TEXT --decision D-n [--dry-run]"

// cmdQueue retires stale queued messages without sending them.
func cmdQueue(ctx context.Context, args []string) error {
	return runQueue(args, os.Stdout)
}

// runQueue parses one queue line and hands it to the App. Any form other than
// `queue retire` with a range, a reason and a decision gets the usage line.
func runQueue(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("queue retire", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ids := fs.String("ids", "", "the id range A-B")
	reason := fs.String("reason", "", "why the messages are not sent")
	decision := fs.String("decision", "", "the decision that allows the retirement")
	dryRun := fs.Bool("dry-run", false, "list the rows and write nothing")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 1 || pos[0] != "retire" {
		return errors.New(queueRetireUsage)
	}
	from, to, err := parseQueueIDs(*ids)
	if err != nil {
		return errors.New(queueRetireUsage)
	}
	if strings.TrimSpace(*reason) == "" || strings.TrimSpace(*decision) == "" {
		return errors.New(queueRetireUsage)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).QueueRetire(repo, from, to, *reason, *decision, *dryRun, w)
}

// parseQueueIDs reads "A-B" as two positive ids with A at most B.
func parseQueueIDs(ids string) (int64, int64, error) {
	a, b, ok := strings.Cut(strings.TrimSpace(ids), "-")
	if !ok {
		return 0, 0, errors.New("queue: --ids is not a range")
	}
	from, err := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	if err != nil || from < 1 {
		return 0, 0, errors.New("queue: --ids does not start at 1 or above")
	}
	to, err := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	if err != nil || to < from {
		return 0, 0, errors.New("queue: --ids ends below its start")
	}
	return from, to, nil
}
