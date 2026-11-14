package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// builtSkill is one skill install writes, with its text filled in.
type builtSkill struct {
	name string
	text string
}

// builtSkills builds every skill install writes: the skill of each built-in seat
// that has one, exactly as SkillFor builds it, then the skill of each seat the
// repository's .anjir2/project.toml gives a skill file. repoRoot is the
// repository install runs in; empty, or without a project.toml, means the
// built-in seats only. A built-in seat whose table sets no skill keeps the
// built-in data, so a project never changes a skill that is installed into a
// folder every repository shares.
func builtSkills(repoRoot string) ([]builtSkill, error) {
	p, err := projectOf(repoRoot)
	if err != nil {
		return nil, err
	}
	var out []builtSkill
	for _, seatName := range p.SeatNames() {
		s, _ := p.Seat(seatName)
		name := skillName(seatName)
		switch {
		case s.Skill == "":
		case s.SkillBuiltin:
			text, err := SkillFor(name)
			if err != nil {
				return nil, err
			}
			out = append(out, builtSkill{name, text})
		default:
			text, err := projectSkill(repoRoot, name, s)
			if err != nil {
				return nil, err
			}
			out = append(out, builtSkill{name, text})
		}
	}
	return out, nil
}

// projectOf loads the project of repoRoot, or returns the empty project, which
// has the built-in seats only, when there is no repository or no project.toml.
func projectOf(repoRoot string) (config.Project, error) {
	if repoRoot == "" {
		return config.Project{}, nil
	}
	file := filepath.Join(repoRoot, config.StateDir, "project.toml")
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return config.Project{}, nil
	}
	return config.Load(repoRoot)
}

// projectSkill reads the skill file of a project seat. The file is plain text:
// install does not parse it as a template. Install adds what it needs to
// recognise its own file the next time: the marker line, after the frontmatter
// when the file has one, and a minimal frontmatter when it has none.
func projectSkill(repoRoot, name string, seat config.Seat) (string, error) {
	raw, err := config.ReadSkill(repoRoot, seat.Skill)
	if err != nil {
		return "", fmt.Errorf("seat %s: %w", seat.Name, err)
	}
	return withOwnership(name, seat, raw), nil
}

// withOwnership returns text with the install marker line in it. A text that
// has the line already is kept as it is.
func withOwnership(name string, seat config.Seat, text string) string {
	if hasMarker(text) {
		return text
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if strings.HasPrefix(text, "---\n") {
		if i := strings.Index(text[3:], "\n---\n"); i >= 0 {
			end := 3 + i + len("\n---\n")
			return text[:end] + Marker + "\n" + text[end:]
		}
	}
	desc := strings.ReplaceAll(seat.Duties, "\n", " ")
	return "---\nname: " + name + "\ndescription: " + strconv.Quote(desc) + "\n---\n" + Marker + "\n\n" + text
}
