package loop

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// idleObserver reports the runs and open tasks the test set last.
type idleObserver struct {
	mu   sync.Mutex
	runs []watchdog.Run
	open int
}

func (o *idleObserver) Tick(context.Context) (TickResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return TickResult{Input: watchdog.Input{Runs: o.runs, OpenTasks: o.open}}, nil
}

func (o *idleObserver) set(runs []watchdog.Run, open int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.runs, o.open = runs, open
}

// idleLoop is a loop with a fake clock and the given idle exit.
func idleLoop(clock *loopClock, obs *idleObserver, idleExit time.Duration) *Loop {
	return &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Clock:      clock,
		Checkpoint: time.Hour,
		Heartbeat:  &loopHeartbeat{},
		IdleExit:   idleExit,
	}
}

// TestLoopIdleExit: a watchdog with nothing to watch exits after the idle
// duration, a running run keeps it alive, a new run resets the clock, and 0
// never exits.
func TestLoopIdleExit(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	run := []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}}

	t.Run("not idle while a run is running", func(t *testing.T) {
		clock := &loopClock{now: now}
		obs := &idleObserver{runs: run}
		l := idleLoop(clock, obs, 15*time.Minute)
		for i := 0; i < 4; i++ {
			clock.set(now.Add(time.Duration(i) * time.Hour))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
		}
	})

	t.Run("idle exit after the duration", func(t *testing.T) {
		clock := &loopClock{now: now}
		l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first tick: %v", err)
		}
		clock.set(now.Add(14 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick at 14m: %v", err)
		}
		clock.set(now.Add(15 * time.Minute))
		if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
			t.Fatalf("tick at 15m = %v, want the idle exit", err)
		}
	})

	t.Run("a new run resets the timer", func(t *testing.T) {
		clock := &loopClock{now: now}
		obs := &idleObserver{}
		l := idleLoop(clock, obs, 15*time.Minute)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first tick: %v", err)
		}
		clock.set(now.Add(10 * time.Minute))
		obs.set(run, 0)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick with a run: %v", err)
		}
		obs.set(nil, 0)
		clock.set(now.Add(20 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first idle tick after the run: %v", err)
		}
		clock.set(now.Add(34 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick 14m after the run: %v", err)
		}
		clock.set(now.Add(35 * time.Minute))
		if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
			t.Fatalf("tick 15m after the idle clock restarted = %v, want the idle exit", err)
		}
	})

	t.Run("an open task keeps it alive", func(t *testing.T) {
		clock := &loopClock{now: now}
		l := idleLoop(clock, &idleObserver{open: 1}, 15*time.Minute)
		for i := 0; i < 3; i++ {
			clock.set(now.Add(time.Duration(i) * time.Hour))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
		}
	})

	t.Run("0 never exits", func(t *testing.T) {
		clock := &loopClock{now: now}
		l := idleLoop(clock, &idleObserver{}, 0)
		for i := 0; i < 3; i++ {
			clock.set(now.Add(time.Duration(i) * 24 * time.Hour))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
		}
	})
}

// fakeSeat answers SeatLive with live and counts the calls.
type fakeSeat struct {
	mu    sync.Mutex
	live  bool
	calls int
}

func (s *fakeSeat) SeatLive(context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.live
}

func (s *fakeSeat) set(live bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = live
}

func (s *fakeSeat) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// TestLoopIdleExitSeat: a live manager or architect pane keeps the watchdog
// running past IdleExit; a seat that is not live, or no seat at all, exits as
// before; a run or an open task is busy without asking the seat.
func TestLoopIdleExitSeat(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	run := []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}}

	t.Run("a live seat keeps the loop past IdleExit", func(t *testing.T) {
		clock := &loopClock{now: now}
		seat := &fakeSeat{live: true}
		l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
		l.SeatLive = seat
		for i := 0; i < 5; i++ {
			clock.set(now.Add(time.Duration(i) * 20 * time.Minute))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick %d at %v with a live seat: %v", i, time.Duration(i)*20*time.Minute, err)
			}
		}
		if seat.count() == 0 {
			t.Fatal("SeatLive was never asked while the loop was idle")
		}
	})

	t.Run("a seat set but not alive exits as before", func(t *testing.T) {
		clock := &loopClock{now: now}
		seat := &fakeSeat{live: false}
		l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
		l.SeatLive = seat
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first tick: %v", err)
		}
		clock.set(now.Add(15 * time.Minute))
		if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
			t.Fatalf("tick at 15m with a dead seat = %v, want the idle exit", err)
		}
	})

	t.Run("no seat pane exits as before", func(t *testing.T) {
		clock := &loopClock{now: now}
		l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first tick: %v", err)
		}
		clock.set(now.Add(15 * time.Minute))
		if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
			t.Fatalf("tick at 15m with no seat = %v, want the idle exit", err)
		}
	})

	t.Run("0 never exits and never asks the seat", func(t *testing.T) {
		clock := &loopClock{now: now}
		seat := &fakeSeat{live: false}
		l := idleLoop(clock, &idleObserver{}, 0)
		l.SeatLive = seat
		for i := 0; i < 3; i++ {
			clock.set(now.Add(time.Duration(i) * 24 * time.Hour))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
		}
		if n := seat.count(); n != 0 {
			t.Fatalf("SeatLive asked %d times with IdleExit 0, want 0", n)
		}
	})

	t.Run("a run or an open task is busy without asking the seat", func(t *testing.T) {
		clock := &loopClock{now: now}
		obs := &idleObserver{runs: run}
		seat := &fakeSeat{live: false}
		l := idleLoop(clock, obs, 15*time.Minute)
		l.SeatLive = seat
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick with a run: %v", err)
		}
		obs.set(nil, 1)
		clock.set(now.Add(time.Hour))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick with an open task: %v", err)
		}
		if n := seat.count(); n != 0 {
			t.Fatalf("SeatLive asked %d times while busy, want 0", n)
		}
	})

	t.Run("a seat that goes away exits IdleExit after it is gone", func(t *testing.T) {
		clock := &loopClock{now: now}
		seat := &fakeSeat{live: true}
		l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
		l.SeatLive = seat
		// Live until 20m: the live period must not count toward the idle clock.
		for _, m := range []int{0, 10, 20} {
			clock.set(now.Add(time.Duration(m) * time.Minute))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick at %dm while live: %v", m, err)
			}
		}
		seat.set(false)
		// The first tick without the seat starts the idle clock at 21m.
		clock.set(now.Add(21 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("first tick after the seat went away: %v", err)
		}
		clock.set(now.Add(35 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick 14m after the seat went away: %v", err)
		}
		clock.set(now.Add(36 * time.Minute))
		if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
			t.Fatalf("tick 15m after the seat went away = %v, want the idle exit", err)
		}
	})
}
