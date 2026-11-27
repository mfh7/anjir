package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// TestHeaderBlinkDrawsTheOffPhase: View.Blink turns an on-time watchdog's green
// "●" into "○" in the wide and the narrow header; without it, and for a late or
// stopped watchdog, the dot stays "●".
func TestHeaderBlinkDrawsTheOffPhase(t *testing.T) {
	now := wideNow()
	head := func(w watchdogstate.WatchdogState, width int, blink bool) string {
		s := wideSnapAt("96ad306", 7*time.Second, now)
		s.WatchdogState = w
		lines := strings.Split(RenderView(s, View{Blink: blink}, width, 40, now, false), "\n")
		return strings.Join(lines[:2], "\n")
	}
	onTime := wideSnapAt("96ad306", 7*time.Second, now).WatchdogState
	late := onTime
	late.Last = now.Add(-2 * time.Minute)
	for _, width := range []int{110, 60} {
		if got := head(onTime, width, true); !strings.Contains(got, "🐕 ○") {
			t.Errorf("%d columns, on time, blink: no off phase:\n%s", width, got)
		}
		if got := head(onTime, width, false); !strings.Contains(got, "🐕 ●") || strings.Contains(got, "🐕 ○") {
			t.Errorf("%d columns, on time, no blink: not a solid dot:\n%s", width, got)
		}
		if got := head(late, width, true); !strings.Contains(got, "🐕 ●") || strings.Contains(got, "🐕 ○") {
			t.Errorf("%d columns, late, blink: the dot blinks:\n%s", width, got)
		}
		if got := head(watchdogstate.WatchdogState{}, width, true); strings.Contains(got, "🐕 ○") {
			t.Errorf("%d columns, stopped, blink: the dot blinks:\n%s", width, got)
		}
	}
}
