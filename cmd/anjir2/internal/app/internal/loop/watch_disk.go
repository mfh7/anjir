package loop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/diskclaim"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// The disk episode lives in ledger settings, so a restarted watchdog neither
// repeats the notice nor escalates a second time. An episode starts when a
// watched path first drops below the floor. Once it is active, a path counts as
// still low until its free space reaches the floor plus diskRecoverMargin, so
// space hovering at the floor does not end and restart the episode. The episode
// ends only when no path is low by that measure and every path is known. An
// unreadable path is neither low nor a recovery: it leaves the episode as it is.
//
// The escalate has two marks, one for its rows and one for its manager line,
// so a failed manager line is retried alone and never writes the rows again.
const (
	diskLowSinceKey       = "disk.low-since"
	diskNoticedKey        = "disk.low-noticed"
	diskEscalateRowsKey   = "disk.low-escalate-rows"
	diskEscalateNoticeKey = "disk.low-escalate-notice"
)

// The low-disk words the app's queue drain rule shares with the builders
// below (GitHub #70): it reads a queued notice or needs-you line by its prefix,
// compares the measured time with the episode under DiskLowSinceKey.
const (
	DiskNoticePrefix   = "anjir2: low disk space: "
	DiskNeedsYouPrefix = diskNeedsYouHead + diskReasonPrefix
	DiskLowSinceKey    = diskLowSinceKey
)

// The parts the low-disk texts are built from. diskNeedsYouHead and
// diskReasonPrefix sum to DiskNeedsYouPrefix, and diskMeasuredWord opens the
// stamp that DiskMeasured reads back.
const (
	diskNeedsYouHead = "anjir2: needs you: "
	diskReasonPrefix = "low disk space for "
	diskMeasuredWord = ", measured "
)

// diskRecoverMargin is the space an active episode needs above the floor before
// a path stops counting as low: one GiB.
const diskRecoverMargin = 1 << 30

// DiskGuard watches the free space of the paths a task writes to: the worktrees
// dir and TMPDIR. Free reads the free bytes of one path; a read error is unknown
// and never counts as low. Limit is the floor in bytes; zero turns the guard off.
type DiskGuard struct {
	Free  func(path string) (uint64, error)
	Paths []string
	Limit uint64
	// Claims is the shared record of the volumes watched. Nil keeps the marks
	// of this repository's ledger only.
	Claims DiskClaims
}

// SettingStore keeps the disk episode in the ledger. *ledger.Ledger satisfies it.
type SettingStore interface {
	Setting(key string) (string, bool, error)
	SetSetting(key, value string) error
}

// lowPath is one watched path below the floor and its free bytes.
type lowPath struct {
	path string
	free uint64
}

// checkDisk runs the disk rows of one tick. While a watched path is below the
// floor it sends ONE notice to the manager for the episode and, once StallAfter
// has passed since the episode began, ONE escalate: an escalate row on every
// running task and one line to the manager that asks for the user. It writes
// nothing to an agent pane and runs in every watchdog mode, as the architect
// watcher does. An error is a warning of the tick; each mark is stored only after
// its effect succeeded, so a failed effect is retried alone.
func (l *Loop) checkDisk(ctx context.Context, now time.Time, runs []watchdog.Run) error {
	if l.Disk.Limit == 0 || l.Disk.Free == nil || l.Settings == nil {
		return nil
	}
	since, err := l.settingValue(diskLowSinceKey)
	if err != nil {
		return err
	}
	low, unknown := l.readPaths(since != "")
	if len(low) == 0 {
		if unknown || since == "" {
			// An unreadable path is not a recovery: the episode stays as it is.
			return nil
		}
		return l.clearDisk()
	}
	if since == "" {
		since = now.UTC().Format(time.RFC3339)
		if err := l.Settings.SetSetting(diskLowSinceKey, since); err != nil {
			return fmt.Errorf("disk: %w", err)
		}
	}
	start, err := time.Parse(time.RFC3339, since)
	if err != nil {
		return fmt.Errorf("disk: %s %q: %w", diskLowSinceKey, since, err)
	}
	if l.Disk.Claims != nil {
		if err := l.Disk.Claims.Seen(diskPaths(low), now); err != nil {
			l.addWarning(fmt.Sprintf("disk claim seen: %v", err))
		}
	}
	if err := l.diskNotice(ctx, now, low); err != nil {
		return err
	}
	return l.diskEscalate(ctx, now, now.Sub(start), low, runs)
}

