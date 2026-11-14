package inputline

import (
	"os"
	"path/filepath"
	"testing"
)

// TestInputLineStateSynthetic covers the rules of State that the
// real screens do not show on their own. Each case is one screen.
func TestInputLineStateSynthetic(t *testing.T) {
	cases := []struct {
		name string
		ansi string
		want LineState
	}{
		{"empty prompt", "❯ ", Empty},
		{"bare marker", "❯", Empty},
		{"marker after spaces", "   ❯", Empty},
		{"no-break space after marker is not visible", "❯ ", Empty},
		{"no-break space then dim placeholder", "❯ \x1b[2mTry\x1b[0m", Dim},
		{"em space after marker is not visible", "❯ ", Empty},
		{"em space then text is a draft", "❯ hi", Draft},
		{"no-break space before marker", " ❯ ", Empty},
		{"no marker", "some output\nmore output", Unknown},
		{"no screen", "", Unknown},
		{"marker not first", "junk ❯ hello", Unknown},
		{"text draft", "❯ hello", Draft},
		{"dim placeholder", "❯ \x1b[2mTry \"fix the bug\"\x1b[0m", Dim},
		{"reverse cursor space is not a draft", "❯ \x1b[7m \x1b[27m", Empty},
		{"reverse cursor on dim text", "❯ \x1b[7m\x1b[2mT\x1b[27m\x1b[2mry\x1b[0m", Dim},
		{"draft after a dim part", "❯ \x1b[2mtry\x1b[22m more", Draft},
		{"dim part then dim part", "❯ \x1b[2mone \x1b[2mtwo", Dim},
		{"colour alone is not dim", "❯ \x1b[38;5;2mhint\x1b[39m", Draft},
		{"colour argument 2 is not dim", "❯ \x1b[38;2;10;20;30mhint\x1b[39m", Draft},
		{"dim with truecolour argument", "❯ \x1b[2;38;2;10;20;30mhint\x1b[0m", Dim},
		{"reset clears dim", "❯ \x1b[2mdim\x1b[0mplain", Draft},
		{"escape before the marker is ignored", "\x1b[2m\x1b[0m❯ \x1b[2mtry", Dim},
		{"last prompt line decides", "❯ hello\n❯ \x1b[2mtry\x1b[0m", Dim},
		{"last prompt line empty", "❯ hello\n❯", Empty},
		{"prompt on a later line only", "one\ntwo\n❯ draft", Draft},
		{"crlf line ends", "❯ \r\n", Empty},
		{"tab is a space", "❯\tx", Draft},
		{"unterminated csi", "❯ hi\x1b[", Draft},
		{"unterminated csi after space", "❯ \x1b[2", Empty},
		{"unterminated osc", "❯ \x1b]0;title", Empty},
		{"lone escape at end", "❯ \x1b", Empty},
		{"private sequence is not sgr", "❯ \x1b[?2hhi", Draft},
		{"charset designation is skipped", "❯ \x1b(B\x1b[2mtry", Dim},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := State(tc.ansi); got != tc.want {
				t.Fatalf("State(%q) = %v, want %v", tc.ansi, got, tc.want)
			}
		})
	}
}

// TestInputLineStateNeverPanics feeds truncated and odd escape bytes.
func TestInputLineStateNeverPanics(t *testing.T) {
	inputs := []string{"❯", "❯\x1b", "❯\x1b[", "❯\x1b[38;5", "❯\x1b[38;2;1", "❯\x1b]", "❯\x1bP", "❯\x1b(", "❯\x1b[\xff", "\x1b", "❯ \xe2\x9d"}
	for _, in := range inputs {
		_ = State(in)
	}
}

// TestInputLineRealFixtures runs State on the three real screens
// captured from Claude Code (byte for byte copies in testdata/).
func TestInputLineRealFixtures(t *testing.T) {
	cases := []struct {
		file string
		want LineState
	}{
		{"prompt-empty-working.ansi", Empty},
		{"prompt-dim-placeholder.ansi", Dim},
		{"prompt-draft.ansi", Draft},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if got := State(string(data)); got != tc.want {
				t.Fatalf("State(%s) = %v, want %v", tc.file, got, tc.want)
			}
		})
	}
}

// TestClear checks which screens may take typed text: an empty line or one
// with only dim text. A draft, a line without a prompt and a screen that
// could not be read are busy.
func TestClear(t *testing.T) {
	cases := []struct {
		name string
		ansi string
		want bool
	}{
		{"empty prompt", "❯ ", true},
		{"dim placeholder", "❯ \x1b[2mTry \"fix the bug\"\x1b[0m", true},
		{"text draft", "❯ hello", false},
		{"draft after a dim part", "❯ \x1b[2mtry\x1b[22m more", false},
		{"no prompt line", "some output", false},
		{"unreadable screen", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Clear(tc.ansi); got != tc.want {
				t.Fatalf("Clear(%q) = %v, want %v", tc.ansi, got, tc.want)
			}
		})
	}
}
