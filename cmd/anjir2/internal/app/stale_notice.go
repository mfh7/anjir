package app

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// staleStopNotice answers whether a queued seat text is the stop notice of a
// task that is no longer stopped, so the queue drain drops it instead of typing
// it minutes late (D-566). An unknown id, a read error or any other text is not
// stale: it is delivered as before. repo is the repository whose queue the
// drain reads, the one whose shared seat wrote the tag; its tag is read once,
// and a repository that does not resolve reads untagged notices only.
func staleStopNotice(l *ledger.Ledger, repo string) func(text string) bool {
	tag := ""
	if main, err := mainWorktree(repo); err == nil {
		tag = sharedTag(main)
	}
	return func(text string) bool {
		id, ok := stopNoticeTask(text, tag)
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
// "anjir2: <id> stopped: " (notification in notify.go), alone or after tag, the
// exact tag of this repository's shared seat (sharedTag); an empty tag reads
// untagged notices only. Only that prefix is read: the rest of an outside stop
// is rewritten with its next step (outsideStopText), so the tail is no key.
func stopNoticeTask(text, tag string) (string, bool) {
	return parseStopNotice(strings.TrimPrefix(text, tag))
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

// stopWakePrefixRunes is the prefix length that names a queued wake line: the
// first 32 runes of watchdog.ManagerWakeText, read from the const.
const stopWakePrefixRunes = 32

// staleStopWakeNotice reports whether a queued seat text is a STOPWAKE wake
// line no longer worth delivering: after this repository's shared tag, the
// first 32 runes of watchdog.ManagerWakeText, and either no active task (open,
// working, review or ready) remains or the manager seat is in a provider hold
// (seat.<seat>.api-error non-empty). A read failure is not stale (fail open).
func staleStopWakeNotice(l *ledger.Ledger, repo, managerSeat string) func(text string) bool {
	tag := ""
	if main, err := mainWorktree(repo); err == nil {
		tag = sharedTag(main)
	}
	prefix := string([]rune(watchdog.ManagerWakeText)[:stopWakePrefixRunes])
	return func(text string) bool {
		if !strings.HasPrefix(strings.TrimPrefix(text, tag), prefix) {
			return false
		}
		tasks, err := l.Tasks()
		if err != nil {
			return false
		}
		for _, task := range tasks {
			switch task.Status {
			case "open", "working", "review", "ready":
				label, _, err := l.Setting("seat." + managerSeat + ".api-error")
				return err == nil && label != ""
			}
		}
		return true
	}
}

// staleIdleNudge reports whether a queued seat text is an idle nudge no longer
// worth delivering (allidle.go): after this repository's shared tag, it starts
// with "what next? (" or "nobody is working and no ticket is ", says "no ticket
// is running" or "no ticket is open", and the ledger now has an open, working
// or review task. A read failure is not stale (fail open), and a nudge of
// another repository, one that says "other ticket(s) open" and any other text
// is delivered as before.
func staleIdleNudge(l *ledger.Ledger, repo string) func(text string) bool {
	tag := ""
	if main, err := mainWorktree(repo); err == nil {
		tag = sharedTag(main)
	}
	return func(text string) bool {
		text = strings.TrimPrefix(text, tag)
		if !strings.HasPrefix(text, "what next? (") && !strings.HasPrefix(text, "nobody is working and no ticket is ") {
			return false
		}
		if !strings.Contains(text, "no ticket is running") && !strings.Contains(text, "no ticket is open") {
			return false
		}
		tasks, err := l.Tasks()
		if err != nil {
			return false
		}
		for _, task := range tasks {
			switch task.Status {
			case "open", "working", "review":
				return true
			}
		}
		return false
	}
}

// staleDiskNotice reports whether a queued seat text is a low-disk notice or
// needs-you line whose episode is over or belongs to an older episode, so the
// queue drain drops it instead of typing it minutes late (GitHub #70). It
// reads past this repository's exact shared-seat tag. A read failure, a
// setting that is no time, a text without a readable stamp or an unrelated
// text is not stale (fail open).
func staleDiskNotice(l *ledger.Ledger, repo string) func(text string) bool {
	tag := ""
	if main, err := mainWorktree(repo); err == nil {
		tag = sharedTag(main)
	}
	return func(text string) bool {
		text = strings.TrimPrefix(text, tag)
		if !strings.HasPrefix(text, loop.DiskNoticePrefix) && !strings.HasPrefix(text, loop.DiskNeedsYouPrefix) {
			return false
		}
		since, _, err := l.Setting(loop.DiskLowSinceKey)
		if err != nil {
			return false
		}
		if since == "" {
			return true
		}
		episode, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return false
		}
		measured, ok := loop.DiskMeasured(text)
		if !ok {
			return false
		}
		return measured.Before(episode)
	}
}
