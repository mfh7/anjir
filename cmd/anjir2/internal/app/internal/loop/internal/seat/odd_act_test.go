package seat

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// The odd action of the seat panes (DEGEN1c2): one notice per sighting, one row,
// and for O1 and O2 an Escape only on a clear input line. Every screen here is a
// real Claude screen from testdata and the guard is the real InputClear, so U-3
// is pinned on the screens the job notices read.

// oddRead is one screen read of the input-line guard.
type oddRead struct {
	pane  string
	lines int
}

// oddPanes is the pane client of the odd action: one screen per pane, a read and
// an interrupt error per pane, the panes it read and interrupted, and the calls
// in the order log.
type oddPanes struct {
	screens     map[string]string
	readErr     map[string]error
	intErr      map[string]error
	reads       []oddRead
	interrupted []string
	order       *[]string
}

func (p *oddPanes) ReadANSI(_ context.Context, pane string, lines int) (string, error) {
	*p.order = append(*p.order, "read")
	p.reads = append(p.reads, oddRead{pane: pane, lines: lines})
	if err := p.readErr[pane]; err != nil {
		return "", err
	}
	return p.screens[pane], nil
}

func (p *oddPanes) Interrupt(_ context.Context, pane string) error {
	*p.order = append(*p.order, "interrupt")
	if err := p.intErr[pane]; err != nil {
		return err
	}
	p.interrupted = append(p.interrupted, pane)
	return nil
}

// oddRun is the notify runner: each run in the order log, with its argv and
// environment, and err fails every run.
type oddRun struct {
	calls []notifyCall
	err   error
	order *[]string
}

func (n *oddRun) run(_ context.Context, argv, env []string) error {
	*n.order = append(*n.order, "notify")
	n.calls = append(n.calls, notifyCall{
		argv: append([]string(nil), argv...),
		env:  append([]string(nil), env...),
	})
	return n.err
}

// oddRows is the rows recorder with the order log: a row write is recorded in the
// same log as the notify run and the pane calls.
type oddRows struct {
	*fakeJobRows
	order *[]string
}

func (r oddRows) AddEvent(task, kind, line string) error {
	*r.order = append(*r.order, "row")
	return r.fakeJobRows.AddEvent(task, kind, line)
}

// oddActFixture is one seat observer wired for the odd action: both seat panes
// set, a rows recorder, a notify runner, the pane client and one order log
// shared by all three.
type oddActFixture struct {
	panes    *oddPanes
	settings *fakeSeatSettings
	rows     *fakeJobRows
	run      *oddRun
	obs      *Seats
	now      time.Time
	warnings []string
	order    []string
}

func newOddActFixture(t *testing.T, dryRunMarker string) *oddActFixture {
	t.Helper()
	f := &oddActFixture{
		rows: &fakeJobRows{},
		now:  time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC),
	}
	f.panes = &oddPanes{
		screens: map[string]string{},
		readErr: map[string]error{},
		intErr:  map[string]error{},
		order:   &f.order,
	}
	f.run = &oddRun{order: &f.order}
	f.settings = &fakeSeatSettings{values: map[string]string{
		managerPaneKeyForTest:   "p-manager",
		architectPaneKeyForTest: "p-architect",
	}}
	f.obs = New(Config{
		Settings: f.settings,
		Seats:    DefaultSeats("manager", managerPaneKeyForTest, "architect", architectPaneKeyForTest),
		Rows:     oddRows{fakeJobRows: f.rows, order: &f.order},
	})
	f.obs.WithNotify("notify-tool", f.run.run)
	f.obs.WithOdd(f.panes, nil, dryRunMarker)
	return f
}

// act runs one ActOdd step with the given notices.
func (f *oddActFixture) act(notices ...OddNotice) {
	f.obs.ActOdd(context.Background(), f.now, notices, &f.warnings)
}

// want pins the panes that got a key, in order, and the one row written.
func (f *oddActFixture) want(t *testing.T, row string, interrupts ...string) {
	t.Helper()
	if strings.Join(f.panes.interrupted, "|") != strings.Join(interrupts, "|") {
		t.Fatalf("interrupts = %v, want %v", f.panes.interrupted, interrupts)
	}
	got := make([]string, 0, len(f.rows.rows))
	for _, r := range f.rows.rows {
		got = append(got, r.pane+" "+r.text)
	}
	if strings.Join(got, "\n") != row {
		t.Fatalf("rows = %q, want %q", got, row)
	}
}

