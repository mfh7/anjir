package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// The land modes. Squash ends a task with one commit on the base branch.
// Apply leaves the verified change uncommitted and leaves the commit and the
// push to the repository's own tool.
const (
	LandSquash = "squash"
	LandApply  = "apply"
)

// Land is the [land] table: how a verified task reaches the repository.
type Land struct {
	Mode string `toml:"mode"`
}

// checkLand refuses an unknown key in [land] and applies the mode default:
// squash when absent, squash or apply otherwise.
func checkLand(p *Project, md toml.MetaData, path string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "land" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [land] in %s: it takes mode", k[len(k)-1], path)); err != nil {
				return err
			}
		}
	}
	switch {
	case !md.IsDefined("land", "mode"):
		p.Land.Mode = LandSquash
	case p.Land.Mode != LandSquash && p.Land.Mode != LandApply:
		return fmt.Errorf("[land] mode in %s must be %q or %q, got %q", path, LandSquash, LandApply, p.Land.Mode)
	}
	return nil
}
