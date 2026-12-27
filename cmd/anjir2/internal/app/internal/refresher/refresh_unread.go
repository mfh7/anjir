package refresher

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

const (
	unreadBudget = 6000
	unreadSep    = "\n\n---\n\n"
	unreadCut    = "\n[cut]"
)

// UnreadKey is the ledger setting that holds the manager's unanswered reports,
// stored before the session is cleared.
func UnreadKey(seat string) string { return "refresh." + seat + ".unread" }

// UnreadShownKey is the ledger setting that holds the time the SessionStart
// hook last printed the unread reports section, UTC, RFC3339Nano. A store
// deletes it so the next clear shows the new payload.
func UnreadShownKey(seat string) string { return "refresh." + seat + ".unread-shown" }

// unreadLeftOutLine is the first line of a payload that leaves n older reports
// out, or "" when n is zero.
func unreadLeftOutLine(n int) string {
	if n == 0 {
		return ""
	}
	word := "reports"
	if n == 1 {
		word = "report"
	}
	return fmt.Sprintf("(%d older %s left out)\n", n, word)
}

// selectUnread picks the unanswered report texts to keep, in transcript order,
// and answers the kept texts and the total number of older texts left out,
// carried plus the ones this walk drops. It keeps whole texts from the newest
// back while the result fits in unreadBudget bytes, including the left-out
// line for carried and the separators. When the newest text alone does not
// fit, the kept list holds its first whole runes with the cut line.
func selectUnread(texts []string, carried int) ([]string, int) {
	if len(texts) == 0 {
		return nil, carried
	}
	if all := strings.Join(texts, unreadSep); len(unreadLeftOutLine(carried))+len(all) <= unreadBudget {
		return texts, carried
	}
	n := len(texts)
	line := unreadLeftOutLine(carried + n - 1)
	if len(line)+len(texts[n-1]) > unreadBudget {
		return []string{cutUnread(line, texts[n-1])}, carried + n - 1
	}
	kept := 1
	for kept < n {
		next := kept + 1
		line := unreadLeftOutLine(carried + n - next)
		size := len(line) + len(strings.Join(texts[n-next:], unreadSep))
		if size > unreadBudget {
			break
		}
		kept = next
	}
	return texts[n-kept:], carried + n - kept
}

// unreadPayload builds the stored payload from the kept texts and the number
// of older texts left out: the left-out line, when there is one, then the kept
// texts joined with the separator. It is empty when no text is kept, whatever
// the count.
func unreadPayload(kept []string, leftOut int) string {
	if len(kept) == 0 {
		return ""
	}
	return unreadLeftOutLine(leftOut) + strings.Join(kept, unreadSep)
}

// cutUnread keeps the first whole runes of text that fit with line and the cut
// line inside unreadBudget bytes. It answers the cut text without line; line
// only counts toward the budget.
func cutUnread(line, text string) string {
	avail := unreadBudget - len(line) - len(unreadCut)
	if avail < 0 {
		avail = 0
	}
	cut := len(text)
	if cut > avail {
		cut = 0
		for i := range text {
			if i > avail {
				break
			}
			cut = i
		}
	}
	return text[:cut] + unreadCut
}

// storeUnread reads the manager seat's unanswered reports from its transcript
// and stores the payload in the ledger. Other seats write nothing. A missing
// transcript or no reports clears a stored payload without a warning; any other
// read error warns once per seat and text and also clears the stored payload. A
// ledger failure is returned as an error so the clear waits.
func (r *Refresher) storeUnread(seat string, cfg refreshConfig, ps herdr.PaneSession) (warn, storeErr error) {
	if seat != "manager" {
		return nil, nil
	}
	stored, ok, err := r.ledger.Setting(UnreadKey(seat))
	if err != nil {
		return nil, fmt.Errorf("refresh manager seat: store unread reports: %w", err)
	}
	hasStored := ok && stored != ""

	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err != nil {
		warn = r.warnOnce(seat, fmt.Sprintf("refresh: cannot read the reports of the manager seat: %v", err))
		return warn, r.eraseUnread(seat, hasStored)
	}
	texts, _, err := r.lastUnread(path)
	switch {
	case err == nil:
		payload := unreadPayload(selectUnread(texts, 0))
		if payload == "" {
			return nil, r.eraseUnread(seat, hasStored)
		}
		if err := r.ledger.ReplaceSettings(map[string]string{UnreadKey(seat): payload}, []string{UnreadShownKey(seat)}); err != nil {
			return nil, fmt.Errorf("refresh manager seat: store unread reports: %w", err)
		}
		return nil, nil
	case errors.Is(err, ctxmeter.ErrNoTranscript):
		return nil, r.eraseUnread(seat, hasStored)
	default:
		warn = r.warnOnce(seat, fmt.Sprintf("refresh: cannot read the reports of the manager seat: %v", err))
		return warn, r.eraseUnread(seat, hasStored)
	}
}

// eraseUnread deletes a stored unread payload when there is one.
func (r *Refresher) eraseUnread(seat string, hasStored bool) error {
	if !hasStored {
		return nil
	}
	if err := r.ledger.ReplaceSettings(nil, []string{UnreadKey(seat), UnreadShownKey(seat)}); err != nil {
		return fmt.Errorf("refresh manager seat: store unread reports: %w", err)
	}
	return nil
}
