package app

import (
	"context"
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// TestWatchdogExit: the idle exit and a cancelled context are a clean stop
// (exit 0); every other error is returned.
func TestWatchdogExit(t *testing.T) {
	if err := watchdogExit(nil); err != nil {
		t.Errorf("watchdogExit(nil) = %v, want nil", err)
	}
	if err := watchdogExit(loop.ErrWatchdogIdle); err != nil {
		t.Errorf("watchdogExit(idle) = %v, want nil", err)
	}
	if err := watchdogExit(context.Canceled); err != nil {
		t.Errorf("watchdogExit(canceled) = %v, want nil", err)
	}
	if err := watchdogExit(loop.ErrLockLost); !errors.Is(err, loop.ErrLockLost) {
		t.Errorf("watchdogExit(lock lost) = %v, want the error", err)
	}
}

// fakeSeatLedger is the settings read of the seat adapter: values by key, and
// an error for every key in errKeys.
type fakeSeatLedger struct {
	values  map[string]string
	errKeys map[string]bool
}

func (f *fakeSeatLedger) Setting(key string) (string, bool, error) {
	if f.errKeys[key] {
		return "", false, errors.New("ledger down")
	}
	v, ok := f.values[key]
	return v, ok, nil
}

// fakeSeatPanes answers PaneAlive for the panes in alive.
type fakeSeatPanes struct {
	alive map[string]bool
}

func (f *fakeSeatPanes) PaneAlive(_ context.Context, pane string) bool {
	return f.alive[pane]
}

// TestSeatLiveness: the real adapter is live when the manager or the architect
// pane is set and alive; an unset, dead or unreadable pane is not live.
func TestSeatLiveness(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		values map[string]string
		errs   map[string]bool
		alive  map[string]bool
		want   bool
	}{
		{"manager only, alive", map[string]string{managerPaneKey: "m1"}, nil, map[string]bool{"m1": true}, true},
		{"architect only, alive", map[string]string{architectPaneKey: "a1"}, nil, map[string]bool{"a1": true}, true},
		{"both unset", nil, nil, map[string]bool{"m1": true, "a1": true}, false},
		{"pane set but dead", map[string]string{managerPaneKey: "m1", architectPaneKey: "a1"}, nil, map[string]bool{}, false},
		{"ledger error", map[string]string{managerPaneKey: "m1"}, map[string]bool{managerPaneKey: true, architectPaneKey: true}, map[string]bool{"m1": true}, false},
		{"manager errs, architect alive", map[string]string{architectPaneKey: "a1"}, map[string]bool{managerPaneKey: true}, map[string]bool{"a1": true}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := seatLiveness{
				ledger:  &fakeSeatLedger{values: c.values, errKeys: c.errs},
				checker: &fakeSeatPanes{alive: c.alive},
			}
			if got := s.SeatLive(ctx); got != c.want {
				t.Fatalf("SeatLive = %v, want %v", got, c.want)
			}
		})
	}
}
