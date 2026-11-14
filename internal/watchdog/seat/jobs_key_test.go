package seat

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeJobRows records every ledger row the observer writes. err fails each write;
// attempts counts the writes tried, failed or not.
type fakeJobRows struct {
	rows     []jobSend
	attempts int
	err      error
}

// AddEvent records one row. The row's task and kind are stored as "task|kind", so
// a taskless escalate reads "|escalate".
func (r *fakeJobRows) AddEvent(task, kind, line string) error {
	r.attempts++
	if r.err != nil {
		return r.err
	}
	r.rows = append(r.rows, jobSend{pane: task + "|" + kind, text: line})
	return nil
}

// tickAt moves the clock to base plus d, sets the tree with the job of pid 950
// started started (relative to base), and ticks once.
func tickAt(t *testing.T, f *jobFixture, d time.Duration, started time.Duration) seatTick {
	t.Helper()
	f.clock.now = f.base.Add(d)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: snapCmd, started: f.base.Add(started)})
	return f.tick(t)
}

// TestRoundingFlipKeepsOneMark: the same job whose computed start flips across a
// rounding boundary on every tick (its now has fractional seconds, its etime whole
// ones) keeps ONE mark, with its original key, across 70 consecutive 30-second
// ticks; the notice arrives at 30 minutes without CPU growth and the escalate 30
// minutes after it.
func TestRoundingFlipKeepsOneMark(t *testing.T) {
	f := newJobFixture(t)
	f.rows = &fakeJobRows{}
	f.obs.jobRows = f.rows
	origin := f.base.Add(-5 * time.Minute)
	want := jobKey{seat: "manager", pid: 950, started: origin}

	for i := 0; i <= 130; i++ {
		// now = T+0.4s on even ticks and T+0.9s on odd ones: the computed start
		// (now minus the whole-second etime) rounds to a different second on each.
		frac := 400 * time.Millisecond
		if i%2 == 1 {
			frac = 900 * time.Millisecond
		}
		f.clock.now = f.base.Add(time.Duration(30*i)*time.Second + frac)
		f.setTree(f.job(950, 0))
		f.tick(t)

		if len(f.obs.jobs) != 1 {
			t.Fatalf("tick %d: jobs = %d, want one mark", i, len(f.obs.jobs))
		}
		m, ok := f.obs.jobs[want]
		if !ok {
			t.Fatalf("tick %d: no mark under the original key %+v; keys %v", i, want, f.obs.jobs)
		}
		if !m.lastProgress.Equal(f.base.Add(400 * time.Millisecond)) {
			t.Fatalf("tick %d: lastProgress = %v, want the first sight (progress clock not reset)", i, m.lastProgress)
		}
		if i == 59 && len(f.jp.prompted) != 0 {
			t.Fatalf("notice before 30 minutes: %+v", f.jp.prompted)
		}
		if i == 60 && len(f.jp.prompted) != 1 {
			t.Fatalf("tick 60 (30 minutes): notices = %d, want one", len(f.jp.prompted))
		}
		if i == 119 && len(f.jp.notified) != 0 {
			t.Fatalf("escalate before 30 minutes after the notice: %+v", f.jp.notified)
		}
		if i == 120 && len(f.jp.notified) != 1 {
			t.Fatalf("tick 120 (60 minutes): escalates = %d, want one", len(f.jp.notified))
		}
	}
	if len(f.jp.prompted) != 1 || len(f.jp.notified) != 1 {
		t.Fatalf("notices = %d, escalates = %d; want one each", len(f.jp.prompted), len(f.jp.notified))
	}
}

// TestStartTwoSecondsAwayIsSameJob: a start 2 seconds from the mark's is the same
// job: the key keeps the original start and the clock is not reset.
func TestStartTwoSecondsAwayIsSameJob(t *testing.T) {
	f := newJobFixture(t)
	tickAt(t, f, 0, -5*time.Minute)
	tickAt(t, f, 25*time.Minute, -298*time.Second)
	if len(f.obs.jobs) != 1 {
		t.Fatalf("jobs = %d, want the same job's one mark", len(f.obs.jobs))
	}
	if _, ok := f.obs.jobs[f.jobKeyOf(950)]; !ok {
		t.Fatalf("keys = %v, want the original start kept", f.obs.jobs)
	}
	tickAt(t, f, 30*time.Minute, -298*time.Second)
	if len(f.jp.prompted) != 1 {
		t.Fatalf("notices = %d at 30 minutes, want the one notice of the unchanged clock", len(f.jp.prompted))
	}
}

