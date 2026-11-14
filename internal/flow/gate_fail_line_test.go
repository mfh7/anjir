package flow

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// kind names a subtest: ascii or multi-byte runes.
func kind(multi bool) string {
	if multi {
		return "multibyte"
	}
	return "ascii"
}

// failLineName returns a bare output file name of exactly n runes ending in
// .log. With multi it is made of multi-byte runes, so bytes and runes differ.
func failLineName(t *testing.T, n int, multi bool) string {
	t.Helper()
	fill := "g"
	if multi {
		fill = "é"
	}
	name := strings.Repeat(fill, n-len(".log")) + ".log"
	if got := utf8.RuneCountInString(name); got != n {
		t.Fatalf("name has %d runes, want %d", got, n)
	}
	return name
}

// checkFailLine asserts the three rules of the test event line: it starts with
// the "fail: " prefix, it fits maxGateLine runes, and it ends with exactly one
// closing paren, never "))".
func checkFailLine(t *testing.T, line string) {
	t.Helper()
	if !strings.HasPrefix(line, "fail: ") {
		t.Fatalf("event line = %q, want the prefix %q", line, "fail: ")
	}
	if n := utf8.RuneCountInString(line); n > maxGateLine {
		t.Fatalf("event line has %d runes, want at most %d: %q", n, maxGateLine, line)
	}
	if !strings.HasSuffix(line, ")") || strings.HasSuffix(line, "))") {
		t.Fatalf("event line = %q, want it to end with exactly one \")\"", line)
	}
}

// A bare output name of 181, 182 or 183 runes (the note is 192, 193 or 194
// runes) keeps its whole name in the line: a note of 193 runes already ends in
// its own paren and must not get a second one, and a note of 194 is cut to 193
// runes and closed with one paren.
func TestGateFailLineBareOutputNameEndsWithOneParen(t *testing.T) {
	setGateTestEnv(t)
	for _, multi := range []bool{false, true} {
		for _, n := range []int{181, 182, 183} {
			name := failLineName(t, n, multi)
			t.Run(fmt.Sprintf("%s/%d", kind(multi), n), func(t *testing.T) {
				line := gateFailLine("go test ./...", errors.New("exit status 1"), name, gateTestInbox, nil)
				checkFailLine(t, line)
				if !strings.HasSuffix(line, " (output: "+name+")") {
					t.Fatalf("event line = %q, want it to end with the output name %q", line, " (output: "+name+")")
				}
			})
		}
	}
}

// A "not saved" reason whose note is 181, 182, 183, 193 or 194 runes ends with
// exactly one paren and fits the line. The note is " (output not saved: " (20
// runes), the reason and a closing paren, so the reason is note-21 runes long.
func TestGateFailLineNotSavedNoteEndsWithOneParen(t *testing.T) {
	setGateTestEnv(t)
	saved := gateTestSaved(t, gateTestInbox, 181)
	for _, multi := range []bool{false, true} {
		for _, noteLen := range []int{181, 182, 183, 193, 194} {
			fill := "r"
			if multi {
				fill = "é"
			}
			reason := strings.Repeat(fill, noteLen-21)
			t.Run(fmt.Sprintf("%s/%d", kind(multi), noteLen), func(t *testing.T) {
				line := gateFailLine("go test ./...", errors.New("exit status 1"), saved, gateTestInbox, errors.New(reason))
				checkFailLine(t, line)
				if !strings.Contains(line, " (output not saved: ") {
					t.Fatalf("event line = %q, want the not-saved note", line)
				}
			})
		}
	}
}
