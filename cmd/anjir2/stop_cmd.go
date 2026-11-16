package main

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["stop"] = cmdStop
}

const stopUsage = `usage: anjir2 stop T-n "<reason>"`

// cmdStop stops a running task by signalling its recorded client.
func cmdStop(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New(stopUsage)
	}
	taskID := strings.TrimSpace(args[0])
	reason := strings.Join(args[1:], " ")
	if taskID == "" || strings.TrimSpace(reason) == "" {
		return errors.New(stopUsage)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).StopTask(ctx, repo, taskID, reason, app.TaskStopOpts{Out: os.Stdout})
}