// wantNoReads pins that the decision read no screen.
func (f *oddActFixture) wantNoReads(t *testing.T) {
	t.Helper()
	if len(f.panes.reads) != 0 {
		t.Fatalf("reads = %v, want none", f.panes.reads)
	}
}

// wantNotifyRuns pins how often the notify command ran.
func (f *oddActFixture) wantNotifyRuns(t *testing.T, n int) {
	t.Helper()
	if len(f.run.calls) != n {
		t.Fatalf("notify runs = %d, want %d", len(f.run.calls), n)
	}
}

// oddNotice is one sighting as the loop hands it over.
func oddNotice(seat, pane, kind, what string, mayInterrupt bool) OddNotice {
	return OddNotice{
		Seat:         seat,
		Pane:         pane,
		Kind:         kind,
		What:         what,
		Mark:         "odd-output " + pane + " " + kind + ": " + what,
		MayInterrupt: mayInterrupt,
	}
}

// managerNotice is the manager's O1 sighting, the one most tests act on.
func managerNotice() OddNotice {
	return oddNotice("manager", "p-manager", "O1", "degenerate output", true)
}

// managerRow is the odd row of the manager's O1 notice, given its outcome.
func managerRow(outcome string) string {
	return "|watchdog odd-output p-manager O1: degenerate output in the manager pane; " + outcome
}

// oddScreen reads one of the package's real Claude screens.
func oddScreen(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestActOddInterruptsOnEmptyLine pins the whole notice of an O1 sighting: one
// notify run, one screen read, one Escape on an empty input line, and one
// taskless watchdog row that names the seat and the outcome.
func TestActOddInterruptsOnEmptyLine(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
	f.act(managerNotice())

	f.want(t, managerRow("interrupted"), "p-manager")
	if len(f.panes.reads) != 1 || f.panes.reads[0] != (oddRead{pane: "p-manager", lines: guardLines}) {
		t.Fatalf("reads = %v, want one of p-manager with %d lines", f.panes.reads, guardLines)
	}
	f.wantNotifyRuns(t, 1)
	wantMsg := "anjir2: odd output in the manager pane (O1: degenerate output)"
	call := f.run.calls[0]
	if call.argv[0] != "notify-tool" || call.argv[len(call.argv)-1] != wantMsg {
		t.Fatalf("argv = %q, want the split notify_cmd and %q last", call.argv, wantMsg)
	}
	wantEnv := []string{"ANJIR2_NOTIFY_SEAT=manager", "ANJIR2_NOTIFY_MESSAGE=" + wantMsg}
	if strings.Join(call.env, "|") != strings.Join(wantEnv, "|") {
		t.Fatalf("env = %q, want %q", call.env, wantEnv)
	}
	if len(f.warnings) != 0 {
		t.Fatalf("warnings = %v, want none", f.warnings)
	}
}

// TestActOddDimSuggestionIsEmpty: a dim suggestion on the input line is not typed
// text, so the Escape goes (U-3, D-193).
func TestActOddDimSuggestionIsEmpty(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-dim-placeholder.ansi")
	f.act(managerNotice())
	f.want(t, managerRow("interrupted"), "p-manager")
}

// TestActOddTypedTextNoKey: a draft the user is typing keeps the pane, and the
// notice still runs.
func TestActOddTypedTextNoKey(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-draft.ansi")
	f.act(managerNotice())
	f.want(t, managerRow("input line not empty: not interrupted"))
	if len(f.panes.reads) != 1 {
		t.Fatalf("reads = %v, want the one read before the decision", f.panes.reads)
	}
	f.wantNotifyRuns(t, 1)
}

// TestActOddReadErrorNoKey: a screen that cannot be read is not empty, so it gets
// no key (D-610).
func TestActOddReadErrorNoKey(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.readErr["p-manager"] = errors.New("herdr down")
	f.act(managerNotice())
	f.want(t, managerRow("input line unreadable: not interrupted"))
}

// TestActOddFrozenNoticeOnly: O3 on a seat is a notice only, with no screen read
// and no key (D-623).
func TestActOddFrozenNoticeOnly(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-architect"] = oddScreen(t, "prompt-empty-working.ansi")
	f.act(oddNotice("architect", "p-architect", "O3", "frozen behind a timer", false))
	f.wantNoReads(t)
	f.want(t, "|watchdog odd-output p-architect O3: frozen behind a timer in the architect pane; frozen screen: notice only")
	f.wantNotifyRuns(t, 1)
}

// TestActOddDryRunNoKey: in dry-run mode the row is written and marked, and no
// screen is read and no key sent (D-629).
func TestActOddDryRunNoKey(t *testing.T) {
	f := newOddActFixture(t, " [dry-run]")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
	f.act(managerNotice())
	f.wantNoReads(t)
	f.want(t, managerRow("dry-run: not interrupted [dry-run]"))
	f.wantNotifyRuns(t, 1)
}

// TestActOddHeldSeatNoKey: a seat in a refresh hold gets no key, and a refresh
// state that cannot be read gets none either.
func TestActOddHeldSeatNoKey(t *testing.T) {
	t.Run("held for a refresh", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
		f.settings.values[seathold.StateKey("manager")] = seathold.StateWrapRequested
		f.settings.values[seathold.SinceKey("manager")] = f.now.Format(time.RFC3339Nano)
		f.act(managerNotice())
		f.wantNoReads(t)
		f.want(t, managerRow("seat held for a refresh: not interrupted"))
	})

	t.Run("refresh state unreadable", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
		f.obs.settings = &oddSettings{
			values: map[string]string{},
			errs:   map[string]error{seathold.StateKey("manager"): errors.New("boom")},
		}
		f.act(managerNotice())
		f.wantNoReads(t)
		f.want(t, managerRow("refresh state unreadable: not interrupted"))
	})
}

