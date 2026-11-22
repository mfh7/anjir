package app

import (
	"context"
	"fmt"
	"os"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// QuotaMachine reads every machine lane through the built-in readers and
// returns the lines and the warnings about ~/.anjir2/quota.toml. It needs no
// repository. It fails only for the home directory or a quota.toml that does
// not decode.
func (a *App) QuotaMachine(ctx context.Context) ([]quota.Line, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, fmt.Errorf("quota: home directory: %w", err)
	}
	s, warnings, err := quota.LoadSettings(home)
	if err != nil {
		return nil, warnings, err
	}
	return (&quota.Builtin{Settings: s}).Machine(ctx), warnings, nil
}
