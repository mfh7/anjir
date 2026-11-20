package dialog

import (
	"strings"
	"testing"
)

// TestNumberedOptions checks that only a clear 1, 2, ... list is parsed.
func TestNumberedOptions(t *testing.T) {
	if got := numberedOptions("1. yes\n2. no"); len(got) != 2 || got[0] != "yes" || got[1] != "no" {
		t.Errorf("options = %v, want yes and no", got)
	}
	if got := numberedOptions("1. only"); got != nil {
		t.Errorf("options = %v, want none for a single option", got)
	}
	if got := numberedOptions("1. yes\n3. no"); got != nil {
		t.Errorf("options = %v, want none for a gap", got)
	}
}

// TestLastLines checks that the dialog text keeps the last lines within the
// rune bound and keeps the tail of one overlong line.
func TestLastLines(t *testing.T) {
	if got := LastLines("a\n\nb\n", 10); got != "a\nb" {
		t.Errorf("LastLines = %q, want a\\nb", got)
	}
	if got := LastLines("first\nsecond\nthird", 12); got != "second\nthird" {
		t.Errorf("LastLines = %q, want second\\nthird", got)
	}
	long := strings.Repeat("x", 20)
	if got := LastLines(long, 5); got != "xxxxx" {
		t.Errorf("LastLines = %q, want the last 5 runes", got)
	}
}
