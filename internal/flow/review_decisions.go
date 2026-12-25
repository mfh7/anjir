package flow

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// reviewDecisionHead opens the decisions block the review and verification
// prompts end with.
const reviewDecisionHead = "Decisions named for this task after its request was stored. Where one differs from the request, the decision wins. A decision settles only what it names: every other defect is still a finding."

// reviewDecisions returns the decisions block of the task's review-decision
// events, starting with two newlines, or "" when it has none. An id with no
// answered decision is an error.
func (d Deps) reviewDecisions(id string) (string, error) {
	events, err := d.Ledger.Events(id)
	if err != nil {
		return "", fmt.Errorf("read events for the review decisions: %w", err)
	}
	ids, err := ledger.ReviewDecisionIDs(events)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	decisions, err := d.Ledger.Decisions()
	if err != nil {
		return "", fmt.Errorf("read the decisions for the review: %w", err)
	}
	byID := map[int64]ledger.Decision{}
	for _, dec := range decisions {
		byID[dec.ID] = dec
	}
	entries := make([]string, 0, len(ids))
	for _, id := range ids {
		dec, ok := byID[id]
		if !ok {
			return "", fmt.Errorf("no decision D-%d", id)
		}
		if dec.Open {
			return "", fmt.Errorf("D-%d is still open", id)
		}
		at := dec.AnsweredAt
		if at.IsZero() {
			at = dec.Time
		}
		entry := fmt.Sprintf("D-%d (by %s, %s): %s",
			dec.ID, dec.DecidedBy, at.UTC().Format(time.DateOnly), dec.Question)
		if dec.Details != "" {
			entry += "\nDetails: " + dec.Details
		}
		entry += "\nAnswer: " + dec.Answer
		entries = append(entries, entry)
	}
	return "\n\n" + reviewDecisionHead + "\n\n" + strings.Join(entries, "\n\n"), nil
}
