package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRenderShowsIdleHeldLine: the frame carries the hold line for both causes
// and none when nothing is held.
func TestRenderShowsIdleHeldLine(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	s, now := fixture()
	if strings.Contains(Render(s, 100, 40, now, false), "all-idle nudge held") {
		t.Fatal("line shown with no hold")
	}
	for _, v := range []string{"manager pane focused (until 15:04)", "D-7 open (waiting for the user)"} {
		s.WatchdogState.IdleHeld = v
		if out := Render(s, 100, 40, now, false); !strings.Contains(out, "all-idle nudge held: "+v) {
			t.Errorf("frame lacks the line for %q:\n%s", v, out)
		}
	}
}
