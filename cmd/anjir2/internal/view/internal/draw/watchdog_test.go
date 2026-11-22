package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// watchdogFrame returns the lines of one narrow frame (60 columns) of the given
// height with the given status line.
func watchdogFrame(w watchdogstate.Watchdog, now func() (board.Snapshot, time.Time), height int) []string {
	s, at := now()
	s.Watchdog = w
	return strings.Split(Render(s, 60, height, at, false), "\n")
}

// TestRenderWatchdogLineGolden: no narrow frame draws the status line: the
// narrow footer is the bottom line in all five states. A stale status line still
// stands above the first task row: at 60 right above it, at 80 as the last row
// of the head section, with the card box one blank row under it (a wide frame
// draws no status line either).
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
			if last, want := lines[len(lines)-1], plainText(narrowFooterParts(60, 24)); last != want {
				t.Errorf("bottom line = %q, want the narrow footer %q", last, want)
			}
			if !tt.w.Stale {
				if slices.Contains(lines, tt.w.Line) {
					t.Errorf("the frame draws the status line %q", tt.w.Line)
				}
				return
			}
			// Stale also stands above the first task row: the card box at 80
			// columns, one blank row under the marker, and the first by-name row
			// at 60.
			for _, width := range []int{80, 60} {
				s, now := fixture()
				s.Watchdog = tt.w
				lines := strings.Split(Render(s, width, 24, now, false), "\n")
				idx := slices.Index(lines, tt.w.Line)
				if idx < 0 || idx == len(lines)-1 {
					t.Fatalf("width %d: stale frame has no marker above the tasks:\n%s", width, strings.Join(lines, "\n"))
				}
				if width == 80 {
					if next := lines[idx+1]; next != "" || idx+2 >= len(lines) || !strings.HasPrefix(lines[idx+2], "╭─ tickets") {
						t.Errorf("width 80: marker at %d is not above the card box (%q):\n%s", idx, next, strings.Join(lines, "\n"))
					}
					continue
				}
				if next := lines[idx+1]; !strings.HasPrefix(next, "task  title") && !strings.HasPrefix(next, "T-4 ") {
					t.Errorf("width %d: marker at %d is not above the first task row (%q):\n%s", width, idx, next, strings.Join(lines, "\n"))
				}
			}
		})
	}
}

// TestRenderWatchdogLineTakesOneBodyRow: the status line costs the body no row:
// no frame draws it, so the body room with the line is the room without it. The
// name stays as the pin that no frame loses a row to the status line.
func TestRenderWatchdogLineTakesOneBodyRow(t *testing.T) {
	s, _ := fixture()
	without := BodyRoom(s, 60, 17)
	s.Watchdog = watchdogstate.Watchdog{Line: "watchdog: not running"}
	with := BodyRoom(s, 60, 17)
	if with != without {
		t.Errorf("BodyRoom with the line %d, without %d; want the same room", with, without)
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
