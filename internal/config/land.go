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

// The merge styles. Merge lands a merge task as one merge commit on the base;
// squash lands the task's usual squash commit and then one record commit whose
// parents are that squash commit and the merged sha, so the first-parent line
// shows the squash commit and then the record commit on top of it, both naming
// the task.
const (
	MergeStyleMerge  = "merge"
	MergeStyleSquash = "squash"
)

// Land is the [land] table: how a verified task reaches the repository.
type Land struct {
	Mode         string `toml:"mode"`
	MergeStyle   string `toml:"merge_style"`
	ApplyTrigger bool   `toml:"apply_trigger"`
}

// checkLand refuses an unknown key in [land] and applies the defaults: mode
// reads squash when absent, merge_style reads merge and apply_trigger reads
// true; a mode of squash or apply, a merge_style of merge or squash and a
// boolean apply_trigger load as written.
func checkLand(p *Project, md toml.MetaData, path string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "land" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [land] in %s: it takes mode, merge_style and apply_trigger", k[len(k)-1], path)); err != nil {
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
	switch {
	case !md.IsDefined("land", "merge_style"):
		p.Land.MergeStyle = MergeStyleMerge
	case p.Land.MergeStyle != MergeStyleMerge && p.Land.MergeStyle != MergeStyleSquash:
		return fmt.Errorf("[land] merge_style in %s must be %q or %q, got %q", path, MergeStyleMerge, MergeStyleSquash, p.Land.MergeStyle)
	}
	if !md.IsDefined("land", "apply_trigger") {
		p.Land.ApplyTrigger = true
	}
	return nil
}
