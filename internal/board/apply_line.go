package board

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// applyLine is the text of a task's newest "apply: onto " dispatch line, or ""
// when it has none. The line names the head the apply writes onto
// (internal/flow/apply.go). The "apply: writing onto " line that follows it is
// another line and does not count. Stages reads the land stage by the same
// prefix.
func applyLine(events []ledger.Event) string {
	const prefix = "apply: onto "
	for i := len(events) - 1; i >= 0; i-- {
		if strings.HasPrefix(events[i].Line, prefix) {
			return events[i].Line
		}
	}
	return ""
}
