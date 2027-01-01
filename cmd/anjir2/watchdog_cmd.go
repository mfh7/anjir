package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["watchdog"] = cmdWatchdog
}

// cmdWatchdog runs the watchdog: the long-running process that watches the
// running agents and applies the rules table. There is no flag for the stall
// threshold: the project's stall_after_minutes is the one value, shared with
// the flow's live stall guard. anjir2 run starts this command detached, so a
// user rarely runs it by hand.
func cmdWatchdog(ctx context.Context, args []string) error {
	const usageLine = "usage: anjir2 watchdog [stop] [--repo DIR] [--once] [--interval 30s] [--idle-exit 15m] [--dry-run]"
	fs := flag.NewFlagSet("watchdog", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repoFlag := fs.String("repo", "", "repository to watch (default: the repository of the current directory)")
	once := fs.Bool("once", false, "run one tick and exit")
	interval := fs.Duration("interval", 30*time.Second, "how often the loop ticks")
	idleExit := fs.Duration("idle-exit", 15*time.Minute, "exit 0 after this long with no running run and no open task (0: never)")
	dryRun := fs.Bool("dry-run", false, "write the rows without touching a pane")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 1 && pos[0] == "stop" {
		repo, err := repoFromFlag(*repoFlag)
		if err != nil {
			return err
		}
		return app.New(app.Opts{}).WatchdogStop(ctx, repo, app.StopOpts{Out: os.Stdout})
	}
	if len(pos) != 0 {
		return errors.New(usageLine)
	}
	if !(*interval > 0) {
		return fmt.Errorf("--interval must be positive, got %s", *interval)
	}
	if *idleExit < 0 {
		return fmt.Errorf("--idle-exit must not be negative, got %s", *idleExit)
	}
	repo, err := repoFromFlag(*repoFlag)
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).Watchdog(ctx, repo, app.WatchdogOpts{
		Once:              *once,
		Interval:          *interval,
		DryRun:            *dryRun,
		IdleExit:          *idleExit,
		SubscriptionQuota: builtinQuota(),
	})
}
