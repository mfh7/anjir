package quota

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// sectionLanes maps v1's CAPACITY_SECTIONS names to machine lanes
// (quota_lib.py:873-874); v1's "chatgpt" lane is "openai" here.
var sectionLanes = map[string]string{
	"claude":  "claude",
	"codex":   "openai",
	"chatgpt": "openai",
	"kenari":  "kenari",
	"zai":     "zai",
}

// pySpace is Python's str.isspace, which str.strip uses: Go's unicode.IsSpace
// plus the separators U+001C to U+001F.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1C && r <= 0x1F)
}

// ParseSections reads CAPACITY_SECTIONS as v1's parse_sections does
// (quota_lib.py:1084-1095): split on commas, strip as Python does, drop empty
// names. Unset is
// nil, every lane. Set, it is the lanes in the given order with repeats kept;
// no name left, or a name v1 does not know, is an error with v1's text.
func ParseSections(value string, set bool) ([]string, error) {
	if !set {
		return nil, nil
	}
	var lanes []string
	for _, name := range strings.Split(value, ",") {
		name = strings.TrimFunc(name, pySpace)
		if name == "" {
			continue
		}
		lane, ok := sectionLanes[name]
		if !ok {
			return nil, fmt.Errorf("capacity: unknown section: %s", name)
		}
		lanes = append(lanes, lane)
	}
	if len(lanes) == 0 {
		return nil, errors.New("capacity: CAPACITY_SECTIONS selects no section")
	}
	return lanes, nil
}

// MachineSections is Machine for the given lanes in their order, as v1's
// machine_lines reads its sections (quota_lib.py:1035-1036); nil is every
// lane, the same as Machine.
func (b *Builtin) MachineSections(ctx context.Context, lanes []string) []Line {
	all := b.machineLanes()
	if lanes == nil {
		return b.machine(ctx, all)
	}
	picked := make([]laneProvider, 0, len(lanes))
	for _, lane := range lanes {
		for _, lp := range all {
			if lp.lane == lane {
				picked = append(picked, lp)
				break
			}
		}
	}
	return b.machine(ctx, picked)
}