// TestActOddInterruptFailure: a failed key is a row, not an error of the tick.
func TestActOddInterruptFailure(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
	f.panes.intErr["p-manager"] = errors.New("boom")
	f.act(managerNotice())
	f.want(t, managerRow("interrupt failed: boom"))
}

// TestActOddWithoutClientOrNotify pins the off switches and the parts that may be
// missing: no pane client, no notify_cmd, a failing runner, no rows recorder and
// a notice with no pane.
func TestActOddWithoutClientOrNotify(t *testing.T) {
	t.Run("no pane client", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.obs.WithOdd(nil, nil, "")
		f.act(managerNotice())
		f.wantNoReads(t)
		f.want(t, managerRow("no pane client: not interrupted"))
	})

	t.Run("notify_cmd empty", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.obs.WithNotify("", f.run.run)
		f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
		f.act(managerNotice())
		f.wantNotifyRuns(t, 0)
		f.want(t, managerRow("interrupted"), "p-manager")
	})

	t.Run("notify failure writes one row", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.run.err = errors.New("exit status 3")
		f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
		f.act(managerNotice())
		if len(f.rows.rows) != 2 || f.rows.rows[0].text != "notify: manager command failed: exit status 3" {
			t.Fatalf("rows = %v, want the failed notify row first", f.rows.rows)
		}
	})

	t.Run("no rows recorder", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.obs.jobRows = nil
		f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
		f.act(managerNotice())
		if len(f.panes.interrupted) != 1 || len(f.warnings) != 0 {
			t.Fatalf("interrupts = %v, warnings = %v; want the key and no warning", f.panes.interrupted, f.warnings)
		}
	})

	t.Run("no pane named", func(t *testing.T) {
		f := newOddActFixture(t, "")
		f.act(oddNotice("manager", "", "O1", "degenerate output", true))
		f.wantNoReads(t)
		f.wantNotifyRuns(t, 0)
		if len(f.rows.rows) != 0 {
			t.Fatalf("rows = %v, want none", f.rows.rows)
		}
	})
}

// TestActOddRowWriteFailureIsWarning: a failed row write is one warning, and the
// key has already gone.
func TestActOddRowWriteFailureIsWarning(t *testing.T) {
	f := newOddActFixture(t, "")
	f.rows.err = errors.New("ledger closed")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
	f.act(managerNotice())
	if len(f.panes.interrupted) != 1 || len(f.warnings) != 1 || !strings.Contains(f.warnings[0], "ledger closed") {
		t.Fatalf("interrupts = %v, warnings = %v; want the key and the ledger error once", f.panes.interrupted, f.warnings)
	}
}

// TestActOddNoticeBeforeKey pins the order of one notice: the notify run, then the
// screen read, then the key, then the row (G3, G5).
func TestActOddNoticeBeforeKey(t *testing.T) {
	f := newOddActFixture(t, "")
	f.panes.screens["p-manager"] = oddScreen(t, "prompt-empty-working.ansi")
	f.act(managerNotice())
	want := []string{"notify", "read", "interrupt", "row"}
	if strings.Join(f.order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %v, want %v", f.order, want)
	}
}
