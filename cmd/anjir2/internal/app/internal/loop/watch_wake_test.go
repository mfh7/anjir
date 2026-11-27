package loop

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/internal/board"
)

// TestTickWakesManagerAtWaitUntil: a watchdog tick at the time of a manager
// wait-until mark types the wake line into the manager pane once.
func TestTickWakesManagerAtWaitUntil(t *testing.T) {
	f := newJobFixture(t)
	until := f.base.Add(10 * time.Minute)
	f.settings.values[board.WaitUntilKey("manager")] = board.WaitUntilValue(until, "check the FED run")
	f.setTree()
	f.tick(t)
	if len(f.jp.prompted) != 0 {
		t.Fatalf("typed before the mark: %v", f.jp.prompted)
	}
	f.at(10 * time.Minute)
	f.setTree()
	f.tick(t)
	f.at(10*time.Minute + 30*time.Second)
	f.setTree()
	f.tick(t)
	want := jobSend{pane: "p-manager", text: seat.WakeText(until, "check the FED run")}
	if len(f.jp.prompted) != 1 || f.jp.prompted[0] != want {
		t.Fatalf("typed = %+v, want one %+v", f.jp.prompted, want)
	}
}
