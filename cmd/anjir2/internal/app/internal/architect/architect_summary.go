package architect

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// summaryAfterKey holds the highest task number that existed when the feed
	// first ran; that task and every older one get no summary.
	summaryAfterKey = "architect.summary.after"
	// summaryKeyPrefix plus a task id names the marker of that task's summary:
	// "sending" before the send, "sent" after it.
	summaryKeyPrefix = "architect.summary."
	// summaryLockSuffix names the reservation of a task's summary. It is a claim
	// that wins only while the key is free, so two feed processes cannot both
	// hold it, whatever their feed claim did meanwhile.
	summaryLockSuffix = ".lock"
	summaryLockTTL    = 100 * 365 * 24 * time.Hour
	// summaryClaimTTL is what the feed claim is renewed to before each send, so
	// it outlasts summarySendTimeout.
	summaryClaimTTL = 2 * time.Minute
	// summaryTitleRunes, summaryCommitRunes and summaryFindingsRunes cut the
	// title, the merge line and the last verdict line in the summary. Worst case
	// with an 11-rune id and a 10-rune tier: 11+1+120+3+5+10+3+6+3+120+3+200 =
	// 485 runes, under summaryMaxRunes, so the final cut never drops a field.
	// summaryMaxRunes cuts the whole summary text (decision D-173).
	summaryMaxRunes      = 600
	summaryTitleRunes    = 120
	summaryCommitRunes   = 120
	summaryFindingsRunes = 200
)

// summarySendTimeout bounds each send. It is a variable so a test can shorten it.
var summarySendTimeout = 30 * time.Second

// sendSummaries sends one summary per ended task (done, stopped or closed)
// above architect.summary.after that has no marker. The ledger writes the merge
// or escalate event before the status, so every pass looks at all tasks. A
// summary is never sent twice: a lock claim no one releases is the atomic
// reservation, and a send that timed out keeps it, since the message may have
// arrived.
func sendSummaries(ctx context.Context, send Notifier, l Ledger, pane, owner string) (int, error) {
	tasks, err := l.Tasks()
	if err != nil {
		return 0, err
	}
	afterStr, ok, err := l.Setting(summaryAfterKey)
	if err != nil {
		return 0, err
	}
	if !ok {
		var highest int64
		for _, t := range tasks {
			if n, ok := taskNumber(t.ID); ok && n > highest {
				highest = n
			}
		}
		return 0, l.SetSetting(summaryAfterKey, strconv.FormatInt(highest, 10))
	}
	after, err := strconv.ParseInt(afterStr, 10, 64)
	if err != nil {
		return 0, err
	}

	sort.Slice(tasks, func(i, j int) bool {
		a, _ := taskNumber(tasks[i].ID)
		b, _ := taskNumber(tasks[j].ID)
		return a < b
	})
	count := 0
	for _, t := range tasks {
		n, ok := taskNumber(t.ID)
		if !ok || n <= after {
			continue
		}
		result := map[string]string{"done": "landed", "stopped": "stopped", "closed": "closed"}[t.Status]
		if result == "" {
			continue
		}
		key := summaryKeyPrefix + t.ID
		marker, _, err := l.Setting(key)
		if err != nil {
			return count, err
		}
		if marker == "sending" || marker == "sent" {
			continue
		}
		text, err := summaryText(l, t.ID, t.Title, t.Tier, result)
		if err != nil {
			return count, err
		}

		// Renew before the marker: a feed that lost its claim writes nothing.
		if renewed, err := l.RenewClaim(claimKey, owner, summaryClaimTTL); err != nil || !renewed {
			return count, err
		}
		lockKey := key + summaryLockSuffix
		if won, err := l.Claim(lockKey, owner, summaryLockTTL); err != nil || !won {
			if err != nil {
				return count, err
			}
			continue
		}
		if err := l.SetSetting(key, "sending"); err != nil {
			return count, err
		}
		sendCtx, cancel := context.WithTimeout(ctx, summarySendTimeout)
		err = send.Notify(sendCtx, pane, text)
		unconfirmed := err != nil && (sendCtx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled))
		cancel()
		switch {
		case err == nil:
			if err := l.SetSetting(key, "sent"); err != nil {
				return count, err
			}
			count++
		case unconfirmed:
			warn := fmt.Sprintf("feed: the summary of %s was not confirmed (%v); it may have arrived and is not sent again", t.ID, err)
			if werr := l.AddEvent(t.ID, "watchdog", warn); werr != nil {
				err = errors.Join(err, werr)
			}
			return count, err
		default:
			// A clear error: nothing was sent, so the next pass tries again.
			if derr := l.DeleteSetting(key); derr != nil {
				err = errors.Join(err, derr)
			}
			if _, rerr := l.ReleaseClaim(lockKey, owner); rerr != nil {
				err = errors.Join(err, rerr)
			}
			return count, err
		}
	}
	return count, nil
}

// summaryText is "<id> <title> | tier <tier> | <result> | <commit> | <findings>".
// The title is cut to summaryTitleRunes, so every field fits; the whole text is
// still cut to summaryMaxRunes. The ledger holds no commit id: a landed task
// shows its merge event line, any other task "no commit".
func summaryText(l Ledger, id, title, tier, result string) (string, error) {
	if tier == "" {
		tier = "one-shot"
	}
	commit := "no commit"
	if result == "landed" {
		if line, ok, err := l.LastEvent(id, "merge"); err != nil {
			return "", err
		} else if ok {
			commit = cutLine(line, summaryCommitRunes)
		}
	}
	findings := "no review verdict"
	if line, ok, err := l.LastEvent(id, "verdict"); err != nil {
		return "", err
	} else if ok {
		findings = cutLine(line, summaryFindingsRunes)
	}
	text := strings.Join([]string{id + " " + cutLine(title, summaryTitleRunes), "tier " + tier, result, commit, findings}, " | ")
	return cutRunes(text, summaryMaxRunes), nil
}

// cutLine flattens line breaks to spaces and cuts to max runes.
func cutLine(s string, max int) string {
	return cutRunes(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s), max)
}

func cutRunes(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

// taskNumber returns n of a task id "T-n".
func taskNumber(id string) (int64, bool) {
	rest, ok := strings.CutPrefix(id, "T-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	return n, err == nil
}
