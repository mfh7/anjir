package term

import (
	"bufio"
	"strings"
	"testing"
	"testing/iotest"
)

// TestEditLine: typed characters are added at the end, Backspace deletes the
// last one, Enter returns the line; Esc, Ctrl-C and the end of input keep the
// value; escape sequences and other control characters are ignored.
func TestEditLine(t *testing.T) {
	for _, tc := range []struct {
		name, value, in, want string
		ok                    bool
	}{
		{"enter keeps the value as the line", "go test ./...", "\r", "go test ./...", true},
		{"backspace and type", "go test ./...", "\x7f\x7f\x08pkg/...\n", "go test ./pkg/...", true},
		{"backspace past the start", "ab", "\x7f\x7f\x7fx\r", "x", true},
		{"utf-8 typed", "", "tést ✓\r", "tést ✓", true},
		{"arrows and other control bytes ignored", "a", "\x1b[D\x1b[1;5C\x1bOA\x01b\r", "ab", true},
		{"lone esc keeps", "go test", "x\x1b", "go test", false},
		{"ctrl-c keeps", "go test", "xy\x03", "go test", false},
		{"end of input keeps", "go test", "xyz", "go test", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			got, ok := EditLine(bufio.NewReader(strings.NewReader(tc.in)), &out, "test_cmd: ", tc.value, 80)
			if got != tc.want || ok != tc.ok {
				t.Errorf("EditLine = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestEditLineDraws: the prompt and the value are drawn at once and redrawn
// after each change, each from the start of a cleared line, and Enter ends the
// line.
func TestEditLineDraws(t *testing.T) {
	var out strings.Builder
	EditLine(bufio.NewReader(strings.NewReader("\x7fc\r")), &out, "test_cmd: ", "ab", 80)
	want := "\r\x1b[Ktest_cmd: ab" + "\r\x1b[Ktest_cmd: a" + "\r\x1b[Ktest_cmd: ac" + "\r\n"
	if out.String() != want {
		t.Errorf("drawn %q, want %q", out.String(), want)
	}
}

// TestEditLineLeavesRest: EditLine reads up to its Enter and no further, so
// the next reader of the same bufio.Reader gets the rest.
func TestEditLineLeavesRest(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("x\ry\n"))
	var out strings.Builder
	if got, ok := EditLine(r, &out, "> ", "", 80); got != "x" || !ok {
		t.Fatalf("EditLine = %q, %v; want \"x\", true", got, ok)
	}
	if rest, _ := r.ReadString('\n'); rest != "y\n" {
		t.Errorf("rest = %q, want \"y\\n\"", rest)
	}
}

// TestEditLineFitsWidth: a value longer than the width is drawn as "…" and its
// end within width-1 columns (20 wide, a 10-rune prompt: 9 runes of room, so
// "…" and the last 8), so the line never wraps; the returned line is whole.
func TestEditLineFitsWidth(t *testing.T) {
	var out strings.Builder
	got, ok := EditLine(bufio.NewReader(strings.NewReader("x\r")), &out, "test_cmd: ", "go test ./...", 20)
	want := "\r\x1b[Ktest_cmd: …st ./..." + "\r\x1b[Ktest_cmd: …t ./...x" + "\r\n"
	if got != "go test ./...x" || !ok || out.String() != want {
		t.Errorf("EditLine = %q, %v, drawn %q; want \"go test ./...x\", true, drawn %q", got, ok, out.String(), want)
	}
}

// TestEditLineSplitEscape: an escape sequence that reaches EditLine in two
// reads counts as a lone Esc: the value is kept, nothing more is read, and the
// rest of the sequence stays for the next reader.
func TestEditLineSplitEscape(t *testing.T) {
	r := bufio.NewReader(iotest.OneByteReader(strings.NewReader("x\x1b[D\r")))
	var out strings.Builder
	if got, ok := EditLine(r, &out, "> ", "go test", 80); got != "go test" || ok {
		t.Fatalf("EditLine = %q, %v; want \"go test\", false", got, ok)
	}
	if rest, _ := r.ReadString('\r'); rest != "[D\r" {
		t.Errorf("rest = %q, want \"[D\\r\"", rest)
	}
}
