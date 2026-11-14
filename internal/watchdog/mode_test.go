package watchdog

import (
	"strings"
	"testing"
)

// TestParseMode: empty is the default on, the three values round-trip, and any
// other value is an error that fails closed to off and names the three.
func TestParseMode(t *testing.T) {
	for value, want := range map[string]string{
		"":         ModeOn,
		ModeOn:     ModeOn,
		ModeDryRun: ModeDryRun,
		ModeOff:    ModeOff,
	} {
		got, err := ParseMode(value)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v; want %q, nil", value, got, err, want)
		}
	}
	got, err := ParseMode("sometimes")
	if err == nil || got != ModeOff {
		t.Fatalf("ParseMode(sometimes) = %q, %v; want off and an error", got, err)
	}
	for _, want := range []string{"sometimes", ModeOn, ModeDryRun, ModeOff} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

// TestModeError names the three values, for the jinx2 set refusal.
func TestModeErrorNamesTheThree(t *testing.T) {
	for _, want := range []string{ModeOn, ModeDryRun, ModeOff} {
		if !strings.Contains(ModeError().Error(), want) {
			t.Errorf("ModeError() = %q, want it to name %q", ModeError(), want)
		}
	}
}
