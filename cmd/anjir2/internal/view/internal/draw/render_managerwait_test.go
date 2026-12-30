package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRenderShowsManagerWaitLine: the frame carries the manager line while the
// watchdog state has one.
func TestRenderShowsManagerWaitLine(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	s, now := fixture()
	for _, v := range []string{"idle, no recorded reason", "waiting: T-3 (recorded 10:02): merge it"} {
		s.WatchdogState.ManagerWait = v
		if out := Render(s, 100, 40, now, false); !strings.Contains(out, v) {
			t.Errorf("frame lacks %q:\n%s", v, out)
		}
	}
}
