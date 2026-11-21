package seat

import (
	"errors"
	"testing"
)

// oddSettings is a seat settings fake that can fail one key, for the odd check.
type oddSettings struct {
	values map[string]string
	errs   map[string]error
}

func (f *oddSettings) Setting(key string) (string, bool, error) {
	if err := f.errs[key]; err != nil {
		return "", false, err
	}
	v, ok := f.values[key]
	return v, ok, nil
}

func (f *oddSettings) SetSetting(string, string) error { return nil }

// oddSeats builds a seat observer over both default seats and the given
// settings.
func oddSeats(settings SeatSettings) *Seats {
	return New(Config{
		Settings: settings,
		Seats:    DefaultSeats("manager", managerPaneKeyForTest, "architect", architectPaneKeyForTest),
	})
}

// TestSeatPanesListsSetSeats pins SeatPanes: the seats whose pane setting is set
// and not empty, the manager first, and one warning for a setting that cannot be
// read (D-563, DEGEN1c1).
func TestSeatPanesListsSetSeats(t *testing.T) {
	both := &oddSettings{values: map[string]string{
		managerPaneKeyForTest:   "p-manager",
		architectPaneKeyForTest: "p-architect",
	}}
	var warnings []string
	got := oddSeats(both).SeatPanes(&warnings)
	want := []SeatPane{{Seat: "manager", Pane: "p-manager"}, {Seat: "architect", Pane: "p-architect"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("SeatPanes = %v, want %v", got, want)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}

	// An empty architect pane leaves that seat out, and the manager stays first.
	both.values[architectPaneKeyForTest] = ""
	got = oddSeats(both).SeatPanes(&warnings)
	if len(got) != 1 || got[0] != (SeatPane{Seat: "manager", Pane: "p-manager"}) {
		t.Fatalf("SeatPanes with an empty architect pane = %v, want the manager only", got)
	}

	// A failed read of the manager pane is one warning, and the seat is left out.
	broken := &oddSettings{
		values: map[string]string{
			managerPaneKeyForTest:   "p-manager",
			architectPaneKeyForTest: "p-architect",
		},
		errs: map[string]error{managerPaneKeyForTest: errors.New("boom")},
	}
	o := oddSeats(broken)
	warnings = nil
	got = o.SeatPanes(&warnings)
	if len(got) != 1 || got[0] != (SeatPane{Seat: "architect", Pane: "p-architect"}) {
		t.Fatalf("SeatPanes with a failed manager setting = %v, want the architect only", got)
	}
	wantWarn := "seat manager odd check: boom"
	if len(warnings) != 1 || warnings[0] != wantWarn {
		t.Fatalf("warnings = %v, want [%q]", warnings, wantWarn)
	}
	// The same failure on the next tick is not reported again.
	if got = o.SeatPanes(&warnings); len(warnings) != 1 {
		t.Fatalf("warnings after a second call = %v, want one", warnings)
	}
	if len(got) != 1 {
		t.Fatalf("second SeatPanes = %v, want the architect only", got)
	}

	var nilSeats *Seats
	if got := nilSeats.SeatPanes(&warnings); got != nil {
		t.Fatalf("SeatPanes on a nil Seats = %v, want nil", got)
	}
	// A seat observer without settings reads nothing either.
	noSettings := New(Config{Seats: DefaultSeats("manager", managerPaneKeyForTest, "architect", architectPaneKeyForTest)})
	if got := noSettings.SeatPanes(&warnings); got != nil {
		t.Fatalf("SeatPanes without settings = %v, want nil", got)
	}
}
