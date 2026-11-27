package live

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// countingLoop is testLoop with a read that counts its calls.
func countingLoop(snap *board.Snapshot, out *bytes.Buffer) (*liveLoop, *int) {
	reads := 0
	l := testLoop(snap, nil, out)
	l.read = func() board.Snapshot { reads++; return *snap }
	return l, &reads
}

// TestLiveBlinkFlipsTheGreenDot: with an on-time watchdog each blink flips the
// dot between "○" and "●" and draws the frame again without reading the
// snapshot.
func TestLiveBlinkFlipsTheGreenDot(t *testing.T) {
	snap := frameSnapshot()
	snap.WatchdogState = watchdogstate.WatchdogState{LockHeld: true, HasHeartbeat: true, Last: frameNow().Add(-5 * time.Second)}
	var out bytes.Buffer
	l, reads := countingLoop(&snap, &out)

	l.blink()
	if !l.v.Blink || !strings.Contains(out.String(), "🐕 ○") {
		t.Fatalf("first blink: Blink %v, frame without the off phase:\n%s", l.v.Blink, out.String())
	}
	out.Reset()
	l.blink()
	if l.v.Blink || !strings.Contains(out.String(), "🐕 ●") || strings.Contains(out.String(), "🐕 ○") {
		t.Fatalf("second blink: Blink %v, frame without the on phase:\n%s", l.v.Blink, out.String())
	}
	if *reads != 0 {
		t.Errorf("blink read the snapshot %d times, want none", *reads)
	}
}

// TestLiveBlinkHoldsASteadyDot: a late, stale or stopped watchdog does not
// blink: blink draws nothing and leaves the phase on.
func TestLiveBlinkHoldsASteadyDot(t *testing.T) {
	for name, w := range map[string]watchdogstate.WatchdogState{
		"late":    {LockHeld: true, HasHeartbeat: true, Last: frameNow().Add(-2 * time.Minute)},
		"no beat": {LockHeld: true},
		"stale":   {LockHeld: true, HasHeartbeat: true, Stale: true, Last: frameNow().Add(-11 * time.Minute)},
		"stopped": {},
	} {
		snap := frameSnapshot()
		snap.WatchdogState = w
		var out bytes.Buffer
		l, _ := countingLoop(&snap, &out)
		l.v.Blink = true
		l.blink()
		if l.v.Blink || out.Len() != 0 {
			t.Errorf("%s: Blink %v, %d bytes drawn; want the phase on and nothing drawn", name, l.v.Blink, out.Len())
		}
	}
}
