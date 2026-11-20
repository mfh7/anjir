package app

import (
	"context"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/setup"
)

// FoundHarness is a harness whose command is on the PATH.
type FoundHarness = setup.FoundHarness

// DetectInstalled loads the harness table (the defaults and the user's
// override file) and reports which of its harnesses are installed.
func (a *App) DetectInstalled(ctx context.Context,
	lookPath func(string) (string, error),
	run func(ctx context.Context, name string, args ...string) (string, error)) ([]FoundHarness, error) {
	table, err := a.harnessTable()
	if err != nil {
		return nil, err
	}
	return setup.DetectHarnesses(ctx, table, lookPath, run), nil
}
