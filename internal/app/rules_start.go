package app

import (
	"fmt"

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
