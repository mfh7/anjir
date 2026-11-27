package seat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// markAt records a manager wait-until mark at base plus d with text.
func (f *jobFixture) markAt(d time.Duration, text string) string {
	value := board.WaitUntilValue(f.base.Add(d), text)
	f.settings.values[board.WaitUntilKey("manager")] = value
	return value
}

// wakeTick runs ObserveWake once at the fixture clock.
func (f *jobFixture) wakeTick() []string {
	var warnings []string
	f.obs.ObserveWake(context.Background(), f.clock.Now(), &warnings)
	return warnings
}

// withStatus is ps with its status set to status.
func withStatus(ps herdr.PaneSession, status string) herdr.PaneSession {
	ps.Status = status
	return ps
}

// wantWake is the exact line for a mark at base plus d with text.
func (f *jobFixture) wantWake(d time.Duration, text string) jobSend {
	return jobSend{pane: "p-manager", text: "anjir2: it is past " + f.base.Add(d).Local().Format("15:04") + ", the time you set with anjir2 wait --until: " + text + "; do it now, or set a new wait."}
}

// TestWakeTypesOnceAtTheMark: nothing before the mark's time; at it, one exact
// line into the manager pane and the woken value stored; nothing after.
func TestWakeTypesOnceAtTheMark(t *testing.T) {
	f := newJobFixture(t)
	value := f.markAt(10*time.Minute, "check the FED run")
	f.at(9*time.Minute + 59*time.Second)
	f.wakeTick()
	if len(f.jp.prompted) != 0 {
		t.Fatalf("typed before the mark: %v", f.jp.prompted)
	}
	f.at(10 * time.Minute)
	f.wakeTick()
	if want := f.wantWake(10*time.Minute, "check the FED run"); len(f.jp.prompted) != 1 || f.jp.prompted[0] != want {
		t.Fatalf("typed = %+v, want one %+v", f.jp.prompted, want)
	}
	if got := f.settings.values[WokenKey("manager")]; got != value {
		t.Fatalf("woken-until = %q, want %q", got, value)
	}
	f.at(11 * time.Minute)
	f.wakeTick()
	if len(f.jp.prompted) != 1 {
		t.Fatalf("typed again: %v", f.jp.prompted)
	}
}

// TestWakeWaitsForIdlePane: a working pane and a missing pane send nothing and
// store nothing; the first tick with an idle pane sends the line, still naming
// the mark's own time. The input line is not read here: the typing path queues
// over a draft (herdr.Owned).
func TestWakeWaitsForIdlePane(t *testing.T) {
	f := newJobFixture(t)
	f.markAt(10*time.Minute, "check the FED run")
	f.at(10 * time.Minute)
	f.panes.sessions["p-manager"] = withStatus(f.panes.sessions["p-manager"], "working")
	f.wakeTick()
	idle := f.panes.sessions["p-manager"]
	f.panes.sessions["p-manager"] = herdr.PaneSession{}
	f.wakeTick()
	if len(f.jp.prompted) != 0 || f.settings.values[WokenKey("manager")] != "" {
		t.Fatalf("typed %v, woken %q; want nothing", f.jp.prompted, f.settings.values[WokenKey("manager")])
	}
	f.panes.sessions["p-manager"] = withStatus(idle, "idle")
	f.free = false
	f.at(40 * time.Minute)
	f.wakeTick()
	if want := f.wantWake(10*time.Minute, "check the FED run"); len(f.jp.prompted) != 1 || f.jp.prompted[0] != want {
		t.Fatalf("typed = %+v, want one %+v", f.jp.prompted, want)
	}
}

// TestWakeCutsLongStep: a step longer than wakeStepRunes is cut to that many
// runes in the line.
func TestWakeCutsLongStep(t *testing.T) {
	f := newJobFixture(t)
	long := strings.Repeat("é", 400)
	f.markAt(10*time.Minute, long)
	f.at(10 * time.Minute)
	f.wakeTick()
	if want := f.wantWake(10*time.Minute, strings.Repeat("é", 300)); len(f.jp.prompted) != 1 || f.jp.prompted[0] != want {
		t.Fatalf("typed = %+v, want one %+v", f.jp.prompted, want)
	}
}

// TestWakeNewMarkWakesAgain: after one wake, a new mark wakes again at its own time.
func TestWakeNewMarkWakesAgain(t *testing.T) {
	f := newJobFixture(t)
	f.markAt(10*time.Minute, "step one")
	f.at(10 * time.Minute)
	f.wakeTick()
	f.markAt(30*time.Minute, "step two")
	f.at(20 * time.Minute)
	f.wakeTick()
	f.at(30 * time.Minute)
	f.wakeTick()
	if want := f.wantWake(30*time.Minute, "step two"); len(f.jp.prompted) != 2 || f.jp.prompted[1] != want {
		t.Fatalf("typed = %+v, want the second %+v", f.jp.prompted, want)
	}
}

// TestWakeSurvivesRestart: a mark already woken (stored) types nothing in a new
// observer, as after a watchdog restart.
func TestWakeSurvivesRestart(t *testing.T) {
	f := newJobFixture(t)
	value := f.markAt(10*time.Minute, "step one")
	f.settings.values[WokenKey("manager")] = value
	f.at(15 * time.Minute)
	f.wakeTick()
	if len(f.jp.prompted) != 0 {
		t.Fatalf("typed %v after a restart, want nothing", f.jp.prompted)
	}
}

// TestWakeIgnoresEmptyAndMalformedMarks: no mark, an empty one, one that does
// not parse and one whose step is only blanks send nothing and write nothing.
func TestWakeIgnoresEmptyAndMalformedMarks(t *testing.T) {
	for _, value := range []string{"", "notanumber|step", "1700000000|", "1700000000", "1700000000|   "} {
		f := newJobFixture(t)
		if value != "" {
			f.settings.values[board.WaitUntilKey("manager")] = value
		}
		f.at(24 * time.Hour)
		f.wakeTick()
		if len(f.jp.prompted) != 0 || len(f.settings.writes) != 0 {
			t.Fatalf("mark %q: typed %v, writes %v; want nothing", value, f.jp.prompted, f.settings.writes)
		}
	}
}

// TestWakeFailedTypingStoresNothing: a failed typing is a warning and stores no
// woken value, so the next tick types the line.
func TestWakeFailedTypingStoresNothing(t *testing.T) {
	f := newJobFixture(t)
	f.markAt(10*time.Minute, "step one")
	f.at(10 * time.Minute)
	f.jp.promptErr = errors.New("herdr: pane gone")
	if w := f.wakeTick(); len(w) != 1 {
		t.Fatalf("warnings = %v, want one", w)
	}
	if got := f.settings.values[WokenKey("manager")]; got != "" {
		t.Fatalf("woken-until = %q after a failed typing, want empty", got)
	}
	f.jp.promptErr = nil
	f.at(10*time.Minute + 30*time.Second)
	f.wakeTick()
	if len(f.jp.prompted) != 1 {
		t.Fatalf("typed = %v, want one on the retry", f.jp.prompted)
	}
}
