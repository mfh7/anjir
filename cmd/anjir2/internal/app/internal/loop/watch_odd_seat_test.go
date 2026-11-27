package loop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/odd"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
)

// The odd check of the seat panes (D-563, DEGEN1c1): the observer runs the run
// panes' detector on the manager and the architect pane and reports what
// counted in TickResult.SeatOdd. What the observer then does with a sighting is
// pinned by TestObserverSeatOddActs (DEGEN1c2).

// oddSeatSettings is a seat settings fake for the odd check: values, and an
// error for a key. A test changes the values between ticks.
type oddSeatSettings struct {
	values map[string]string
	errs   map[string]error
}

func (f *oddSeatSettings) Setting(key string) (string, bool, error) {
	if err := f.errs[key]; err != nil {
		return "", false, err
	}
	v, ok := f.values[key]
	return v, ok, nil
}

func (f *oddSeatSettings) SetSetting(key, value string) error {
	f.values[key] = value
	return nil
}

// seatOddPanes is a PaneSource for the seat panes: a state and a tail per pane,
// an error per pane, and the number of reads, so a test can prove which pane was
// read and how often.
type seatOddPanes struct {
	states     map[string]PaneState
	tails      map[string]string
	stateErr   map[string]error
	tailErr    map[string]error
	stateCalls map[string]int
	tailCalls  map[string]int
}

func newSeatOddPanes() *seatOddPanes {
	return &seatOddPanes{
		states:     map[string]PaneState{},
		tails:      map[string]string{},
		stateErr:   map[string]error{},
		tailErr:    map[string]error{},
		stateCalls: map[string]int{},
		tailCalls:  map[string]int{},
	}
}

func (p *seatOddPanes) State(_ context.Context, pane string) (PaneState, error) {
	p.stateCalls[pane]++
	if err := p.stateErr[pane]; err != nil {
		return PaneState{}, err
	}
	return p.states[pane], nil
}

func (p *seatOddPanes) Tail(_ context.Context, pane string, _ int) (string, error) {
	p.tailCalls[pane]++
	if err := p.tailErr[pane]; err != nil {
		return "", err
	}
	return p.tails[pane], nil
}

// seatOddFixture is one observer with both seats set: the manager on p-manager
// and the architect on p-architect. Both panes are idle until a test says
// otherwise.
type seatOddFixture struct {
	clock    *jobClock
	panes    *seatOddPanes
	settings *oddSeatSettings
	obs      *Observer
}

func newSeatOddFixture(t *testing.T) *seatOddFixture {
	t.Helper()
	f := &seatOddFixture{
		clock: &jobClock{now: oddT0},
		panes: newSeatOddPanes(),
		settings: &oddSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
	}
	f.panes.states["p-manager"] = PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.panes.states["p-architect"] = PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.obs = NewObserver(modelRuns{}, f.panes, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, f.clock, 10*time.Minute)
	f.obs.seats = seat.New(seat.Config{
		Settings: f.settings,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
	})
	return f
}

// tick runs one observer tick and moves the clock 30 s on.
func (f *seatOddFixture) tick(t *testing.T) TickResult {
	t.Helper()
	res, err := f.obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	f.clock.now = f.clock.now.Add(30 * time.Second)
	return res
}

// TestObserverSeatOddFindsO1 pins the whole path: a working manager pane with a
// degenerate screen counts as O1 on the third tick, reported per seat, and the
// run report stays empty.
func TestObserverSeatOddFindsO1(t *testing.T) {
	f := newSeatOddFixture(t)
	f.panes.states["p-manager"] = PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p-manager"] = strings.Join(oddPunctuationLines(odd.TailLines), "\n")

	for i := 1; i <= 3; i++ {
		res := f.tick(t)
		if res.Odd != nil {
			t.Fatalf("tick %d: Odd = %v, want nil (no run)", i, res.Odd)
		}
		if i < 3 {
			if len(res.SeatOdd) != 0 {
				t.Fatalf("tick %d: SeatOdd = %v, want none", i, res.SeatOdd)
			}
			continue
		}
		want := SeatOddSighting{Seat: "manager", Pane: "p-manager", Kind: odd.Degenerate}
		if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
			t.Fatalf("tick 3: SeatOdd = %v, want [%v]", res.SeatOdd, want)
		}
	}
}

