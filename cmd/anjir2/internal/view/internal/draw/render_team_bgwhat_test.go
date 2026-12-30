package draw

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRenderWaitingBGWhat: the strip names the job a waiting (bg) seat waits
// for, cut to bgWhatMax cells, and the line stays within its width. A seat in
// another state or with no stored job names no job. The strip is read from
// seatStrip, since no frame draws it, and no narrow frame draws a seat line.
func TestRenderWaitingBGWhat(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	snap := waitingSnapshot("waiting (bg)")
	snap.Team[0].Background = "make all (+1 more)"
	if got := stripFrame(snap.Team, 60); !strings.Contains(got, " (bg: make all (+1 more))") {
		t.Errorf("strip lacks the job:\n%s", got)
	}

	idle := waitingSnapshot("idle")
	idle.Team[0].Background = "make"
	if got := stripFrame(idle.Team, 60); strings.Contains(got, " (bg: ") {
		t.Error("an idle seat names a job")
	}
	if got := stripFrame(waitingSnapshot("waiting (bg)").Team, 60); strings.Contains(got, " (bg: ") {
		t.Error("a waiting (bg) seat without a job names one")
	}

	// A 100-rune job is cut to bgWhatMax cells and the line stays within its
	// width, at every width the strip is drawn at.
	snap.Team[0].Background = strings.Repeat("長", 100)
	for _, width := range []int{40, 60, 80, 100, 200} {
		line := stripFrame(snap.Team, width)
		if !strings.HasPrefix(line, "seats") {
			continue
		}
		if n := utf8.RuneCountInString(line); n > width-1 {
			t.Errorf("width %d: strip is %d runes: %q", width, n, line)
		}
		if strings.Contains(line, "(bg:") && width < 60 {
			t.Errorf("width %d: strip kept a job it had no room for: %q", width, line)
		}
	}

	// No frame at 40 or 60 columns draws a seat line.
	for _, width := range []int{40, 60} {
		for _, line := range strings.Split(Render(snap, width, 24, time.Now(), false), "\n") {
			if strings.HasPrefix(line, "seats") {
				t.Errorf("width %d: the frame draws a seat line: %q", width, line)
			}
		}
	}
}
