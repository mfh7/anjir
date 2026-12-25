package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// holdInterval is how long a wait hold sleeps between two reads.
const holdInterval = 5 * time.Second

// holdErrorWindow is how long the task hold may keep failing to read the
// ledger in a row before it gives up.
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
	var firstErr time.Time
	var lastErr error
	for {
		if ctx.Err() != nil {
			return "", errHoldStopped
		}
		status, rerr := readTaskStatus(repo, task)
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
			if ended(status) {
				return fmt.Sprintf("wait ended: %s is %s", task, status), nil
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

// normalizeWaitText collapses the whitespace of a wait text, as WaitUntil
// stores it.
func normalizeWaitText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
