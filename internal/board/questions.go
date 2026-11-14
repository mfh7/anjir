package board

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// QuestionLines is one line per open decision, `D-n <question>` with the
// question on one line, oldest first. anjir2 status builds the same lines.
func QuestionLines(decisions []ledger.Decision) []string {
	var lines []string
	for _, d := range decisions {
		if d.Open {
			flat := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(d.Question)
			lines = append(lines, fmt.Sprintf("D-%d %s", d.ID, flat))
		}
	}
	return lines
}

// loadQuestions reads the open questions from l; a read error shows none.
func loadQuestions(l *ledger.Ledger) []string {
	ds, err := l.Decisions()
	if err != nil {
		return nil
	}
	return QuestionLines(ds)
}
