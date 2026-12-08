package app

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// staleStopNotice answers whether a queued seat text is the stop notice of a
// task that is no longer stopped, so the queue drain drops it instead of typing
// it minutes late (D-566). An unknown id, a read error or any other text is not
// stale: it is delivered as before.
func staleStopNotice(l *ledger.Ledger) func(text string) bool {
	return func(text string) bool {
		id, ok := stopNoticeTask(text)
		if !ok {
			return false
		}
		task, err := l.Task(id)
		if err != nil {
			return false
		}
		return task.Status != "stopped"
	}
}

// stopNoticeTask reads the task id of a stop notice, which starts
// "anjir2: <id> stopped: " (notification in notify.go), after the
// "[<repository>] " tag of a shared seat (sharedSeat). Only that prefix is
// read: the rest of an outside stop is rewritten with its next step
// (outsideStopText), so the tail is no key.
//
// The tag names the sending repository by a directory base, and a base may
// hold "] ", so the notice behind the tag decides where the tag ends. The
// drain has the sending repository's ledger but not its path.
func stopNoticeTask(text string) (string, bool) {
	if !strings.HasPrefix(text, "[") {
		return parseStopNotice(text)
	}
	for rest := text[1:]; ; {
		i := strings.Index(rest, "] ")
		if i < 0 {
			return "", false
		}
		rest = rest[i+len("] "):]
		if id, ok := parseStopNotice(rest); ok {
			return id, true
		}
	}
}

// parseStopNotice reads "anjir2: <id> stopped: " at the start of text.
func parseStopNotice(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, "anjir2: ")
	if !ok {
		return "", false
	}
	id, rest, ok := strings.Cut(rest, " ")
	if !ok || id == "" {
		return "", false
	}
	if _, ok := strings.CutPrefix(rest, "stopped: "); !ok {
		return "", false
	}
	return id, true
}
