package app

import (
	"strings"
	"testing"
)

// TestWholeLines: list output that the size cap cut drops its cut last line, so
// a part of a name is never offered; output under the cap, or ending in a
// newline, is kept whole.
func TestWholeLines(t *testing.T) {
	full := strings.Repeat("a/b 1K\n", maxListOutput/7)
	cut := full + strings.Repeat("x", maxListOutput-len(full))
	onNewline := full + strings.Repeat("y", maxListOutput-len(full)-1) + "\n"
	for _, tc := range []struct {
		name, in, want string
	}{
		{"under the cap", "a/b\nc/d", "a/b\nc/d"},
		{"cut by the cap", cut, full},
		{"cap on a newline", onNewline, onNewline},
		{"one cut line", strings.Repeat("z", maxListOutput), ""},
	} {
		if got := wholeLines([]byte(tc.in)); got != tc.want {
			t.Errorf("%s: wholeLines kept %d bytes, want %d", tc.name, len(got), len(tc.want))
		}
	}
}
