package live

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"
)

// TestPaintFramesTheRedraw: a redraw starts at the home position, ends by
// clearing the rest of the screen, and erases each line but the last.
func TestPaintFramesTheRedraw(t *testing.T) {
	p := paintView(loadFrame(t.TempDir(), nil, nil), draw.View{}, 80, 24, time.Date(2026, 11, 10, 14, 5, 9, 0, time.UTC), false)
	if !strings.HasPrefix(p, "\x1b[H") || !strings.HasSuffix(p, "\x1b[K\x1b[J") {
		t.Errorf("redraw not framed by home and clear: %q", p)
	}
	if n := strings.Count(p, "\x1b[K\n"); n != 4 {
		t.Errorf("line separators = %d, want 4 for the five-line empty frame (its watchdog line)", n)
	}
	if !strings.Contains(p, "watchdog: not running") {
		t.Errorf("empty repository frame lacks its watchdog line: %q", p)
	}
	if !strings.Contains(p, "no anjir2 tasks yet") {
		t.Errorf("empty repository frame lacks its message: %q", p)
	}
}
