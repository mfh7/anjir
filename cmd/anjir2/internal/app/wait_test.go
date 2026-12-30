package app

import (
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestWaitRecordsOpenTaskOnly: the wait is stored for an open task and refused
// for a blank text, an unknown task and a closed one.
func TestWaitRecordsOpenTaskOnly(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := l.NewTask("t", "one-shot", "b"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetStatus("T-2", "done"); err != nil {
		t.Fatal(err)
	}
	l.Close()
	waitLiveWatchdog(t, repo)

	a := New(Opts{Alive: ownerAlive})
	line, err := a.Wait(repo, "T-1", "  review\nit ")
	if err != nil || !strings.HasPrefix(line, "recorded: waiting for T-1 at ") || !strings.HasSuffix(line, ": review it") {
		t.Fatalf("line %q err %v", line, err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, ok, _ := l.Setting(board.WaitKey("manager"))
		task, _, text, parsed := board.ParseWait(v)
		if !ok || !parsed || task != "T-1" || text != "review it" {
			t.Errorf("stored %q", v)
		}
	})
	for _, c := range []struct{ task, text, want string }{
		{"T-1", " \n", "blank"}, {"T-9", "x", "unknown task"}, {"T-2", "x", "not open"},
	} {
		if _, err := a.Wait(repo, c.task, c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", c.task, err, c.want)
		}
	}
}

func TestNextClockTime(t *testing.T) {
	zone := time.FixedZone("X", 7*3600)
	now := time.Date(2026, 11, 16, 10, 30, 0, 0, zone)
	for _, c := range []struct {
		hhmm string
		want time.Time
	}{
		{"11:00", time.Date(2026, 11, 16, 11, 0, 0, 0, zone)},
		{"10:30", time.Date(2026, 11, 17, 10, 30, 0, 0, zone)},
		{"09:00", time.Date(2026, 11, 17, 9, 0, 0, 0, zone)},
		{"23:59", time.Date(2026, 11, 16, 23, 59, 0, 0, zone)},
	} {
		got, err := nextClock(now, c.hhmm)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("%q: got %v, %v; want %v", c.hhmm, got, err, c.want)
		}
	}
	for _, bad := range []string{"24:00", "9:00", "10:5", "ab:cd", ""} {
		if _, err := nextClock(now, bad); err == nil || err.Error() != "wait: --until wants HH:MM (00:00 to 23:59)" {
			t.Errorf("%q: err %v", bad, err)
		}
	}

	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		now  time.Time
		want time.Time
		diff time.Duration
	}{
		{"fall back", time.Date(2026, 10, 31, 10, 30, 0, 0, ny), time.Date(2026, 11, 1, 10, 0, 0, 0, ny), 24*time.Hour + 30*time.Minute},
		{"spring forward", time.Date(2026, 3, 7, 10, 30, 0, 0, ny), time.Date(2026, 3, 8, 10, 0, 0, 0, ny), 22*time.Hour + 30*time.Minute},
	} {
		got, err := nextClock(c.now, "10:00")
		if err != nil || !got.Equal(c.want) || got.Sub(c.now) != c.diff {
			t.Errorf("%s: got %v (%v after), %v; want %v (%v after)", c.name, got, got.Sub(c.now), err, c.want, c.diff)
		}
	}
}

func TestWaitUntilRecordsMark(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	waitLiveWatchdog(t, repo)

	a := New(Opts{Alive: ownerAlive})
	line, err := a.WaitUntil(repo, "14:00", "  waiting\nfor reset ")
	if err != nil || !strings.HasPrefix(line, "recorded: waiting until ") || !strings.HasSuffix(line, ": waiting for reset") {
		t.Fatalf("line %q err %v", line, err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, ok, _ := l.Setting(board.WaitUntilKey("manager"))
		until, text, parsed := board.ParseWaitUntil(v)
		if !ok || !parsed || until.IsZero() || text != "waiting for reset" {
			t.Errorf("stored %q", v)
		}
	})
	if _, err := a.WaitUntil(repo, "14:00", " \n"); err == nil || !strings.Contains(err.Error(), "blank") {
		t.Errorf("blank text: err %v", err)
	}
}

