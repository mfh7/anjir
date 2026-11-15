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
	"github.com/mfh7/anjir/v2/internal/rules"
)

// builtSkill is one skill install writes, with its text filled in.
type builtSkill struct {
	name string
	text string
}

// loadedRules holds rules and history loaded once per install run.
type loadedRules struct {
	fileRules map[string]rules.Rule
	entries   []rules.Entry
	warn      string
	ok        bool
}

// builtSkills builds every skill install writes: the skill of each built-in seat
// that has one, exactly as SkillFor builds it, then the skill of each seat the
// repository's .anjir2/project.toml gives a skill file. repoRoot is the
// repository install runs in; empty, or without a project.toml, means the
// built-in seats only. A built-in seat whose table sets no skill keeps the
// built-in data, so a project never changes a skill that is installed into a
// folder every repository shares.
// Rules are loaded once per install run; a file that does not parse prints one warning.
func builtSkills(repoRoot string) ([]builtSkill, error) {
	p, err := projectOf(repoRoot)
	if err != nil {
		return nil, err
	}
	loaded := loadRulesOnce()
	if loaded.warn != "" {
		fmt.Fprintf(os.Stderr, "warning: %s\n", loaded.warn)
	}
	var out []builtSkill
	for _, seatName := range p.SeatNames() {
		s, _ := p.Seat(seatName)
		name := skillName(seatName)
		switch {
		case s.Skill == "":
		case s.SkillBuiltin:
			text, seat, err := builtinSkillText(name)
			if err != nil {
				return nil, err
			}
			rulesBlock, loadedOK := loaded.block(seatName)
			if !loadedOK && loaded.warn == "" {
				rulesBlock = "No user rules apply to this seat.\n"
			}
			rendered, err := renderSkill(name, text, seat, rulesBlock)
			if err != nil {
				return nil, err
			}
			out = append(out, builtSkill{name, rendered})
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

// loadRulesOnce loads the rules file and history once per install run.
// A load failure returns a warning string; no warning means the rules loaded.
func loadRulesOnce() loadedRules {
	store, err := rules.NewStore()
	if err != nil {
		return loadedRules{warn: "user rules not loaded: " + err.Error() + "; skills written without user rules"}
	}
	fileRules, err := rules.LoadFile(store.File)
	if err != nil {
		return loadedRules{warn: "~/.anjir2/rules.toml does not parse; skills written without user rules"}
	}
	entries, err := rules.LoadHistory(store.DB)
	if err != nil {
		return loadedRules{warn: "~/.anjir2/user.db cannot be read; skills written without user rules"}
	}
	return loadedRules{fileRules: fileRules, entries: entries, ok: true}
}

// block returns the rules text for a seat and whether the rules were loaded.
// A file that did not parse returns no text and false.
func (l loadedRules) block(seat string) (string, bool) {
	if l.warn != "" || !l.ok {
		return "", false
	}
	block := rules.SeatRulesBlock(l.fileRules, l.entries, seat)
	if block == "" {
		return "No user rules apply to this seat.\n", true
	}
	return block, true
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
