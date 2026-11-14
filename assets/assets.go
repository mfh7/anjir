// Package assets holds the text assets that are embedded in the binary: the
// skill of each seat that is installed per harness.
package assets

import (
	"embed"
	"fmt"
	"strings"
)

// Files holds the skill markdown, one file per seat.
//
//go:embed skills/*.md
var Files embed.FS

// seats lists the seats that have a skill, in install order. The spec-writer
// and the plan-writer have none: the flow calls them and gives them their
// rules in their prompt.
var seats = []string{"project-manager", "code-writer", "code-reviewer", "architect"}

// Seats lists the seats that have a skill, in install order.
func Seats() []string {
	return append([]string(nil), seats...)
}

// Skill returns the text of the named seat's skill, with its placeholders
// unfilled. It fails for every other name, so a seat name can never become a
// path.
func Skill(seat string) (string, error) {
	for _, s := range seats {
		if s != seat {
			continue
		}
		b, err := Files.ReadFile("skills/" + seat + ".md")
		if err != nil {
			return "", fmt.Errorf("skill of seat %s: %w", seat, err)
		}
		return string(b), nil
	}
	return "", fmt.Errorf("no skill for seat %q: the seats with a skill are %s", seat, strings.Join(seats, ", "))
}
