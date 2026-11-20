package app

import (
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// managerWaitSection is the manager line `anjir2 status` shows while a task is
// open and the manager is idle (watchdogstate.ManagerWaitKey), with its newline, or ""
// when there is none or the setting cannot be read.
func managerWaitSection(l *ledger.Ledger) string {
	if l == nil {
		return ""
	}
	value, ok, err := l.Setting(watchdogstate.ManagerWaitKey)
	if err != nil || !ok || value == "" {
		return ""
	}
	return value + "\n"
}
