// Package rules is the user layer of rules: it reads, writes and compares the
// user's rules file and its history. The file is ~/.anjir2/rules.toml; the
// history is the decisions table of ~/.anjir2/user.db, one row per change.
package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Seats is the seats a rule applies to: all of them, or a list of names.
type Seats struct {
	All   bool
	Names []string
}

// AllSeats is the seats value that applies a rule to every seat.
func AllSeats() Seats { return Seats{All: true} }

// ParseSeats reads the command-line form: "all", or comma-separated names.
func ParseSeats(text string) (Seats, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Seats{}, errors.New("seats is empty")
	}
	if text == "all" {
		return AllSeats(), nil
	}
	var names []string
	for _, name := range strings.Split(text, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return Seats{}, fmt.Errorf("seats %q has an empty name", text)
		}
		names = append(names, name)
	}
	return Seats{Names: names}, nil
}

// String is the command-line form of the seats. A list that holds the single
// name "all" is shown in brackets, so it stays distinct from the string "all".
func (s Seats) String() string {
	if s.All {
		return "all"
	}
	if len(s.Names) == 1 && s.Names[0] == "all" {
		return `["all"]`
	}
	return strings.Join(s.Names, ",")
}

// MarshalTOML writes "all" as a string and the names as a list.
func (s Seats) MarshalTOML() ([]byte, error) {
	if s.All {
		return []byte(`"all"`), nil
	}
	type doc struct {
		S []string `toml:"s"`
	}
	b, err := toml.Marshal(doc{S: s.Names})
	if err != nil {
		return nil, err
	}
	value := strings.TrimPrefix(string(b), "s = ")
	value = strings.TrimSuffix(value, "\n")
	return []byte(value), nil
}

// UnmarshalTOML reads the string "all" or a list of names.
func (s *Seats) UnmarshalTOML(v any) error {
	switch t := v.(type) {
	case string:
		if t != "all" {
			return fmt.Errorf("seats %q: want \"all\" or a list of names", t)
		}
		*s = AllSeats()
		return nil
	case []any:
		names := make([]string, 0, len(t))
		for _, item := range t {
			name, ok := item.(string)
			if !ok {
				return fmt.Errorf("seats: %v is not a name", item)
			}
			names = append(names, name)
		}
		*s = Seats{Names: names}
		return nil
	case []string:
		*s = Seats{Names: t}
		return nil
	}
	return fmt.Errorf("seats: want \"all\" or a list of names, got %T", v)
}

// MarshalJSON writes "all" as a string and the names as a list.
func (s Seats) MarshalJSON() ([]byte, error) {
	if s.All {
		return []byte(`"all"`), nil
	}
	return json.Marshal(s.Names)
}

// UnmarshalJSON reads the string "all" or a list of names.
func (s *Seats) UnmarshalJSON(b []byte) error {
	var text string
	if err := json.Unmarshal(b, &text); err == nil {
		if text != "all" {
			return fmt.Errorf("seats %q: want \"all\" or a list of names", text)
		}
		*s = AllSeats()
		return nil
	}
	var names []string
	if err := json.Unmarshal(b, &names); err != nil {
		return fmt.Errorf("seats: %w", err)
	}
	*s = Seats{Names: names}
	return nil
}

// Rule is one user rule. Words is the user's text, kept byte for byte, as the
// record; Text is the rule in neutral words of the seat language, the only form
// the seats read when it is set. Project is set only by Merge, never read from
// a file.
type Rule struct {
	ID          string `toml:"-" json:"id"`
	Seats       Seats  `toml:"seats" json:"seats"`
	Words       string `toml:"words" json:"words"`
	Text        string `toml:"text,omitempty" json:"text,omitempty"`
	Translation string `toml:"translation,omitempty" json:"translation,omitempty"`
	Locked      bool   `toml:"locked" json:"locked"`
	Source      string `toml:"source,omitempty" json:"source,omitempty"`
	Project     bool   `toml:"-" json:"-"`
}

// State is a rule as one history row records it. Retired marks a rule that was
// removed from the file.
type State struct {
	Rule
	Retired bool `json:"retired,omitempty"`
}

// ruleID is the shape of a rule id: lowercase letters, digits and hyphens, 1 to
// 40 characters.
var ruleID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// ValidID reports whether id is a rule id.
func ValidID(id string) error {
	if !ruleID.MatchString(id) {
		return fmt.Errorf("rule id %q: use 1 to 40 lowercase letters, digits and hyphens", id)
	}
	return nil
}

// fileDoc is the TOML document: one [rules.<id>] table per rule.
type fileDoc struct {
	Rules map[string]Rule `toml:"rules"`
}

// LoadFile reads the rules file. A missing file is an empty rule set, not an
// error. A file that does not parse returns the parse error.
func LoadFile(path string) (map[string]Rule, error) {
	// One open, then check and read that same file: a path swapped between a
	// check and a read could otherwise make a session start block on a FIFO.
	f, err := openRulesFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Rule{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var doc fileDoc
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make(map[string]Rule, len(doc.Rules))
	for id, r := range doc.Rules {
		if err := ValidID(id); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		r.ID = id
		out[id] = r
	}
	return out, nil
}

// WriteFile writes the rules file atomically: a temp file in the same
// directory, mode 0600, then a rename. The directory is created with mode 0700
// when missing.
func WriteFile(path string, rules map[string]Rule) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(fileDoc{Rules: rules}); err != nil {
		return fmt.Errorf("encode rules: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".rules-*.toml")
	if err != nil {
		return fmt.Errorf("create temp rules file: %w", err)
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("set rules file mode: %w", err)
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("write temp rules file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp rules file: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// equalRule compares the fields a history row records, not the id.
func equalRule(a, b Rule) bool {
	return a.Seats.All == b.Seats.All &&
		slices.Equal(a.Seats.Names, b.Seats.Names) &&
		a.Words == b.Words &&
		a.Text == b.Text &&
		a.Translation == b.Translation &&
		a.Locked == b.Locked &&
		a.Source == b.Source
}
