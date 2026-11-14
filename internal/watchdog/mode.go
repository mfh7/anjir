package watchdog

import "fmt"

// The values of the ledger setting "watchdog": on starts a watchdog with
// anjir2 run, dry-run starts one that writes its decisions without touching a
// pane, and off starts nothing.
const (
	ModeOn     = "on"
	ModeDryRun = "dry-run"
	ModeOff    = "off"
)

// ModeError returns the error for a value that is none of the three. It names
// all three, so the message says what to write instead.
func ModeError() error {
	return fmt.Errorf("watchdog setting must be %s, %s or %s", ModeOn, ModeDryRun, ModeOff)
}

// InvalidModeError returns the error for a stored value that is none of the
// three: it names the value and the three accepted ones.
func InvalidModeError(value string) error {
	return fmt.Errorf("watchdog setting %q is invalid: must be %s, %s or %s", value, ModeOn, ModeDryRun, ModeOff)
}

// ParseMode reads the watchdog setting. An empty value is the default, on. A
// value that is none of the three is an error, and the returned mode is off:
// a typo fails closed, so it never starts a watchdog.
func ParseMode(value string) (string, error) {
	switch value {
	case "":
		return ModeOn, nil
	case ModeOn, ModeDryRun, ModeOff:
		return value, nil
	}
	return ModeOff, InvalidModeError(value)
}
