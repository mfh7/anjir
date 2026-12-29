package flow

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// reviewDecisionHead opens the decisions block the review and verification
// prompts end with.
const reviewDecisionHead = "Decisions named for this task after its request was stored. Where one differs from the request, the decision wins. A decision settles only what it names: every other defect is still a finding."

// reviewDecisions returns the decisions block of the task's review-decision
// events and its size approval, starting with two newlines, or "" when it has
// none. An id with no answered decision is an error. The answered decision the
// request's SizeOK names comes first, and its answer limits the approval.
func (d Deps) reviewDecisions(id string) (string, error) {
	encoded, _, ok, err := d.Ledger.TaskRequest(id)
	if err != nil {
		return "", fmt.Errorf("read the task request for the review decisions: %w", err)
	}
	var stored Request
	if ok {
		if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
			return "", fmt.Errorf("decode the task request for the review decisions: %w", err)
		}
	}
	var sizeID int64
	if num, cut := strings.CutPrefix(stored.SizeOK, "D-"); cut {
		if n, err := strconv.ParseInt(num, 10, 64); err == nil && n > 0 {
			sizeID = n
		}
	}
	events, err := d.Ledger.Events(id)
	if err != nil {
		return "", fmt.Errorf("read events for the review decisions: %w", err)
	}
	ids, err := ledger.ReviewDecisionIDs(events)
	if err != nil || len(ids) == 0 && sizeID == 0 {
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
	approved := false
	if dec, ok := byID[sizeID]; ok && !dec.Open {
		approved = true
		ids = append([]int64{sizeID}, slices.DeleteFunc(ids, func(id int64) bool { return id == sizeID })...)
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
	if len(entries) == 0 {
		return "", nil
	}
	block := "\n\n" + reviewDecisionHead + "\n\n" + strings.Join(entries, "\n\n")
	if approved {
		block += fmt.Sprintf("\n\nD-%d lets this task go over the project's cap of changed lines, as far as its answer allows. Within that, the total number of changed lines is not a finding. When another decision above also speaks about the size of this task, the one with the higher number counts.", sizeID)
	}
	return block, nil
}
