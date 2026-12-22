package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Wait records that the manager seat waits for task, with what it does when
// the task ends (D-196). It writes seat.<manager seat>.wait; the watchdog reads
// it. It refuses a blank text and a task that is not open or ready, and returns
// the one line that confirms the record, plus the unread line when no watchdog
// runs for repo (unreadNote).
func (a *App) Wait(repo, task, text string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "", errors.New("wait: the text is blank; say what you do when the ticket ends")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	t, err := l.Task(task)
	if err != nil {
		if errors.Is(err, ledger.ErrTaskNotFound) {
			return "", fmt.Errorf("wait: unknown task %s in the ledger of %s; anjir2 ls lists its tasks", task, repo)
		}
		return "", err
	}
	if t.Status == "stopped" {
		return "", fmt.Errorf("wait: %s is stopped, not open; if it waits for the user, record that with anjir2 decision add \"<question>\" --open --task %s, else continue or close it", task, task)
	}
	// A ready task waits for its apply, so it is not finished: the manager may
	// wait for it like an open one.
	if !board.OpenTaskStatus(t.Status) && t.Status != "ready" {
		return "", fmt.Errorf("wait: %s is %s, not open", task, t.Status)
	}
	seat := settingsProject(repo).Role(config.RoleManager)
	if seat == "" {
		return "", errors.New("wait: the project names no manager seat")
	}
	now := time.Now()
	if err := l.SetSetting(board.WaitKey(seat), board.WaitValue(task, now, text)); err != nil {
		return "", err
	}
	return fmt.Sprintf("recorded: waiting for %s at %s: %s", task, now.Local().Format("15:04"), text) + a.unreadNote(l), nil
}

// waitUnread is the line a wait adds when no watchdog runs for the repository:
// only the watchdog wakes the manager on a mark, so nothing does without one.
const waitUnread = "watchdog: not running, so nothing wakes you on this mark; start it with anjir2 watchdog"

// unreadNote returns a newline and waitUnread when no live watchdog holds the
// lock of l's repository, and "" when one does. A failed read counts as no
// watchdog (ReadWatchdogAlive leaves the lock unheld): a needless line costs one
// line, a missing one leaves the manager waiting with nobody to wake it.
func (a *App) unreadNote(l *ledger.Ledger) string {
	if a.readWatchdog(l, 0).Running() {
		return ""
	}
	return "\n" + waitUnread
}

// nextClock returns the next occurrence of the local wall time hhmm after now.
// hhmm must be HH:MM from 00:00 to 23:59. A wall time that does not exist that
// day is what time.Date normalises it to.
func nextClock(now time.Time, hhmm string) (time.Time, error) {
	if len(hhmm) != 5 || hhmm[2] != ':' || !twoDigits(hhmm[:2]) || !twoDigits(hhmm[3:]) {
		return time.Time{}, errors.New("wait: --until wants HH:MM (00:00 to 23:59)")
	}
	hh, _ := strconv.Atoi(hhmm[:2])
	mm, _ := strconv.Atoi(hhmm[3:])
	if hh > 23 || mm > 59 {
		return time.Time{}, errors.New("wait: --until wants HH:MM (00:00 to 23:59)")
	}
	y, m, d := now.Date()
	until := time.Date(y, m, d, hh, mm, 0, 0, now.Location())
	if !until.After(now) {
		until = time.Date(y, m, d+1, hh, mm, 0, 0, now.Location())
	}
	return until, nil
}

// twoDigits reports whether s is exactly two ASCII digits.
func twoDigits(s string) bool {
	return len(s) == 2 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9'
}

// WaitUntil records that the manager seat waits on purpose until hhmm, with the
// reason in text. It writes seat.<manager seat>.wait-until, which the watchdog
// reads to hold its manager nudges. It refuses a blank text and a project with
// no manager seat, and reads no task. Its output is one line, plus the unread
// line when no watchdog runs for repo (unreadNote).
func (a *App) WaitUntil(repo, hhmm, text string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "", errors.New("wait: the text is blank; say what you wait for")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	seat := settingsProject(repo).Role(config.RoleManager)
	if seat == "" {
		return "", errors.New("wait: the project names no manager seat")
	}
	until, err := nextClock(time.Now(), hhmm)
	if err != nil {
		return "", err
	}
	if err := l.SetSetting(board.WaitUntilKey(seat), board.WaitUntilValue(until, text)); err != nil {
		return "", err
	}
	return fmt.Sprintf("recorded: waiting until %s: %s", until.Local().Format("15:04"), text) + a.unreadNote(l), nil
}
