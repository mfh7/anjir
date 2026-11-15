package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Wait records that the manager seat waits for task, with what it does when
// the task ends (D-196). It writes seat.<manager seat>.wait; the watchdog reads
// it. It refuses a blank text and a task that is not open, and returns the one
// line that confirms the record.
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
			return "", fmt.Errorf("wait: unknown task %s", task)
		}
		return "", err
	}
	if !board.OpenTaskStatus(t.Status) {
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
	return fmt.Sprintf("recorded: waiting for %s at %s: %s", task, now.Local().Format("15:04"), text), nil
}
