package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Entry is one history row of a rule.
type Entry struct {
	Row    int64
	Action string
	RuleID string
	State  State
}

// actions are the rule actions a history row may name.
var actions = map[string]bool{
	"add": true, "change": true, "lock": true, "unlock": true,
	"retire": true, "record": true,
}

// LoadHistory reads the rule rows of the user ledger, oldest first. A missing
// ledger is an empty history, not an error.
func LoadHistory(dbPath string) ([]Entry, error) {
	fi, err := os.Stat(dbPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", dbPath)
	}
	l, err := ledger.OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	decisions, err := l.Decisions()
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(decisions))
	for _, d := range decisions {
		action, id, ok := parseQuestion(d.Question)
		if !ok {
			continue
		}
		var state State
		if err := json.Unmarshal([]byte(d.Answer), &state); err != nil {
			return nil, fmt.Errorf("history U-%d: %w", d.ID, err)
		}
		if state.ID == "" {
			state.ID = id
		}
		entries = append(entries, Entry{Row: d.ID, Action: action, RuleID: id, State: state})
	}
	return entries, nil
}

// parseQuestion reads "rule <action> <id>".
func parseQuestion(question string) (action, id string, ok bool) {
	fields := strings.Fields(question)
	if len(fields) != 3 || fields[0] != "rule" || !actions[fields[1]] {
		return "", "", false
	}
	return fields[1], fields[2], true
}

// Latest returns the newest history row of each rule.
func Latest(entries []Entry) map[string]Entry {
	latest := make(map[string]Entry, len(entries))
	for _, e := range entries {
		latest[e.RuleID] = e
	}
	return latest
}

// Difference is one rule whose file state and history disagree. Row is 0 when
// the rule has no history row.
type Difference struct {
	ID  string
	Row int64
}

// String is the one line that reports the difference.
func (d Difference) String() string {
	row := "no history"
	if d.Row > 0 {
		row = fmt.Sprintf("U-%d", d.Row)
	}
	return fmt.Sprintf("rules.toml differs from history %s for rule %s; run anjir2 rule record", row, d.ID)
}

// Differences reports every rule whose fields in the file differ from its
// latest history row, every rule in the file with no history row, and every
// rule live in the history that is missing from the file. It writes nothing.
func Differences(fileRules map[string]Rule, entries []Entry) []Difference {
	latest := Latest(entries)
	var diffs []Difference
	for _, id := range sortedKeys(fileRules) {
		rule := fileRules[id]
		e, ok := latest[id]
		if !ok {
			diffs = append(diffs, Difference{ID: id})
			continue
		}
		if !e.State.Retired && equalRule(e.State.Rule, rule) {
			continue
		}
		diffs = append(diffs, Difference{ID: id, Row: e.Row})
	}
	for _, id := range sortedKeys(latest) {
		if _, ok := fileRules[id]; ok {
			continue
		}
		e := latest[id]
		if e.State.Retired {
			continue
		}
		diffs = append(diffs, Difference{ID: id, Row: e.Row})
	}
	return diffs
}

// sortedKeys returns the keys of a map in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// SeatRules returns the rules that apply to a seat name, sorted by id. Each
// rule carries the U-n of its latest history row (0 when missing). A seat name
// matches when Seats.All is true, or when the name is in Seats.Names.
func SeatRules(fileRules map[string]Rule, entries []Entry, seat string) []Listed {
	latest := Latest(entries)
	var matched []Listed
	for _, id := range sortedKeys(fileRules) {
		rule := fileRules[id]
		if !appliesToSeat(rule.Seats, seat) {
			continue
		}
		item := Listed{Rule: rule}
		if !rule.Project {
			if e, ok := latest[id]; ok {
				item.Row = e.Row
			}
		}
		matched = append(matched, item)
	}
	return matched
}

// appliesToSeat reports whether a rule's seats includes the seat name.
func appliesToSeat(seats Seats, seat string) bool {
	if seats.All {
		return true
	}
	for _, name := range seats.Names {
		if name == seat {
			return true
		}
	}
	return false
}

// RenderRulesBlock renders the rules as a text block. For each rule: a line
// `U-<n> <id>` plus ` (locked)` when locked, and one line `rule: <text>`: the
// neutral text when set, else the translation, else the words. The user's words
// stay in the rules file and its history as the record; the seats read only
// the rule line (D-1592). A project rule shows `P <id>` instead of a user row.
// A rule without a history row shows `U-?`. No rules -> empty string.
func RenderRulesBlock(rules []Listed) string {
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	for _, r := range rules {
		label := "U-?"
		switch {
		case r.Rule.Project:
			label = "P"
		case r.Row > 0:
			label = fmt.Sprintf("U-%d", r.Row)
		}
		locked := ""
		if r.Rule.Locked {
			locked = " (locked)"
		}
		b.WriteString(fmt.Sprintf("%s %s%s\n", label, r.Rule.ID, locked))
		b.WriteString(fmt.Sprintf("rule: %s\n", seatText(r.Rule)))
	}
	return b.String()
}

// seatText is the form of r the seats read: Text, else Translation, else Words.
func seatText(r Rule) string {
	switch {
	case r.Text != "":
		return r.Text
	case r.Translation != "":
		return r.Translation
	}
	return r.Words
}

// SeatRulesBlock returns the rendered rules block for a seat from already
// loaded rules and history entries. It does not load or parse files itself.
// A seat with no matching rules returns an empty string.
func SeatRulesBlock(fileRules map[string]Rule, entries []Entry, seat string) string {
	rules := SeatRules(fileRules, entries, seat)
	return RenderRulesBlock(rules)
}
