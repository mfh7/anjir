package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// watchdogFrame returns the lines of one frame of the given height with the given
// status line.
func watchdogFrame(w watchdogstate.Watchdog, now func() (board.Snapshot, time.Time), height int) []string {
	s, at := now()
	s.Watchdog = w
	return strings.Split(Render(s, 80, height, at, false), "\n")
}

// TestRenderWatchdogLineGolden: the status line sits at the bottom of the
// frame in all three states, and a stale one also stands right above the first
// task row, whose NEEDS YOU heading is gone.
func TestRenderWatchdogLineGolden(t *testing.T) {
	const (
		running   = "watchdog: running (heartbeat 12s ago)"
		stale     = "watchdog: stale (heartbeat 14m ago) - runs are not watched"
		notRun    = "watchdog: not running"
		dryRun    = "watchdog: running (heartbeat 12s ago) (dry-run)"
		noBeatYet = "watchdog: running (no heartbeat yet)"
	)
	tests := []struct {
		name string
		w    watchdogstate.Watchdog
	}{
		{"running", watchdogstate.Watchdog{Line: running}},
		{"running dry-run", watchdogstate.Watchdog{Line: dryRun}},
		{"not running", watchdogstate.Watchdog{Line: notRun}},
		{"lock held", watchdogstate.Watchdog{Line: noBeatYet}},
		{"stale", watchdogstate.Watchdog{Line: stale, Stale: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := watchdogFrame(tt.w, fixture, 24)
			if len(lines) > 24 {
				t.Fatalf("frame has %d lines, want at most 24", len(lines))
			}
			if lines[len(lines)-1] != tt.w.Line {
				t.Errorf("bottom line = %q, want %q", lines[len(lines)-1], tt.w.Line)
			}
			if !tt.w.Stale {
				return
			}
			// Stale also stands right above the first task row: the grid header
			// on a wide pane, the by-name row on a narrow one.
			for _, width := range []int{80, 60} {
				s, now := fixture()
				s.Watchdog = tt.w
				lines := strings.Split(Render(s, width, 24, now, false), "\n")
				idx := slices.Index(lines, tt.w.Line)
				if idx < 0 || idx == len(lines)-1 {
					t.Fatalf("width %d: stale frame has no marker above the tasks:\n%s", width, strings.Join(lines, "\n"))
				}
				if next := lines[idx+1]; !strings.HasPrefix(next, "task  title") && !strings.HasPrefix(next, "T-4 ") {
					t.Errorf("width %d: marker at %d is not above the first task row (%q):\n%s", width, idx, next, strings.Join(lines, "\n"))
				}
			}
		})
	}
}

// TestRenderWatchdogLineTakesOneFeedRow: the status line costs one row of the
// frame, so the feed shows one entry fewer and the frame is still height long.
func TestRenderWatchdogLineTakesOneFeedRow(t *testing.T) {
	// At height 17 the feed has room for five entries without the line and four
	// with it, so the oldest entry goes.
	without := watchdogFrame(watchdogstate.Watchdog{}, fixture, 17)
	with := watchdogFrame(watchdogstate.Watchdog{Line: "watchdog: not running"}, fixture, 17)
	if len(without) != len(with) {
		t.Fatalf("frames differ in height: %d without the line, %d with it", len(without), len(with))
	}
	if !strings.Contains(strings.Join(without, "\n"), "13:31:00") {
		t.Fatalf("the frame without the line lacks its oldest feed row")
	}
	if strings.Contains(strings.Join(with, "\n"), "13:31:00") {
		t.Errorf("the frame with the line did not drop one feed row")
	}
	if !strings.Contains(strings.Join(with, "\n"), "14:00:10") {
		t.Errorf("the frame with the line lost more than one feed row")
	}
}

// TestRenderWatchdogLineWithout: a snapshot with no status line renders the
// frame it always did: no watchdog status line at all.
func TestRenderWatchdogLineWithout(t *testing.T) {
	lines := watchdogFrame(watchdogstate.Watchdog{}, fixture, 24)
	for _, line := range lines {
		if strings.HasPrefix(line, "watchdog: ") {
			t.Errorf("frame without a status line has %q", line)
		}
	}
}