// TestStartThreeSecondsAwayIsNewJob: a start 3 seconds from the mark's is another
// job (pid reuse): the old mark is forgotten and the new one has its own clock, so
// the old clock's notice at 30 minutes never comes.
func TestStartThreeSecondsAwayIsNewJob(t *testing.T) {
	f := newJobFixture(t)
	tickAt(t, f, 0, -5*time.Minute)
	tickAt(t, f, 25*time.Minute, -297*time.Second)
	if len(f.obs.jobs) != 1 {
		t.Fatalf("jobs = %d, want the old mark gone and one new", len(f.obs.jobs))
	}
	newKey := jobKey{seat: "manager", pid: 950, started: f.base.Add(-297 * time.Second)}
	m, ok := f.obs.jobs[newKey]
	if !ok || !m.lastProgress.Equal(f.base.Add(25*time.Minute)) {
		t.Fatalf("keys = %v; want the new job's mark with its clock at 25 minutes", f.obs.jobs)
	}

	tickAt(t, f, 31*time.Minute, -297*time.Second)
	if len(f.jp.prompted) != 0 {
		t.Fatalf("notice at 31 minutes %+v; the old clock must not notice the new job", f.jp.prompted)
	}
	tickAt(t, f, 55*time.Minute, -297*time.Second)
	if len(f.jp.prompted) != 1 {
		t.Fatalf("notices = %d at 55 minutes, want the new job's own notice", len(f.jp.prompted))
	}
}

// TestEscalateWritesOneTasklessRow: the escalate goes to the manager pane and
// writes exactly one taskless escalate row that names the seat, the pid and the
// command cut to 120 runes; later ticks write no more rows.
func TestEscalateWritesOneTasklessRow(t *testing.T) {
	f := newJobFixture(t)
	f.rows = &fakeJobRows{}
	f.obs.jobRows = f.rows
	cmd := "sleep " + strings.Repeat("é", 150) + " /shell-snapshots/x"
	entry := jobEntry{pid: 950, ppid: 900, cmd: cmd, started: f.base.Add(-5 * time.Minute)}
	for _, d := range []time.Duration{0, 30, 45, 60, 75, 90} {
		f.clock.now = f.base.Add(d * time.Minute)
		f.setTree(entry)
		f.tick(t)
	}
	cut := "sleep " + strings.Repeat("é", 114)
	body := "background job 950 of the manager seat has made no progress for 1h0m0s: " + cut + "; stop it or say it is still needed"
	if len(f.jp.notified) != 1 || f.jp.notified[0].text != "anjir2: needs you: "+body {
		t.Fatalf("manager lines = %+v, want one with the same facts", f.jp.notified)
	}
	if len(f.rows.rows) != 1 || f.rows.rows[0].pane != "|escalate" || f.rows.rows[0].text != "needs you: "+body {
		t.Fatalf("rows = %+v, want exactly one taskless escalate row", f.rows.rows)
	}
	if f.rows.attempts != 1 {
		t.Fatalf("row writes = %d, want one", f.rows.attempts)
	}
}

// TestFailedRowWriteWarnsManagerStillToldNoRepeat: a row that fails to write gives
// a warning, the manager line is still sent, and no later tick repeats either.
func TestFailedRowWriteWarnsManagerStillToldNoRepeat(t *testing.T) {
	f := newJobFixture(t)
	f.rows = &fakeJobRows{err: errors.New("ledger: database is locked")}
	f.obs.jobRows = f.rows
	f.setTree(f.job(950, 0))
	f.tick(t)
	var escalateWarnings []string
	for _, d := range []time.Duration{30, 60, 75, 90} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, 0))
		res := f.tick(t)
		if d == 60 {
			escalateWarnings = res.Warnings
		}
	}
	if len(f.jp.notified) != 1 {
		t.Fatalf("manager lines = %d, want one despite the failed row", len(f.jp.notified))
	}
	if !strings.Contains(strings.Join(escalateWarnings, "\n"), "escalate row") {
		t.Fatalf("warnings at 60 minutes = %v, want the failed row", escalateWarnings)
	}
	if f.rows.attempts != 1 {
		t.Fatalf("row writes = %d, want one attempt and no repeat", f.rows.attempts)
	}
}

// TestFailedManagerLineWritesNoRowThenRetriesAlone: a manager line that fails
// writes no row and stores no mark, so the next tick sends the line and writes the
// one row.
func TestFailedManagerLineWritesNoRowThenRetriesAlone(t *testing.T) {
	f := newJobFixture(t)
	f.rows = &fakeJobRows{}
	f.obs.jobRows = f.rows
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.jp.notifyErr = errors.New("herdr: send failed")
	f.at(60 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if f.rows.attempts != 0 || len(f.jp.notified) != 0 {
		t.Fatalf("rows = %d, lines = %d; want none after a failed line", f.rows.attempts, len(f.jp.notified))
	}

	f.jp.notifyErr = nil
	f.at(61 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if f.rows.attempts != 1 || len(f.jp.notified) != 1 || len(f.rows.rows) != 1 {
		t.Fatalf("after retry: row writes = %d, lines = %d; want one each", f.rows.attempts, len(f.jp.notified))
	}
}
