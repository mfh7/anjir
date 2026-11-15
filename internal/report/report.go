package report

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// maxReportRunes bounds a stored report. A longer one keeps its head and its tail:
// the tail is where an agent puts its last line (a reviewer's VERDICT), and a
// cut that dropped it made good reviews unusable.
const maxReportRunes = 12000

// cutMarker replaces the middle of a report that was too long.
const cutMarker = "\n[... middle of the report cut ...]\n"

// clip returns text unchanged when it fits, else its first and last
// maxReportRunes/2 runes around cutMarker. It never splits a rune.
func clip(text string) string {
	runes := []rune(text)
	if len(runes) <= maxReportRunes {
		return text
	}
	half := maxReportRunes / 2
	return string(runes[:half]) + cutMarker + string(runes[len(runes)-half:])
}

// nowNano is the clock of Write. A test replaces it to force a name collision.
var nowNano = func() int64 { return time.Now().UnixNano() }

// Write atomically stores a report under dir/task, tagged by role.
// An empty role is the worker; "reviewer" tags a reviewer report.
func Write(dir, task, role, text string) error {
	folder := filepath.Join(dir, task)
	if err := os.MkdirAll(folder, 0755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	text = clip(strings.TrimSpace(text))
	stamp := nowNano()
	for {
		name := filepath.Join(folder, reportName(role, stamp))
		f, err := os.CreateTemp(folder, ".report-*.tmp")
		if err != nil {
			return fmt.Errorf("create temporary report: %w", err)
		}
		temp := f.Name()
		_, writeErr := io.WriteString(f, text)
		closeErr := f.Close()
		if writeErr != nil {
			os.Remove(temp)
			return fmt.Errorf("write report: %w", writeErr)
		}
		if closeErr != nil {
			os.Remove(temp)
			return fmt.Errorf("close report: %w", closeErr)
		}
		if err := os.Link(temp, name); err != nil {
			os.Remove(temp)
			if os.IsExist(err) {
				stamp++
				continue
			}
			return fmt.Errorf("publish report: %w", err)
		}
		if err := os.Remove(temp); err != nil {
			return fmt.Errorf("remove temporary report: %w", err)
		}
		return nil
	}
}

// reportName builds the filename for a report: <stamp>.txt for the worker,
// <stamp>.<role>.txt for a reviewer.
func reportName(role string, stamp int64) string {
	if role == "" {
		return fmt.Sprintf("%d.txt", stamp)
	}
	return fmt.Sprintf("%d.%s.txt", stamp, role)
}

// Wait consumes and returns the newest unconsumed report for the given role.
// An empty role waits for the worker; "reviewer" waits for a reviewer report.
// A non-positive poll uses 100ms. A wait for one role never consumes, renames
// or reads a report of another role; ordering within a role is "newest first".
func Wait(ctx context.Context, dir, task, role string, poll time.Duration) (string, error) {
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	folder := filepath.Join(dir, task)
	for {
		entries, err := os.ReadDir(folder)
		if err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("read reports: %w", err)
		}
		var names []string
		for _, entry := range entries {
			if !entry.IsDir() && matchesRole(entry.Name(), role) {
				names = append(names, entry.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		for _, name := range names {
			path := filepath.Join(folder, name)
			readPath := strings.TrimSuffix(path, ".txt") + ".read"
			if err := os.Rename(path, readPath); err != nil {
				if os.IsNotExist(err) || os.IsExist(err) {
					continue
				}
				return "", fmt.Errorf("consume report: %w", err)
			}
			data, err := os.ReadFile(readPath)
			if err != nil {
				return "", fmt.Errorf("read report: %w", err)
			}
			return string(data), nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(poll):
		}
	}
}

// Filed reports whether the inbox dir/task holds a report of the given role
// that was filed at or after since. A report counts whether it is still
// unconsumed (<stamp>.txt, <stamp>.<role>.txt) or already consumed
// (<stamp>.read, <stamp>.<role>.read): the flow consumes the report before the
// watchdog looks, and a consumed report is still the report of that run.
// The stamp is the unix-nanosecond number in the file name, so a report of an
// earlier run of the task (a previous attempt, a rerun) has a stamp before
// since and does not count. A name that does not parse is ignored.
func Filed(dir, task, role string, since time.Time) bool {
	entries, err := os.ReadDir(filepath.Join(dir, task))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		stamp, ok := stampOf(entry.Name(), role)
		if !ok {
			continue
		}
		if !time.Unix(0, stamp).Before(since) {
			return true
		}
	}
	return false
}

// ReviewerReport is one reviewer report of a task: its file path on disk and
// its stamp, the unix-nanosecond number in its file name.
type ReviewerReport struct {
	Path  string
	Stamp int64
}

// ReviewerReports lists the reviewer reports of a task, newest stamp first:
// both the unconsumed <stamp>.reviewer.txt and the consumed <stamp>.reviewer.read.
// A folder that is missing or unreadable has no reports.
func ReviewerReports(dir, task string) []ReviewerReport {
	entries, err := os.ReadDir(filepath.Join(dir, task))
	if err != nil {
		return nil
	}
	var out []ReviewerReport
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		stamp, ok := stampOf(entry.Name(), "reviewer")
		if !ok {
			continue
		}
		out = append(out, ReviewerReport{
			Path:  filepath.Join(dir, task, entry.Name()),
			Stamp: stamp,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Stamp > out[j].Stamp })
	return out
}

// stampOf reads the stamp of a report file name of the given role: a worker
// report is <stamp>.txt or <stamp>.read, a reviewer report is
// <stamp>.<role>.txt or <stamp>.<role>.read. Any other name returns false.
func stampOf(name, role string) (int64, bool) {
	base, ok := strings.CutSuffix(name, ".txt")
	if !ok {
		base, ok = strings.CutSuffix(name, ".read")
	}
	if !ok {
		return 0, false
	}
	if role != "" {
		base, ok = strings.CutSuffix(base, "."+role)
		if !ok {
			return 0, false
		}
	}
	stamp, err := strconv.ParseInt(base, 10, 64)
	if err != nil || stamp < 0 {
		return 0, false
	}
	return stamp, true
}

// matchesRole reports whether a filename belongs to the given role.
// Worker reports are <stamp>.txt; reviewer reports are <stamp>.reviewer.txt.
func matchesRole(name, role string) bool {
	if !strings.HasSuffix(name, ".txt") {
		return false
	}
	base := strings.TrimSuffix(name, ".txt")
	if role == "" {
		// Worker role: no role tag, just the stamp (digits only)
		for _, r := range base {
			if r < '0' || r > '9' {
				return false
			}
		}
		return len(base) > 0
	}
	// Reviewer role: must have the role tag
	return strings.HasSuffix(base, "."+role)
}
