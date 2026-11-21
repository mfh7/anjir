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

const stopUsage = `usage: anjir2 stop T-n [--outside] "<reason>"`

// cmdStop stops a running task by signalling its recorded client.
func cmdStop(ctx context.Context, args []string) error {
	outside, rest, err := stopArgs(args)
	if err != nil {
		return err
	}
	if len(rest) < 2 {
		return errors.New(stopUsage)
	}
	taskID := strings.TrimSpace(rest[0])
	reason := strings.Join(rest[1:], " ")
	if taskID == "" || strings.TrimSpace(reason) == "" {
		return errors.New(stopUsage)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).StopTask(ctx, repo, taskID, reason, app.TaskStopOpts{Out: os.Stdout, Outside: outside})
}

// stopArgs splits the optional --outside flag from the positionals. Any other
// argument that starts with -- is refused, so a typo is not lost in the reason.
func stopArgs(args []string) (bool, []string, error) {
	outside := false
	rest := make([]string, 0, len(args))
	for _, arg := range args {
		switch {
		case arg == "--outside":
			outside = true
		case strings.HasPrefix(arg, "--"):
			return false, nil, errors.New("unknown flag " + arg + "; " + stopUsage)
		default:
			rest = append(rest, arg)
		}
	}
	return outside, rest, nil
}
