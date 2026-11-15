package app

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/rules"
)

// rulesNotice is the one line session start adds when the user's rules file
// does not parse or differs from its history. It never fails and never blocks
// on the rules file: a missing store or history is silence.
func rulesNotice() string {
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

// rulesSection is the USER RULES section session start adds for a seat. It
// renders the rules that apply to the seat in full, before the decisions. A
// missing file or history is no section; a file that does not parse keeps
// today's notice line and prints no section.
func rulesSection(seat string) string {
	store, err := rules.NewStore()
	if err != nil {
		return ""
	}
	fileRules, err := rules.LoadFile(store.File)
	if err != nil {
		return ""
	}
	entries, err := rules.LoadHistory(store.DB)
	if err != nil {
		return ""
	}
	block := rules.SeatRulesBlock(fileRules, entries, seat)
	if block == "" {
		return ""
	}
	return "USER RULES (~/.anjir2/rules.toml)\n" + block + "\n"
}

// rulesOutOfDateNotice is the one line session start adds when the installed
// seat skills are older than the rules file.
func rulesOutOfDateNotice(seat string) string {
	if install.RulesOutOfDate(seat) {
		return "rules: the installed seat skills are older than ~/.anjir2/rules.toml; run anjir2 install\n"
	}
	return ""
}
