package app

import (
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// managerWaitSection is the manager line `anjir2 status` shows while a task is
// open and the manager is idle (board.ManagerWaitKey), with its newline, or ""
// when there is none or the setting cannot be read.
func managerWaitSection(l *ledger.Ledger) string {
	if l == nil {
		return ""
	}
	value, ok, err := l.Setting(board.ManagerWaitKey)
	if err != nil || !ok || value == "" {
		return ""
	}
	return value + "\n"
}