// TestObserverSeatOddReadsTailOnlyWhenWorking pins the reads: one State call per
// seat pane per tick, and a tail only for a pane that works.
func TestObserverSeatOddReadsTailOnlyWhenWorking(t *testing.T) {
	f := newSeatOddFixture(t)
	f.panes.states["p-architect"] = PaneState{Exists: true, HasAgent: true, Status: "blocked"}
	f.tick(t)
	for _, pane := range []string{"p-manager", "p-architect"} {
		if got := f.panes.stateCalls[pane]; got != 1 {
			t.Fatalf("State calls on %s = %d, want 1", pane, got)
		}
		if got := f.panes.tailCalls[pane]; got != 0 {
			t.Fatalf("Tail calls on %s = %d, want none for an idle or blocked seat", pane, got)
		}
	}

	f.panes.states["p-manager"] = PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.tick(t)
	if got := f.panes.stateCalls["p-manager"]; got != 2 {
		t.Fatalf("State calls on the working pane = %d, want 2", got)
	}
	if got := f.panes.tailCalls["p-manager"]; got != 1 {
		t.Fatalf("Tail calls on the working pane = %d, want 1", got)
	}
	if got := f.panes.tailCalls["p-architect"]; got != 0 {
		t.Fatalf("Tail calls on the blocked pane = %d, want none", got)
	}
}

// TestObserverSeatOddResets pins the memory: a non-working or unreadable tick
// resets it, a new pane starts a fresh one, and a State error is a warning.
func TestObserverSeatOddResets(t *testing.T) {
	o1 := strings.Join(oddPunctuationLines(odd.TailLines), "\n")
	working := PaneState{Exists: true, HasAgent: true, Status: "working"}

	t.Run("idle tick resets the holds", func(t *testing.T) {
		f := newSeatOddFixture(t)
		f.panes.states["p-manager"] = working
		f.panes.tails["p-manager"] = o1
		statuses := []string{"working", "working", "idle", "working", "working", "working"}
		for i, status := range statuses {
			f.panes.states["p-manager"] = PaneState{Exists: true, HasAgent: true, Status: status}
			res := f.tick(t)
			if i < len(statuses)-1 {
				if len(res.SeatOdd) != 0 {
					t.Fatalf("tick %d (%s): SeatOdd = %v, want none", i+1, status, res.SeatOdd)
				}
				continue
			}
			want := SeatOddSighting{Seat: "manager", Pane: "p-manager", Kind: odd.Degenerate}
			if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
				t.Fatalf("tick %d: SeatOdd = %v, want [%v]", i+1, res.SeatOdd, want)
			}
		}
	})

	t.Run("a new pane starts a fresh memory", func(t *testing.T) {
		f := newSeatOddFixture(t)
		f.panes.states["p-manager"] = working
		f.panes.states["p-manager2"] = working
		f.panes.tails["p-manager"] = o1
		f.panes.tails["p-manager2"] = o1
		for i := 1; i <= 2; i++ {
			if res := f.tick(t); len(res.SeatOdd) != 0 {
				t.Fatalf("tick %d in the old pane: SeatOdd = %v, want none", i, res.SeatOdd)
			}
		}
		f.settings.values["manager.pane"] = "p-manager2"
		for i := 1; i <= 3; i++ {
			res := f.tick(t)
			if i < 3 {
				if len(res.SeatOdd) != 0 {
					t.Fatalf("tick %d in the new pane: SeatOdd = %v, want none", i, res.SeatOdd)
				}
				continue
			}
			want := SeatOddSighting{Seat: "manager", Pane: "p-manager2", Kind: odd.Degenerate}
			if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
				t.Fatalf("tick 3 in the new pane: SeatOdd = %v, want [%v]", res.SeatOdd, want)
			}
		}
	})

	t.Run("a state error resets and warns", func(t *testing.T) {
		f := newSeatOddFixture(t)
		f.panes.states["p-manager"] = working
		f.panes.tails["p-manager"] = o1
		for i := 1; i <= 2; i++ {
			if res := f.tick(t); len(res.SeatOdd) != 0 {
				t.Fatalf("tick %d: SeatOdd = %v, want none", i, res.SeatOdd)
			}
		}
		f.panes.stateErr["p-manager"] = errors.New("boom")
		res := f.tick(t)
		if len(res.SeatOdd) != 0 {
			t.Fatalf("error tick: SeatOdd = %v, want none", res.SeatOdd)
		}
		wantWarn := "seat manager pane p-manager: boom"
		found := false
		for _, w := range res.Warnings {
			if w == wantWarn {
				found = true
			}
		}
		if !found {
			t.Fatalf("warnings = %v, want %q", res.Warnings, wantWarn)
		}
		delete(f.panes.stateErr, "p-manager")
		for i := 1; i <= 3; i++ {
			res := f.tick(t)
			if i < 3 {
				if len(res.SeatOdd) != 0 {
					t.Fatalf("tick %d after the error: SeatOdd = %v, want none", i, res.SeatOdd)
				}
				continue
			}
			want := SeatOddSighting{Seat: "manager", Pane: "p-manager", Kind: odd.Degenerate}
			if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
				t.Fatalf("tick 3 after the error: SeatOdd = %v, want [%v]", res.SeatOdd, want)
			}
		}
	})
}

