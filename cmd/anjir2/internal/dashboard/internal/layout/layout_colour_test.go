package layout

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// colouredMockup is mockupLines with the approved mockup's provider colours
// (D-1996; providers.toml has since taken claude and kenari from their
// logos, D-2100); the command provider has none.
func colouredMockup() []quota.Line {
	colours := map[string]string{"claude": "#e8866e", "openai": "#4cc79f", "kenari": "#f2776f", "zai": "#6f9dff"}
	lines := mockupLines()
	for i := range lines {
		lines[i].Color = colours[lines[i].Lane]
	}
	return lines
}

// TestLayoutCode256: a "#rrggbb" colour takes the nearest entry of the
// 256-colour palette, cube or grey; any other text has no code.
func TestLayoutCode256(t *testing.T) {
	for hex, want := range map[string]string{
		"#e8866e": "\x1b[38;5;173m", "#4cc79f": "\x1b[38;5;79m", "#f2776f": "\x1b[38;5;209m", "#6f9dff": "\x1b[38;5;75m",
		"#000000": "\x1b[38;5;16m", "#FFFFFF": "\x1b[38;5;231m", "#808080": "\x1b[38;5;244m",
		"": "", "orange": "", "#12345g": "", "#1234567": "", "123456": "",
	} {
		if got := code256(hex); got != want {
			t.Errorf("code256(%q) = %q, want %q", hex, got, want)
		}
	}
}

// TestLayoutProviderColour: in every form a provider's colour paints its
// header name and plan (bold), its filled cells and its percents; empty cells
// are faint, a dash and a provider with no colour stay plain, and the frame
// without its codes is the plain frame.
func TestLayoutProviderColour(t *testing.T) {
	strip := regexp.MustCompile("\x1b\\[[0-9;]*m")
	empty := func(n int) string { return "\x1b[2m" + strings.Repeat("░", n) + "\x1b[0m" }
	for _, c := range []struct {
		width int
		plain string
		codes []string
	}{
		{100, mockupFrame, []string{
			"\n\x1b[1m\x1b[38;5;173mClaude a - Max 5x\x1b[0m  updated 14:08:26  \x1b[32mok\x1b[0m\n",
			"\n  5h  [\x1b[38;5;173m██\x1b[0m" + empty(28) + "]  \x1b[38;5;173m  8.0%\x1b[0m   3h48m  api\n",
			"\n\x1b[1m\x1b[38;5;173mClaude b\x1b[0m  \x1b[2mwaiting…\x1b[0m\n  5h  [" + empty(30) + "]       -       -  api\n",
			"\n\x1b[1m\x1b[38;5;79mOpenAI B - Plus\x1b[0m  updated 14:08:26  \x1b[33mstale\x1b[0m\n",
			"\n  1mo [\x1b[38;5;209m██\x1b[0m" + empty(28) + "]  \x1b[38;5;209m  7.6%\x1b[0m   21d4h  Rp1,108,213\n",
			"\n  1wk [\x1b[38;5;75m" + strings.Repeat("█", 30) + "\x1b[0m]  \x1b[38;5;75m100.0%\x1b[0m  13h26m  10009/10000\n",
			"\nsample  updated 14:08:26  \x1b[32mok\x1b[0m\n  5h  [████████" + empty(22) + "]   25.0%   1h52m  cmd\n",
		}},
		{64, narrowFrame, []string{
			"\n\x1b[1m\x1b[38;5;209mKenari - Studio\x1b[0m  updated 14:08  \x1b[32m●\x1b[0m\n",
			"\n  5h  [" + empty(29) + "]  \x1b[38;5;75m  0%\x1b[0m       -  0/2000\n",
		}},
		{56, lineFrameText, []string{
			"\n\x1b[38;5;173mClaude a\x1b[0m  \x1b[32m●\x1b[0m  5h    8% · 1wk  30%  api\n",
			"\n\x1b[38;5;79mOpenAI B\x1b[0m \x1b[33m~●\x1b[0m  5h    6%",
			"\n\x1b[38;5;209mKenari\x1b[0m    \x1b[32m●\x1b[0m  1mo",
			"\nsample    \x1b[32m●\x1b[0m  5h   25%",
		}},
	} {
		got := Frame(Input{Lines: colouredMockup(), Width: c.width, Updated: now, Now: now, Color: true})
		if plain := strip.ReplaceAllString(got, ""); plain != c.plain {
			t.Errorf("width %d: colour frame without its codes differs:\n%s", c.width, plain)
		}
		for _, want := range c.codes {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: colour frame lacks %q:\n%q", c.width, want, got)
			}
		}
		if plain := Frame(Input{Lines: colouredMockup(), Width: c.width, Updated: now, Now: now}); strings.Contains(plain, "\x1b") {
			t.Errorf("width %d: a frame without Color has codes:\n%q", c.width, plain)
		}
	}

	// A clipped line stays plain; the others keep their colour.
	in := Input{Lines: colouredMockup(), Width: 30, Updated: now, Now: now, Color: true, Full: true}
	got := Frame(in)
	in.Color = false
	if strip.ReplaceAllString(got, "") != Frame(in) {
		t.Errorf("clipped colour frame without its codes differs:\n%q", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasSuffix(line, "…") && strings.Contains(line, "\x1b") {
			t.Errorf("clipped line has codes: %q", line)
		}
	}
	if !strings.Contains(got, "\n\x1b[1m\x1b[38;5;173mClaude b\x1b[0m  \x1b[2m●\x1b[0m\n") {
		t.Errorf("unclipped header lost its colour:\n%q", got)
	}

	// Under 60 a row clipped at the right takes no provider colour, though its
	// label is whole; a whole row keeps it.
	got = Frame(Input{Lines: colouredMockup(), Width: 40, Updated: now, Now: now, Color: true})
	for _, line := range strings.Split(got, "\n") {
		if strings.HasSuffix(line, "…") && strings.Contains(line, "\x1b[38;5;") {
			t.Errorf("clipped row has a provider colour: %q", line)
		}
	}
	if !strings.Contains(got, "\n\x1b[38;5;173mClaude a\x1b[0m  \x1b[32m●\x1b[0m  5h    8% · 1wk  30%  api\n") ||
		!strings.Contains(got, "\nOpenAI B \x1b[33m~●\x1b[0m  5h    6% · 1wk   1%  rollo…\n") {
		t.Errorf("width 40: whole row coloured or clipped row plain label not as expected:\n%q", got)
	}
}
