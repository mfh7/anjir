package main

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/dashboard"
)

func init() {
	commands["dashboard"] = cmdDashboard
}

const usageDashboard = "usage: anjir2 dashboard [--compact | --full]"

// dashboardRun draws the dashboard; tests replace it, so no test opens the
// terminal.
var dashboardRun = dashboard.Run

// cmdDashboard draws the quota of every account whose subscription is active until q or Ctrl-C.
// --compact draws the narrow form at any width; --full draws bars of 30 cells
// at every width. The two together are a usage error.
func cmdDashboard(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	compact := fs.Bool("compact", false, "the narrow form at any width")
	full := fs.Bool("full", false, "bars of 30 cells at every width")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 || (*compact && *full) {
		return errors.New(usageDashboard)
	}
	return dashboardRun(ctx, dashboard.Options{Compact: *compact, Full: *full})
}
