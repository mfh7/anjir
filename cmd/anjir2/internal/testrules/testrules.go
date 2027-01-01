// Package testrules reads the user's own test-command rules: the file
// ~/.anjir2/testcmd.toml, where each rule names a marker path and the test
// command of a repository that has it. anjir2 init tries these rules before
// its built-in detection, so a team tool or a private convention never has
// to be built into anjir2 (D-1483).
package testrules

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// FileName is the rule file's name in the user's anjir2 directory.
const FileName = "testcmd.toml"

// Rule is one rule: when Marker, a path relative to the repository root,
// exists there, TestCmd is the repository's test command.
type Rule struct {
	Marker, TestCmd string
}

// Path is the rule file of the user whose home directory is home.
func Path(home string) string { return filepath.Join(home, ".anjir2", FileName) }

// Load reads the rules of the file at path in file order. A missing file is
// no rules. A file that does not parse, an unknown key, a blank marker or test
// command, or a marker that is absolute, leaves the repository (..) or holds a
// glob character fails, naming the file and the rule.
func Load(path string) ([]Rule, error) {
	var f struct {
		Rule []struct {
			Marker  string `toml:"marker"`
			TestCmd string `toml:"test_cmd"`
		} `toml:"rule"`
	}
	md, err := toml.DecodeFile(path, &f)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s does not parse: %v; fix it or remove it", path, err)
	}
	if err := exactKeys(path, md); err != nil {
		return nil, err
	}
	rules := make([]Rule, 0, len(f.Rule))
	for i, r := range f.Rule {
		marker, cmd := strings.TrimSpace(r.Marker), strings.TrimSpace(r.TestCmd)
		if why := badMarker(marker); why != "" {
			return nil, fmt.Errorf("%s: rule %d: marker %s; fix it or remove the rule", path, i+1, why)
		}
		if cmd == "" {
			return nil, fmt.Errorf("%s: rule %d: test_cmd is blank; fix it or remove the rule", path, i+1)
		}
		rules = append(rules, Rule{Marker: marker, TestCmd: cmd})
	}
	return rules, nil
}

// exactKeys refuses every key that is not spelled exactly rule, marker or
// test_cmd. The struct decode matches keys without regard to case, so MARKER or
// [[Rule]] would pass md.Undecoded; this check reads the keys as the file writes
// them. A key inside a rule names the rule's number.
func exactKeys(path string, md toml.MetaData) error {
	rule := 0
	for _, key := range md.Keys() {
		switch {
		case len(key) == 1 && key[0] == "rule":
			rule++
		case len(key) == 2 && key[0] == "rule" && (key[1] == "marker" || key[1] == "test_cmd"):
		case len(key) >= 2 && key[0] == "rule":
			return fmt.Errorf("%s: rule %d: unknown key %q; a rule has only marker and test_cmd; fix it or remove the rule", path, rule, key[1])
		default:
			return fmt.Errorf("%s: unknown key %q; the file holds only [[rule]] tables; fix it or remove it", path, key.String())
		}
	}
	return nil
}

// badMarker says what is wrong with a marker, or "" when it is a path
// relative to the repository root that stays inside it.
func badMarker(marker string) string {
	switch {
	case marker == "":
		return "is blank"
	case filepath.IsAbs(marker) || strings.HasPrefix(marker, "/") || strings.HasPrefix(marker, `\`):
		return fmt.Sprintf("%q is absolute; name a path relative to the repository root", marker)
	case strings.ContainsAny(marker, "*?["):
		return fmt.Sprintf("%q holds a glob character; name one path", marker)
	}
	for _, part := range strings.Split(filepath.ToSlash(marker), "/") {
		if part == ".." {
			return fmt.Sprintf("%q leaves the repository", marker)
		}
	}
	return ""
}

// Match returns the test command of the first rule whose marker exists in
// repo, a file or a directory, or "" when none does.
func Match(rules []Rule, repo string) string {
	for _, r := range rules {
		if _, err := os.Stat(filepath.Join(repo, r.Marker)); err == nil {
			return r.TestCmd
		}
	}
	return ""
}

// Example is the rule file anjir2 init --test-rules offers: the format, and
// two rules left commented out, so writing it changes no detection until the
// user edits it.
const Example = `# anjir2 test-command rules. anjir2 init tries them, in order, before its
# built-in detection; the first rule whose marker exists in the repository wins.
# marker: a file or directory, relative to the repository root.
# test_cmd: the command init writes. A <NAME> placeholder is never written:
# init shows the command and asks you to replace it.
# Remove the "# " in front of a rule to use it.

# [[rule]]
# marker = "build.sbt"
# test_cmd = "sbt test"

# [[rule]]
# marker = "tests/run.sh"
# test_cmd = "sh tests/run.sh <SUITE>"
`

// WriteExample writes Example to path when no file is there, creating its
// directory, and reports whether it wrote. An existing file is never changed.
func WriteExample(path string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := f.WriteString(Example); err != nil {
		f.Close()
		return false, err
	}
	return true, f.Close()
}
