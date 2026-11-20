package draw

import (
	"strings"
	"testing"
	"time"
)

// TestRenderWaitingBGWhat: the full row names the job a waiting (bg) seat waits
// for, cut to bgWhatMax runes, and a seat in another state or with no stored job
// keeps its plain state word. The compact line is unchanged.
func TestRenderWaitingBGWhat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	snap := waitingSnapshot("waiting (bg)")
	snap.Team[0].Background = "make all (+1 more)"
	frame := Render(snap, 100, 24, time.Now(), false)
	if !strings.Contains(frame, "waiting (bg: make all (+1 more))") {
		t.Errorf("row lacks the job:\n%s", frame)
	}

	if got := stateWithBackground("waiting (bg)", ""); got != "waiting (bg)" {
		t.Errorf("no job: %q", got)
	}
	if got := stateWithBackground("idle", "make"); got != "idle" {
		t.Errorf("idle: %q", got)
	}
	long := strings.Repeat("x", 100)
	if got := stateWithBackground("waiting (bg)", long); len([]rune(got)) > len("waiting (bg: )")+bgWhatMax {
		t.Errorf("job not cut: %d runes", len([]rune(got)))
	}
}
