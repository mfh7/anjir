package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// holdInterval is how long a wait hold sleeps between two reads.
const holdInterval = 5 * time.Second

// holdErrorWindow is how long a hold may keep failing to read the ledger in a
// row before it gives up.
const holdErrorWindow = 60 * time.Second

// openReadOnly opens the ledger for a hold's check. A test replaces it to
// count calls and inject failures.
var openReadOnly = ledger.OpenReadOnly

// sleepFunc waits d or until ctx ends, whichever comes first.
type sleepFunc func(ctx context.Context, d time.Duration) error

// errHoldStopped ends a hold whose context was canceled.
var errHoldStopped = errors.New("wait hold: stopped before the wait was over")

// WaitHoldTask records a wait for task through a.Wait, calls confirm with the
// confirm line, then keeps reading the task's status from the ledger every
// holdInterval until the task ends. A task that was ready when the hold began
// ends when it leaves ready; any other task ends when board.OpenTaskStatus is
// false. On a task status read error it retries; holdErrorWindow of failures in
// a row ends the hold with an error.
func (a *App) WaitHoldTask(ctx context.Context, repo, task, text string, clock func() time.Time, sleep sleepFunc, confirm func(string)) (string, error) {
	if ctx.Err() != nil {
		return "", errHoldStopped
	}
	wasReady := false
	if status, err := readTaskStatus(repo, task); err == nil {
		wasReady = status == "ready"
	}
	line, err := a.Wait(repo, task, text)
	if err != nil {
		return "", err
	}
	confirm(line)
	ended := func(status string) bool {
		if wasReady {
			return status != "ready"
		}
		return !board.OpenTaskStatus(status)
	}
	return holdLoop(ctx, repo, clock, sleep, func() (string, bool, error) {
		status, err := readTaskStatus(repo, task)
		if err != nil {
			return "", false, err
		}
		if ended(status) {
			return fmt.Sprintf("wait ended: %s is %s", task, status), true, nil
		}
		return "", false, nil
	})
}

// WaitHoldDecision calls confirm with the confirm line, then keeps reading the
// ledger every holdInterval until the decision dec is answered. It writes no
// wait mark: the open decision itself holds the watchdog's all-idle nudge.
func (a *App) WaitHoldDecision(ctx context.Context, repo, dec, text string, clock func() time.Time, sleep sleepFunc, confirm func(string)) (string, error) {
	if ctx.Err() != nil {
		return "", errHoldStopped
	}
	if normalizeWaitText(text) == "" {
		return "", errors.New("wait: the text is blank; say what you do when the decision is answered")
	}
	unknown := fmt.Errorf("wait: unknown decision %s in the ledger of %s; run anjir2 decision ls", dec, repo)
	id, ok := parseDecisionID(dec)
	if !ok {
		return "", unknown
	}
	d, err := readDecision(repo, id)
	if err != nil {
		return "", err
	}
	if d == nil {
		return "", unknown
	}
	if !d.Open {
		return "", fmt.Errorf("wait: %s is answered, not open", dec)
	}
	confirm(fmt.Sprintf("holding for %s: %s", dec, normalizeWaitText(text)))
	return holdLoop(ctx, repo, clock, sleep, func() (string, bool, error) {
		d, err := readDecision(repo, id)
		if err != nil {
			return "", false, err
		}
		if d == nil {
			return "", false, unknown
		}
		if d.Open {
			return "", false, nil
		}
		return fmt.Sprintf("wait ended: %s is answered: %s", dec, firstAnswerLine(d.Answer)), true, nil
	})
}

// WaitHoldUntil records a wait-until through a.WaitUntil, calls confirm with
// the confirm line, then keeps running until clock reaches the next occurrence
// of hhmm. It never opens the ledger for its loop.
func (a *App) WaitHoldUntil(ctx context.Context, repo, hhmm, text string, clock func() time.Time, sleep sleepFunc, confirm func(string)) (string, error) {
	if ctx.Err() != nil {
		return "", errHoldStopped
	}
	until, err := nextClock(clock(), hhmm)
	if err != nil {
		return "", err
	}
	line, err := a.WaitUntil(repo, hhmm, text)
	if err != nil {
		return "", err
	}
	confirm(line)
	for {
		if ctx.Err() != nil {
			return "", errHoldStopped
		}
		if !clock().Before(until) {
			return fmt.Sprintf("wait ended: %s has come: %s", until.Local().Format("15:04"), normalizeWaitText(text)), nil
		}
		if err := sleep(ctx, holdInterval); err != nil {
			if ctx.Err() != nil {
				return "", errHoldStopped
			}
			return "", err
		}
	}
}

// holdLoop repeats check every holdInterval until check ends the hold, the
// context ends, or ledger read errors last holdErrorWindow. check returns the
// end line and true when the wait is over, or a read error to retry.
func holdLoop(ctx context.Context, repo string, clock func() time.Time, sleep sleepFunc, check func() (string, bool, error)) (string, error) {
	var firstErr time.Time
	var lastErr error
	for {
		if ctx.Err() != nil {
			return "", errHoldStopped
		}
		line, done, rerr := check()
		if rerr != nil {
			if firstErr.IsZero() {
				firstErr = clock()
			}
			lastErr = rerr
			if clock().Sub(firstErr) >= holdErrorWindow {
				return "", fmt.Errorf("wait hold: the ledger of %s failed to read for 60 s: %v", repo, lastErr)
			}
		} else {
			firstErr = time.Time{}
			lastErr = nil
			if done {
				return line, nil
			}
		}
		if err := sleep(ctx, holdInterval); err != nil {
			if ctx.Err() != nil {
				return "", errHoldStopped
			}
			return "", err
		}
	}
}

// readTaskStatus opens the repository ledger read-only, reads task's status
// and closes the handle before returning.
func readTaskStatus(repo, task string) (string, error) {
	l, err := openReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		return "", err
	}
	defer l.Close()
	t, err := l.Task(task)
	if err != nil {
		return "", err
	}
	return t.Status, nil
}

// readDecision reads decision id from the repository ledger read-only and
// closes the handle before returning. A missing decision returns nil, nil.
func readDecision(repo string, id int64) (*ledger.Decision, error) {
	l, err := openReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		return nil, err
	}
	defer l.Close()
	decisions, err := l.Decisions()
	if err != nil {
		return nil, err
	}
	for i := range decisions {
		if decisions[i].ID == id {
			d := decisions[i]
			return &d, nil
		}
	}
	return nil, nil
}

// parseDecisionID parses a decision id of the form D-n into its number.
func parseDecisionID(dec string) (int64, bool) {
	if !strings.HasPrefix(dec, "D-") {
		return 0, false
	}
	digits := dec[2:]
	if digits == "" {
		return 0, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// firstAnswerLine returns the first line of a decision's answer after trimming
// the answer's surrounding whitespace.
func firstAnswerLine(answer string) string {
	answer = strings.TrimSpace(answer)
	if i := strings.IndexByte(answer, '\n'); i >= 0 {
		return answer[:i]
	}
	return answer
}

// normalizeWaitText collapses the whitespace of a wait text, as WaitUntil
// stores it.
func normalizeWaitText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
