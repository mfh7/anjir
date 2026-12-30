package board

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

func TestWaitValueRoundTrip(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	at := time.Unix(1700000000, 0)
	task, got, text, ok := ParseWait(WaitValue("T-5", at, "merge | then test"))
	if !ok || task != "T-5" || !got.Equal(at) || text != "merge | then test" {
		t.Errorf("parsed %q %v %q %v", task, got, text, ok)
	}
	for _, bad := range []string{"", "T-5", "T-5|x|y", "|1|y"} {
		if _, _, _, ok := ParseWait(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestManagerLines(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	at := time.Unix(1700000000, 0)
	want := "waiting: T-5 (recorded " + at.Local().Format("15:04") + "): review it"
	if got := WaitLine("T-5", at, "review it"); got != want {
		t.Errorf("WaitLine = %q, want %q", got, want)
	}
	if got := BackgroundWaitLine("go test"); got != "waiting: background go test" {
		t.Errorf("BackgroundWaitLine = %q", got)
	}
	s := heldSettings{watchdogstate.ManagerWaitKey: NoReasonLine}
	if st := watchdogstate.ReadWatchdogAlive(s, timeNowForTest(), 0, func(int) bool { return false }); st.ManagerWait != "idle, no recorded reason" {
		t.Errorf("ManagerWait = %q", st.ManagerWait)
	}
}

func TestWaitUntilValueRoundTrip(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	at := time.Unix(1700000000, 0)
	until, text, ok := ParseWaitUntil(WaitUntilValue(at, "reset | then retest"))
	if !ok || !until.Equal(at) || text != "reset | then retest" {
		t.Errorf("parsed %v %q %v", until, text, ok)
	}
	for _, bad := range []string{"", "x", "12|", "abc|t"} {
		if _, _, ok := ParseWaitUntil(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}
