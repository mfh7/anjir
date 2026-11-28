// Package seatblock builds the seat block session start prints: the rules
// section, the decisions and the open tickets, with the byte budget that keeps
// the block under the hook output limit. It is text building only: the hook,
// the ledger and the pane wiring stay in app.
package seatblock

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/rules"
)

// RulesNotice is the one line session start adds when the user's rules file
// does not parse or differs from its history. It never fails and never blocks
// on the rules file: a missing store or history is silence.
func RulesNotice() string {
	store, err := rules.NewStore()
	if err != nil {
		return ""
	}
	fileRules, err := rules.LoadFile(store.File)
	if err != nil {
		return "rules: ~/.anjir2/rules.toml does not parse; run anjir2 rule ls\n"
	}
	entries, err := rules.LoadHistory(store.DB)
	if err != nil {
		return ""
	}
	if diffs := rules.Differences(fileRules, entries); len(diffs) > 0 {
		return fmt.Sprintf("rules: %d difference(s) between ~/.anjir2/rules.toml and its history; run anjir2 rule ls\n", len(diffs))
	}
	return ""
}

// RulesSection is the USER RULES section session start adds for a seat. It
// renders the merged user and project rules that apply to the seat, before the
// decisions, and one "rules: ..." line per note. A user file that does not
// parse or an unreadable history leaves the user rules out; the project rules
// are still delivered.
func RulesSection(p config.Project, seat string) string {
	block, notes := SeatRulesBlock(p, seat)
	var b strings.Builder
	if block != "" {
		heading := "USER RULES (~/.anjir2/rules.toml)"
		if len(p.Rules) > 0 {
			heading = "USER RULES (~/.anjir2/rules.toml + .anjir2/project.toml)"
		}
		b.WriteString(heading + "\n" + block + "\n")
	}
	for _, note := range notes {
		b.WriteString("rules: " + note + "\n")
	}
	return b.String()
}

// SeatRulesBlock loads the user rules and the project rules of p, merges them,
// and returns the block for the seat plus the notes of the merge and of every
// skipped project rule. A broken history keeps the user rules for the lock
// check only, so no user rule text reaches the seat.
func SeatRulesBlock(p config.Project, seat string) (string, []string) {
	userRules, entries, lockOnly, note := loadUserRules()
	projectRules, notes := projectRules(p)
	merged, mergeNotes := rules.Merge(userRules, projectRules)
	notes = append(notes, mergeNotes...)
	if note != "" {
		notes = append(notes, note)
	}
	if lockOnly {
		merged = projectRulesOnly(merged)
	}
	return rules.SeatRulesBlock(merged, entries, seat), notes
}

// loadUserRules reads the user rules file and its history. lockOnly is set
// when the file parses but the history does not: the rules then serve the lock
// check only. note says that the lock could not be checked when the file
// exists but cannot be read.
func loadUserRules() (fileRules map[string]rules.Rule, entries []rules.Entry, lockOnly bool, note string) {
	store, err := rules.NewStore()
	if err != nil {
		return nil, nil, false, ""
	}
	fileRules, err = rules.LoadFile(store.File)
	if err != nil {
		return nil, nil, false, "user rules unreadable; locked user rules cannot be checked against project rules"
	}
	entries, err = rules.LoadHistory(store.DB)
	if err != nil {
		return fileRules, nil, true, ""
	}
	return fileRules, entries, false, ""
}

// projectRulesOnly drops every user rule, so a broken history shows no user
// rule text while the merge still enforced the locks.
func projectRulesOnly(merged map[string]rules.Rule) map[string]rules.Rule {
	out := make(map[string]rules.Rule, len(merged))
	for id, r := range merged {
		if r.Project {
			out[id] = r
		}
	}
	return out
}

// projectRules converts the [rules] table of the project into rules. An entry
// with an invalid id or seats is skipped with a note.
func projectRules(p config.Project) (map[string]rules.Rule, []string) {
	out := make(map[string]rules.Rule, len(p.Rules))
	var notes []string
	ids := make([]string, 0, len(p.Rules))
	for id := range p.Rules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		pr := p.Rules[id]
		if err := rules.ValidID(id); err != nil {
			notes = append(notes, fmt.Sprintf("project rule %s skipped: %v", id, err))
			continue
		}
		seats, err := rules.ParseSeats(pr.Seats)
		if err != nil {
			notes = append(notes, fmt.Sprintf("project rule %s skipped: %v", id, err))
			continue
		}
		out[id] = rules.Rule{ID: id, Seats: seats, Words: pr.Words, Text: pr.Text, Translation: pr.Translation, Source: pr.Source}
	}
	return out, notes
}

// RulesOutOfDateNotice is the one line session start adds when the installed
// seat skills are older than the rules file.
func RulesOutOfDateNotice(seat string) string {
	if install.RulesOutOfDate(seat) {
		return "rules: the installed seat skills are older than ~/.anjir2/rules.toml; run anjir2 install\n"
	}
	return ""
}
