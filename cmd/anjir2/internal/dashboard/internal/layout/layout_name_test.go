package layout

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/quota"
)

func named(name string) []quota.Line {
	lines := mockupLines()
	lines[0].Name, lines[1].Name = name, name
	return lines
}

// A line's display name replaces the account in the label of every form; the
// wide form shows it whole, the narrow forms cut one over narrowName runes, so
// no row clips at 56 columns.
func TestLayoutDisplayName(t *testing.T) {
	long := strings.Repeat("N", 40)
	for _, c := range []struct {
		name  string
		width int
		want  []string
	}{
		{"Team 1", 120, []string{"\nClaude Team 1 - Max 5x  updated 14:08:26  ok\n", "\nClaude b  waiting…\n"}},
		{"Team 1", 64, []string{"\nClaude Team 1 - Max 5x  updated 14:08  ●\n"}},
		{"Team 1", 59, []string{"\nClaude Team 1  ●  5h    8% · 1wk  30%  api\n", "\nOpenAI B      ~●  5h    6% · 1wk   1%  rollout\n"}},
		{"Team 1", 56, []string{"\nClaude Team 1  ●  5h    8% · 1wk  30%  api\n"}},
		{long, 80, []string{"\nClaude " + long + " - Max 5x  updated 14:08:26  ok\n"}},
		{long, 64, []string{"\nClaude NNNNNNNNNNNNNNN… - Max 5x  updated 14:08  ●\n"}},
		{long, 56, []string{"\nClaude NNNNNNNNNNNNNNN…  ●  5h    8% · 1wk  30%  api\n", "\nOpenAI B                ~●  5h    6% · 1wk   1%  rollout\n"}},
	} {
		got := Frame(Input{Lines: named(c.name), Width: c.width, Updated: now, Now: now})
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%d-rune name, width %d: frame lacks %q:\n%s", utf8.RuneCountInString(c.name), c.width, want, got)
			}
		}
		for _, line := range strings.Split(got, "\n") {
			if utf8.RuneCountInString(line) > c.width || strings.HasSuffix(line, "…") && !strings.HasSuffix(line, "waiting…") {
				t.Errorf("%d-rune name, width %d: line %q clips", utf8.RuneCountInString(c.name), c.width, line)
			}
		}
	}
}