// TestObserverSeatOddFrozenArchitect pins O3 on the architect pane: a screen
// whose only change is its timer stays one screen, and it counts on the third
// tick after the five-minute bound, as it does for a run.
func TestObserverSeatOddFrozenArchitect(t *testing.T) {
	f := newSeatOddFixture(t)
	f.panes.states["p-architect"] = PaneState{Exists: true, HasAgent: true, Status: "working"}
	for elapsed := 0; elapsed <= 360; elapsed += 30 {
		f.panes.tails["p-architect"] = fmt.Sprintf("✻ Thinking… (%ds)", elapsed)
		res := f.tick(t)
		if elapsed < 360 {
			if len(res.SeatOdd) != 0 {
				t.Fatalf("at %ds: SeatOdd = %v, want none", elapsed, res.SeatOdd)
			}
			continue
		}
		want := SeatOddSighting{Seat: "architect", Pane: "p-architect", Kind: odd.Frozen}
		if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
			t.Fatalf("at %ds: SeatOdd = %v, want [%v]", elapsed, res.SeatOdd, want)
		}
	}
}

// TestObserverSeatOddOffWithoutSeatsOrPanes pins the off switches: no seat
// observer, or no PaneSource, reports nothing.
func TestObserverSeatOddOffWithoutSeatsOrPanes(t *testing.T) {
	clock := &jobClock{now: oddT0}
	noSeats := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	res, err := noSeats.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if res.SeatOdd != nil {
		t.Fatalf("SeatOdd without a seat observer = %v, want nil", res.SeatOdd)
	}

	noPanes := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	noPanes.seats = seat.New(seat.Config{
		Settings: &oddSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
		Seats: seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
	})
	res, err = noPanes.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if res.SeatOdd != nil {
		t.Fatalf("SeatOdd without a PaneSource = %v, want nil", res.SeatOdd)
	}
	var warnings []string
	if got := noPanes.observeSeatOdd(context.Background(), oddT0, &warnings); got != nil {
		t.Fatalf("observeSeatOdd without a PaneSource = %v, want nil", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

// oddActPanes is the pane client fake of the seat odd action: one screen for the
// input-line guard, the panes it read and interrupted, and one error for each
// kind of call.
type oddActPanes struct {
	screen       string
	readErr      error
	interruptErr error
	reads        []string
	interrupted  []string
}

func (p *oddActPanes) ReadANSI(_ context.Context, pane string, _ int) (string, error) {
	p.reads = append(p.reads, pane)
	if p.readErr != nil {
		return "", p.readErr
	}
	return p.screen, nil
}

func (p *oddActPanes) Interrupt(_ context.Context, pane string) error {
	if p.interruptErr != nil {
		return p.interruptErr
	}
	p.interrupted = append(p.interrupted, pane)
	return nil
}

// tasklessRowLines returns the lines of the taskless rows a recorder holds.
func tasklessRowLines(r *loopRecorder) []string {
	var out []string
	for _, row := range r.rows {
		if row.task == "" {
			out = append(out, row.line)
		}
	}
	return out
}

// seatOddActObserver builds an observer of the seat odd fixture whose seat
// observer writes to rows, and hands each sighting to panes through the loop's
// own WithOdd, so the dry-run marker the loop passes is the one under test.
func seatOddActObserver(f *seatOddFixture, rows *loopRecorder, panes *oddActPanes, dryRun bool) {
	f.obs.seats = seat.New(seat.Config{
		Settings: f.settings,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     rows,
	})
	f.obs.WithOdd(panes, func(string) bool { return true }, dryRun)
}

// TestObserverSeatOddActs pins the hand-off of DEGEN1c2: each sighting the seat
// detector reports is noticed once, and for O1 and O2 only it may send an Escape,
// while O3 on a seat stays a notice (D-623). In dry-run mode the row says so and
// no key goes (D-629).
func TestObserverSeatOddActs(t *testing.T) {
	o1 := strings.Join(oddPunctuationLines(odd.TailLines), "\n")
	working := PaneState{Exists: true, HasAgent: true, Status: "working"}
	managerRow := "odd-output p-manager O1: degenerate output in the manager pane; interrupted"
	architectRow := "odd-output p-architect O3: frozen behind a timer in the architect pane; frozen screen: notice only"

	t.Run("O1 is interrupted and O3 is only noticed", func(t *testing.T) {
		f := newSeatOddFixture(t)
		panes := &oddActPanes{}
		rows := &loopRecorder{}
		seatOddActObserver(f, rows, panes, false)
		f.panes.states["p-manager"] = working
		f.panes.states["p-architect"] = working
		f.panes.tails["p-manager"] = o1

		for i := 1; i <= 13; i++ {
			// The architect's only change is its timer, which the O3 hash masks.
			f.panes.tails["p-architect"] = fmt.Sprintf("✻ Thinking… (%ds)", (i-1)*30)
			res := f.tick(t)
			switch i {
			case 3:
				if len(panes.interrupted) != 1 || panes.interrupted[0] != "p-manager" {
					t.Fatalf("tick 3: interrupts = %v, want exactly [p-manager]", panes.interrupted)
				}
				if got := tasklessRowLines(rows); len(got) != 1 || got[0] != managerRow {
					t.Fatalf("tick 3: rows = %q, want [%q]", got, managerRow)
				}
				want := SeatOddSighting{Seat: "manager", Pane: "p-manager", Kind: odd.Degenerate}
				if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
					t.Fatalf("tick 3: SeatOdd = %v, want [%v]", res.SeatOdd, want)
				}
			case 13:
				want := SeatOddSighting{Seat: "architect", Pane: "p-architect", Kind: odd.Frozen}
				if len(res.SeatOdd) != 1 || res.SeatOdd[0] != want {
					t.Fatalf("tick 13: SeatOdd = %v, want [%v]", res.SeatOdd, want)
				}
			}
		}
		// The architect got the notice row and no key, and no screen was read
		// for it.
		got := tasklessRowLines(rows)
		if got[len(got)-1] != architectRow {
			t.Fatalf("last row = %q, want the architect's %q", got[len(got)-1], architectRow)
		}
		if strings.Contains(strings.Join(panes.reads, "|"), "p-architect") {
			t.Fatalf("reads = %v, want none of the architect pane", panes.reads)
		}
		for _, pane := range panes.interrupted {
			if pane != "p-manager" {
				t.Fatalf("interrupts = %v, want the manager only", panes.interrupted)
			}
		}
	})

	t.Run("dry-run writes the marked row and sends no key", func(t *testing.T) {
		f := newSeatOddFixture(t)
		panes := &oddActPanes{}
		rows := &loopRecorder{}
		seatOddActObserver(f, rows, panes, true)
		f.panes.states["p-manager"] = working
		f.panes.tails["p-manager"] = o1

		for i := 1; i <= 3; i++ {
			f.tick(t)
		}
		if len(panes.reads) != 0 || len(panes.interrupted) != 0 {
			t.Fatalf("reads = %v, interrupts = %v; want none in dry-run mode", panes.reads, panes.interrupted)
		}
		want := []string{"odd-output p-manager O1: degenerate output in the manager pane; dry-run: not interrupted [dry-run]"}
		if got := tasklessRowLines(rows); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("rows = %q, want %q", got, want)
		}
	})
}

// oddPunctuationLines returns n distinct lines over the two runes "!" and "?",
// each line a different length so no line repeats: an O1 screen by rule (a).
func oddPunctuationLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		var b strings.Builder
		for j := 0; j <= i; j++ {
			if j%2 == 0 {
				b.WriteByte('!')
			} else {
				b.WriteByte('?')
			}
		}
		lines[i] = b.String()
	}
	return lines
}

// oddT0 is the fixed time base of the seat odd tests.
var oddT0 = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
