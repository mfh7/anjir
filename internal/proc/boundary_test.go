package proc

import (
	"strings"
	"testing"
	"time"
)

// TestSplitFieldsEmptyRemainderIsTooFew pins the case where the line runs out
// of fields exactly at the end of the input: a blank line or one that holds only
// spaces has no field at all, so asking for one field must fail.
func TestSplitFieldsEmptyRemainderIsTooFew(t *testing.T) {
	for _, line := range []string{"", "   ", " \t "} {
		toks, rest, ok := splitFields(line, 1)
		if ok {
			t.Errorf("splitFields(%q, 1) ok = true (toks %q, rest %q), want false", line, toks, rest)
		}
	}
	toks, rest, ok := splitFields("a b", 2)
	if !ok || len(toks) != 2 || toks[0] != "a" || toks[1] != "b" || rest != "" {
		t.Errorf(`splitFields("a b", 2) = %q, %q, %v; want [a b], "", true`, toks, rest, ok)
	}
}

// TestParseClockDaysNeedDigitsBeforeDash pins the error for a dash at the very
// start of a clock value: the dash marks a days part, and there is no number
// before it, so the error must name the days part, not the seconds.
func TestParseClockDaysNeedDigitsBeforeDash(t *testing.T) {
	for _, s := range []string{"-5", "-01:02", "-"} {
		_, err := parseClock(s)
		if err == nil {
			t.Errorf("parseClock(%q) error = nil, want a days error", s)
			continue
		}
		if !strings.Contains(err.Error(), "days:") {
			t.Errorf("parseClock(%q) error = %q, want it to name the days part", s, err)
		}
	}
}

// TestParseClockFractionTruncatesToNanoseconds pins the fraction limit: up to
// nine digits are kept exactly, and any digits past the ninth are dropped.
func TestParseClockFractionTruncatesToNanoseconds(t *testing.T) {
	want := time.Second + 123456789*time.Nanosecond
	for _, s := range []string{"0:01.123456789", "0:01.1234567891", "0:01.1234567899"} {
		got, err := parseClock(s)
		if err != nil {
			t.Errorf("parseClock(%q) error: %v", s, err)
			continue
		}
		if got != want {
			t.Errorf("parseClock(%q) = %v, want %v", s, got, want)
		}
	}
}