// diskNotice sends the one notice of the episode to the manager.
func (l *Loop) diskNotice(ctx context.Context, now time.Time, low []lowPath) error {
	noticed, err := l.settingValue(diskNoticedKey)
	if err != nil {
		return err
	}
	if noticed != "" || l.Notify == nil || l.Manager == "" {
		return nil
	}
	text := DiskNoticePrefix + describeLow(low, l.Disk.Limit, now) + "; anjir2 run refuses new tasks until space is free (min_free_disk_gb)"
	mark, err := l.diskLine(ctx, diskclaim.KindNotice, low, now, text)
	if err != nil {
		return fmt.Errorf("disk notice: %w", err)
	}
	if mark == "" {
		return nil
	}
	return l.Settings.SetSetting(diskNoticedKey, mark)
}

// diskEscalate writes the one escalate of the episode once it has lasted
// StallAfter. The rows are written and marked first; the manager line has its
// own mark, so a failed line is retried without repeating the rows.
func (l *Loop) diskEscalate(ctx context.Context, now time.Time, lasted time.Duration, low []lowPath, runs []watchdog.Run) error {
	if lasted < l.stallAfter() {
		return nil
	}
	reason := diskReasonPrefix + formatDuration(lasted) + ": " + describeLow(low, l.Disk.Limit, now)
	rows, err := l.settingValue(diskEscalateRowsKey)
	if err != nil {
		return err
	}
	if rows == "" {
		for _, run := range runs {
			if err := l.record(run.Task, "escalate", withMarkers(run.Task+" "+run.Pane+": "+reason, run.RunID, false)); err != nil {
				return fmt.Errorf("disk escalate: %w", err)
			}
		}
		if err := l.Settings.SetSetting(diskEscalateRowsKey, "yes"); err != nil {
			return fmt.Errorf("disk: %w", err)
		}
	}
	line, err := l.settingValue(diskEscalateNoticeKey)
	if err != nil {
		return err
	}
	if line != "" || l.Notify == nil || l.Manager == "" {
		return nil
	}
	text := diskNeedsYouHead + reason + " (free space, or lower min_free_disk_gb in .anjir2/project.toml)"
	mark, err := l.diskLine(ctx, diskclaim.KindEscalate, low, now, text)
	if err != nil {
		return fmt.Errorf("disk escalate notice: %w", err)
	}
	if mark == "" {
		return nil
	}
	return l.Settings.SetSetting(diskEscalateNoticeKey, mark)
}

// clearDisk ends the episode: every mark goes back to unset.
func (l *Loop) clearDisk() error {
	for _, key := range []string{diskLowSinceKey, diskNoticedKey, diskEscalateRowsKey, diskEscalateNoticeKey} {
		if err := l.Settings.SetSetting(key, ""); err != nil {
			return fmt.Errorf("disk: %w", err)
		}
	}
	return nil
}

// readPaths reads every watched path. It returns those below the floor, and
// whether any path could not be read; an unreadable path is a warning of the tick.
// When the episode is active (active) a path is low below the floor plus
// diskRecoverMargin, so a path only just above the floor still counts as low.
func (l *Loop) readPaths(active bool) (low []lowPath, unknown bool) {
	threshold := l.Disk.Limit
	if active {
		threshold += diskRecoverMargin
	}
	for _, path := range l.Disk.Paths {
		free, err := l.Disk.Free(path)
		if err != nil {
			l.addWarning(fmt.Sprintf("disk %s: %v", path, err))
			unknown = true
			continue
		}
		if free < threshold {
			low = append(low, lowPath{path: path, free: free})
		}
	}
	return low, unknown
}

// settingValue reads one disk mark; an unset mark is the empty string.
func (l *Loop) settingValue(key string) (string, error) {
	value, ok, err := l.Settings.Setting(key)
	if err != nil {
		return "", fmt.Errorf("disk: %w", err)
	}
	if !ok {
		return "", nil
	}
	return value, nil
}

// describeLow names the paths below the floor with their free space in GiB and
// the tick time the reading was taken.
func describeLow(low []lowPath, limit uint64, measured time.Time) string {
	const gib = 1 << 30
	out := ""
	for i, p := range low {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%s has %.1f GiB free", p.path, float64(p.free)/gib)
	}
	return fmt.Sprintf("%s (floor %.1f GiB%s%s)", out, float64(limit)/gib, diskMeasuredWord, measured.Format(time.RFC3339))
}

// DiskMeasured reads the time a low-disk text was measured back from the
// stamp describeLow writes. A text with no readable stamp yields the zero time
// and false.
func DiskMeasured(text string) (time.Time, bool) {
	_, rest, ok := strings.Cut(text, diskMeasuredWord)
	if !ok {
		return time.Time{}, false
	}
	stamp, _, ok := strings.Cut(rest, ")")
	if !ok {
		return time.Time{}, false
	}
	measured, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return time.Time{}, false
	}
	return measured, true
}
