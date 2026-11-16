package app_test

import (
	"strings"
	"testing"
)

// TestSetWatchdogSetting: the watchdog setting takes on, dry-run and off, and
// any other value is refused with an error that names the three and stores
// nothing.
func TestSetWatchdogSetting(t *testing.T) {
	a, repo := setRepo(t)
	for _, value := range []string{"on", "dry-run", "off"} {
		if err := a.Set(repo, "watchdog", value); err != nil {
			t.Fatalf("Set watchdog %q: %v", value, err)
		}
		got, ok, err := a.Get(repo, "watchdog")
		if err != nil || !ok || got != value {
			t.Fatalf("Get watchdog = %q, %v, %v; want %q", got, ok, err, value)
		}
	}
	err := a.Set(repo, "watchdog", "sometimes")
	if err == nil {
		t.Fatal("Set watchdog sometimes = nil, want the invalid value error")
	}
	for _, want := range []string{"sometimes", "on", "dry-run", "off"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	if got, _, _ := a.Get(repo, "watchdog"); got != "off" {
		t.Errorf("watchdog setting = %q after the refusal, want the last valid value off", got)
	}
}
