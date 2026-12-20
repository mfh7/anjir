package inputline

import "testing"

// TestInputlinePlain pins Plain: the visible text of an ANSI screen, escape
// sequences removed, lines kept in order (MGRSTAGE2C2, GitHub #61 stage 2:
// the watchdog reads the manager pane's tail as plain text).
func TestInputlinePlain(t *testing.T) {
	rows := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		{"plain text unchanged", "one line", "one line"},
		{"lines kept in order", "l1\nl2\nl3", "l1\nl2\nl3"},
		{"color sequence removed", "a \x1b[31mred\x1b[0m b", "a red b"},
		{"cursor sequence removed", "x\x1b[2Ky", "xy"},
		{"OSC title removed", "\x1b]0;title\x07visible", "visible"},
		{"tab is a space, control dropped", "a\tb\x07c", "a bc"},
		{"marker line survives", "❯ my draft", "❯ my draft"},
		{"unterminated escape ends the line", "x\x1b[3", "x"},
		{"blank lines survive", "a\n\nb", "a\n\nb"},
		{"trailing newline kept", "a\n", "a\n"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if got := Plain(r.input); got != r.want {
				t.Errorf("Plain(%q) = %q, want %q", r.input, got, r.want)
			}
		})
	}
}
