package refresher

import (
	"encoding/json"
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

// UnreadCarryKey is the ledger setting that holds the JSON memory of the last
// unread store: the session whose transcript it read, the base texts carried
// into that store with the number of older ones already left out, and the kept
// texts of the stored payload with theirs.
func UnreadCarryKey(seat string) string { return "refresh." + seat + ".unread-carry" }

// unreadCarryTexts is a list of unanswered report texts with the number of
// older ones left out before them.
type unreadCarryTexts struct {
	Texts   []string `json:"texts"`
	LeftOut int      `json:"leftOut"`
}

// unreadCarry is the memory a store writes: the session whose transcript it
// read last, the base it carried into the store, and the texts it kept.
type unreadCarry struct {
	Session string           `json:"session"`
	Base    unreadCarryTexts `json:"base"`
	Kept    unreadCarryTexts `json:"kept"`
}

// parseUnreadCarry reads a stored memory value. A value that is not JSON or has
// the wrong types counts as no memory.
func parseUnreadCarry(raw string) (unreadCarry, bool) {
	var c unreadCarry
	if raw == "" || json.Unmarshal([]byte(raw), &c) != nil {
		return unreadCarry{}, false
	}
	return c, true
}

// dropContainedBase removes from base every text that stands whole inside one
// of the new texts: the report was shown and the session went on with it.
func dropContainedBase(base, texts []string) []string {
	var out []string
	for _, b := range base {
		contained := false
		for _, t := range texts {
			if strings.Contains(t, b) {
				contained = true
				break
			}
		}
		if !contained {
			out = append(out, b)
		}
	}
	return out
}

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
// and stores the payload in the ledger, carrying the base of the last store in
// its memory. Other seats write nothing. When a person has written in the
// transcript the base is empty; otherwise the memory's base texts carry over
// for the same session and its kept texts for another one. A base text that
// stands whole inside a new text is dropped before the walk and not counted as
// left out. The payload, the memory and the removal of the shown mark are one
// ReplaceSettings call. A missing transcript, no reports or no base clears the
// stored payload, memory and shown mark without a warning; any other read error
// warns once per seat and text and also clears them. A ledger failure is
// returned as an error so the clear waits.
func (r *Refresher) storeUnread(seat string, cfg refreshConfig, ps herdr.PaneSession) (warn, storeErr error) {
	if seat != "manager" {
		return nil, nil
	}
	stored, ok, err := r.ledger.Setting(UnreadKey(seat))
	if err != nil {
		return nil, fmt.Errorf("refresh manager seat: store unread reports: %w", err)
	}
	carryRaw, hasCarry, err := r.ledger.Setting(UnreadCarryKey(seat))
	if err != nil {
		return nil, fmt.Errorf("refresh manager seat: store unread reports: %w", err)
	}
	hasStored := (ok && stored != "") || (hasCarry && carryRaw != "")

	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err != nil {
		warn = r.warnOnce(seat, fmt.Sprintf("refresh: cannot read the reports of the manager seat: %v", err))
		return warn, r.eraseUnread(seat, hasStored)
	}
	texts, person, err := r.lastUnread(path)
	switch {
	case err == nil:
		var base []string
		carried := 0
		if !person {
			if c, ok := parseUnreadCarry(carryRaw); ok {
				if c.Session == ps.SessionID {
					base, carried = c.Base.Texts, c.Base.LeftOut
				} else {
					base, carried = c.Kept.Texts, c.Kept.LeftOut
				}
			}
		}
		combined := append(append([]string{}, dropContainedBase(base, texts)...), texts...)
		kept, leftOut := selectUnread(combined, carried)
		payload := unreadPayload(kept, leftOut)
		if payload == "" {
			return nil, r.eraseUnread(seat, hasStored)
		}
		memory, merr := json.Marshal(unreadCarry{
			Session: ps.SessionID,
			Base:    unreadCarryTexts{Texts: base, LeftOut: carried},
			Kept:    unreadCarryTexts{Texts: kept, LeftOut: leftOut},
		})
		if merr != nil {
			return nil, fmt.Errorf("refresh manager seat: store unread reports: %w", merr)
		}
		set := map[string]string{UnreadKey(seat): payload, UnreadCarryKey(seat): string(memory)}
		if err := r.ledger.ReplaceSettings(set, []string{UnreadShownKey(seat)}); err != nil {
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

// eraseUnread deletes the stored unread payload, the carry memory and the
// shown mark when any of them is stored.
func (r *Refresher) eraseUnread(seat string, hasStored bool) error {
	if !hasStored {
		return nil
	}
	del := []string{UnreadKey(seat), UnreadCarryKey(seat), UnreadShownKey(seat)}
	if err := r.ledger.ReplaceSettings(nil, del); err != nil {
		return fmt.Errorf("refresh manager seat: store unread reports: %w", err)
	}
	return nil
}
