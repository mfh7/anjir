package board

import (
	"fmt"
	"strings"
	"time"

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

// questionTimes is when each open decision was asked, in the order of
// QuestionLines.
func questionTimes(decisions []ledger.Decision) []time.Time {
	var times []time.Time
	for _, d := range decisions {
		if d.Open {
			times = append(times, d.Time)
		}
	}
	return times
}

// questionDetails is the details text of each open decision, in the order of
// QuestionLines; "" for a question without details.
func questionDetails(decisions []ledger.Decision) []string {
	var details []string
	for _, d := range decisions {
		if d.Open {
			details = append(details, d.Details)
		}
	}
	return details
}

// loadQuestions reads the open questions, their times and their details from l;
// a read error shows none. One read serves all three, so a question, its time
// and its details line up.
func loadQuestions(l *ledger.Ledger) ([]string, []time.Time, []string) {
	ds, err := l.Decisions()
	if err != nil {
		return nil, nil, nil
	}
	return QuestionLines(ds), questionTimes(ds), questionDetails(ds)
}