// TestWaitAcceptsAReadyTask: a ready task waits for its apply and is not
// finished, so the manager may record a wait for it; a done task is refused.
func TestWaitAcceptsAReadyTask(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := l.NewTask("t", "one-shot", "b"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetStatus("T-1", "ready"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus("T-2", "done"); err != nil {
		t.Fatal(err)
	}
	l.Close()
	waitLiveWatchdog(t, repo)

	a := New(Opts{Alive: ownerAlive})
	line, err := a.Wait(repo, "T-1", " apply it ")
	if err != nil || !strings.HasPrefix(line, "recorded: waiting for T-1 at ") || !strings.HasSuffix(line, ": apply it") {
		t.Fatalf("line %q err %v", line, err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, ok, _ := l.Setting(board.WaitKey("manager"))
		task, _, text, parsed := board.ParseWait(v)
		if !ok || !parsed || task != "T-1" || text != "apply it" {
			t.Errorf("stored %q", v)
		}
	})
	if _, err := a.Wait(repo, "T-2", "x"); err == nil || !strings.Contains(err.Error(), "not open") {
		t.Errorf("done task: err %v, want not open", err)
	}
}

// waitLiveWatchdog stores a lock claim of ownerLivePID that lapses in an hour
// in repo's ledger, so a wait whose App has Alive: ownerAlive sees a live
// watchdog.
func waitLiveWatchdog(t *testing.T, repo string) {
	t.Helper()
	withLedger(t, repo, func(l *ledger.Ledger) {
		if err := l.SetSetting("watchdog.lock", lockValue(time.Now().Add(time.Hour), ownerLivePID)); err != nil {
			t.Fatal(err)
		}
	})
}

// TestWaitWarnsWhenNoWatchdogRuns: both wait forms record their mark as before
// and add the one unread line when no live watchdog holds the lock (no claim, a
// lapsed claim, the claim of a dead pid, a claim whose pid does not parse, a
// failed read); with a live watchdog the output is the one recorded line. The
// expected recorded line is built from the stored mark, not from the output.
func TestWaitWarnsWhenNoWatchdogRuns(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	const unread = "\nwatchdog: not running, so nothing wakes you on this mark; start it with anjir2 watchdog"
	for _, c := range []struct {
		name string
		lock string
		warn bool
	}{
		{"no claim", "", true},
		{"lapsed claim", lockValue(time.Now().Add(-time.Hour), ownerLivePID), true},
		{"claim of a dead pid", lockValue(time.Now().Add(time.Hour), ownerLivePID+1), true},
		{"claim whose pid does not parse", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10) + ":not-a-pid:token", true},
		{"live claim", lockValue(time.Now().Add(time.Hour), ownerLivePID), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := t.TempDir()
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := l.NewTask("t", "one-shot", "b"); err != nil {
				t.Fatal(err)
			}
			if c.lock != "" {
				if err := l.SetSetting("watchdog.lock", c.lock); err != nil {
					t.Fatal(err)
				}
			}
			l.Close()

			a := New(Opts{Alive: ownerAlive})
			task, err := a.Wait(repo, "T-1", "review it")
			if err != nil {
				t.Fatal(err)
			}
			until, err := a.WaitUntil(repo, "14:00", "reset")
			if err != nil {
				t.Fatal(err)
			}
			tail := ""
			if c.warn {
				tail = unread
			}
			withLedger(t, repo, func(l *ledger.Ledger) {
				v, _, _ := l.Setting(board.WaitKey("manager"))
				id, at, text, ok := board.ParseWait(v)
				if !ok || id != "T-1" || text != "review it" {
					t.Fatalf("wait mark %q", v)
				}
				if want := "recorded: waiting for T-1 at " + at.Local().Format("15:04") + ": review it" + tail; task != want {
					t.Errorf("wait output %q, want %q", task, want)
				}
				v, _, _ = l.Setting(board.WaitUntilKey("manager"))
				at, text, ok = board.ParseWaitUntil(v)
				if !ok || text != "reset" {
					t.Fatalf("wait-until mark %q", v)
				}
				if want := "recorded: waiting until " + at.Local().Format("15:04") + ": reset" + tail; until != want {
					t.Errorf("wait-until output %q, want %q", until, want)
				}
			})
		})
	}

	// A read that fails counts as no watchdog.
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("watchdog.lock", lockValue(time.Now().Add(time.Hour), ownerLivePID)); err != nil {
		t.Fatal(err)
	}
	l.Close()
	if got := New(Opts{Alive: ownerAlive}).unreadNote(l); got != unread {
		t.Errorf("failed read: %q, want %q", got, unread)
	}
}

// TestWaitRefusalNamesTheWay: a wait on a stopped task names the commands that
// fit it, and one on an unknown task names the ledger that was read (GitHub
// issue #51).
func TestWaitRefusalNamesTheWay(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	withLedger(t, repo, func(l *ledger.Ledger) {
		if _, err := l.NewTask("t", "one-shot", "b"); err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus("T-1", "stopped"); err != nil {
			t.Fatal(err)
		}
	})
	a := New(Opts{Alive: ownerAlive})
	for task, want := range map[string]string{
		"T-1": `wait: T-1 is stopped, not open; if it waits for the user, record that with anjir2 decision add "<question>" --open --task T-1, else continue or close it`,
		"T-9": "wait: unknown task T-9 in the ledger of " + repo + "; anjir2 ls lists its tasks",
	} {
		if _, err := a.Wait(repo, task, "x"); err == nil || err.Error() != want {
			t.Errorf("Wait(%s) = %v, want %q", task, err, want)
		}
	}
}
