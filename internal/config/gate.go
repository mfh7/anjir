package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// Gate is the [gate] table: the shell command a gate run executes, how long it
// may take, and whether a push of the base branch needs it to pass.
type Gate struct {
	Command        string `toml:"command"`
	TimeoutMinutes int    `toml:"timeout_minutes"`
	Required       bool   `toml:"required"`
}

// checkGate refuses an unknown key in [gate] and applies the timeout default:
// 30 minutes when absent, 1 to 240 otherwise. An explicit 0 is an error.
func checkGate(p *Project, md toml.MetaData, path string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "gate" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [gate] in %s: it takes command, timeout_minutes or required", k[len(k)-1], path)); err != nil {
				return err
			}
		}
	}
	switch {
	case !md.IsDefined("gate", "timeout_minutes"):
		p.Gate.TimeoutMinutes = 30
	case p.Gate.TimeoutMinutes < 1 || p.Gate.TimeoutMinutes > 240:
		return fmt.Errorf("[gate] timeout_minutes in %s must be between 1 and 240, got %d", path, p.Gate.TimeoutMinutes)
	}
	return nil
}
