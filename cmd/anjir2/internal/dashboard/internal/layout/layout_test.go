package layout

import (
	"math"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// now is the frame clock of the examples: Wednesday 2026-11-25 14:08:26 UTC.
var now = time.Date(2026, 11, 25, 14, 8, 26, 0, time.UTC)

func at(day, hour int) time.Time { return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC) }

func pct(lane, account, window string, p float64, resets time.Time, source, state string) quota.Line {
	return quota.Line{Lane: lane, Account: account, Window: window, UsedPct: p, HasUsedPct: true,
		Resets: resets, ReadAt: now, Source: source, State: state}
}

// mockupLines are the example rows of docs/mockups/quota-dashboard.html: two
// Claude logins (b's windows are over), the OpenAI rollout fallback, kenari's
// monthly window and a user's command provider.
func mockupLines() []quota.Line {
	return []quota.Line{
		pct("claude", "claude:a", "5h", 34.2, at(25, 16), "api", "ok"),
		pct("claude", "claude:a", "1wk", 61.4, at(30, 9), "api", "ok"),
		pct("claude", "claude:b", "5h", 12, at(25, 12), "api", "ok"),
		pct("claude", "claude:b", "1wk", 40, at(25, 13), "api", "ok"),
		pct("openai", "", "5h", 43.2, at(25, 17), "rollout", "stale"),
		pct("openai", "", "1wk", 70.1, at(27, 10), "rollout", "stale"),
		pct("kenari", "pi:b", "5h", 19.6, at(25, 15), "api", "ok"),
		pct("kenari", "pi:b", "1mo", 47.1, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "api", "ok"),
		pct("sample", "cmd", "5h", 25, at(25, 16), "cmd", "ok"),
		pct("sample", "cmd", "1wk", 50, time.Time{}, "cmd", "ok"),
	}
}

// mockupFrame is frame (b) of the approved mockup (MOCKUP3, D-1908), tags
// stripped; at 120 columns the rows are the same, the bar held at 30 by the cap.
const mockupFrame = `anjir2 dashboard  updated 14:08:26 · quota used

claude-a     5h   34.2%  [██████████░░░░░░░░░░░░░░░░░░░░]  api      ok        resets 16:00 UTC
             1wk  61.4%  [██████████████████░░░░░░░░░░░░]                     resets Mon 09:00 UTC
claude-b     5h       -  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]  api      waiting…
             1wk      -  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]
openai       5h   43.2%  [█████████████░░░░░░░░░░░░░░░░░]  rollout  stale     resets 17:00 UTC
             1wk  70.1%  [█████████████████████░░░░░░░░░]                     resets Fri 10:00 UTC
kenari-pi-b  5h   19.6%  [██████░░░░░░░░░░░░░░░░░░░░░░░░]  api      ok        resets 15:00 UTC
             1mo  47.1%  [██████████████░░░░░░░░░░░░░░░░]                     resets Dec 1 00:00 UTC
sample       5h   25.0%  [████████░░░░░░░░░░░░░░░░░░░░░░]  cmd      ok        resets 16:00 UTC
             1wk  50.0%  [███████████████░░░░░░░░░░░░░░░]

1mo: kenari monthly allowance
q quit · r read now`

func TestLayoutWideMockupFrames(t *testing.T) {
	for _, w := range []int{100, 120} {
		got := Frame(Input{Lines: mockupLines(), Width: w, Updated: now, Now: now})
		if got != mockupFrame {
			t.Errorf("width %d:\n%s\nwant:\n%s", w, got, mockupFrame)
		}
	}
}

// bars returns the bar cell count of every row of a frame.
func bars(frame string) []int {
	var n []int
	for _, m := range regexp.MustCompile(`\[([█░]+)\]`).FindAllStringSubmatch(frame, -1) {
		n = append(n, utf8.RuneCountInString(m[1]))
	}
	return n
}

// The widest mockup row is 70 columns apart from its bar (kenari 1mo).
func TestLayoutWideBarWidth(t *testing.T) {
	for _, c := range []struct{ width, bar int }{{120, 30}, {100, 30}, {95, 25}, {90, 20}, {80, 10}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now})
		for _, b := range bars(got) {
			if b != c.bar {
				t.Fatalf("width %d: bar %d, want %d (all bars aligned)\n%s", c.width, b, c.bar, got)
			}
		}
		for _, line := range strings.Split(got, "\n") {
			if utf8.RuneCountInString(line) > c.width || strings.Contains(line, "…") && !strings.Contains(line, "waiting…") {
				t.Errorf("width %d: line %q runs over or is clipped above the floor", c.width, line)
			}
		}
	}
}

// At the floor a row that still does not fit ends in "…" at the frame width.
// A 24-rune label makes the widest row 85 columns apart from its bar, so the
// wide form at 80 columns is at the floor.
func TestLayoutWideFloorClips(t *testing.T) {
	lines := append(mockupLines(), pct("claude", "claude:work-login-for-ci", "5h", 10, at(25, 18), "api", "ok"))
	got := Frame(Input{Lines: lines, Width: 80, Updated: now, Now: now})
	for _, b := range bars(got) {
		if b != 8 {
			t.Fatalf("bar %d, want the floor 8\n%s", b, got)
		}
	}
	want := "                          1mo  47.1%  [████░░░░]                     resets Dec…"
	if !strings.Contains(got, want+"\n") {
		t.Errorf("frame lacks the clipped kenari 1mo row %q:\n%s", want, got)
	}
	for _, line := range strings.Split(got, "\n") {
		if utf8.RuneCountInString(line) > 80 {
			t.Errorf("line %q is wider than 80", line)
		}
	}
}

func TestLayoutWideRows(t *testing.T) {
	lines := []quota.Line{
		quota.FailedLine("claude", "claude:a", "no-key"),
		{Lane: "zai", Account: "pi", Window: "5h", Used: 120, Limit: 1000, HasUsed: true,
			Resets: at(25, 18), Source: "api", State: "ok"},
		pct("openai", "codex", "5h", 10, at(25, 18), "api", "expired"),
	}
	got := Frame(Input{Lines: lines, Width: 100, Now: now})
	for _, want := range []string{
		"anjir2 dashboard  loading… · quota used\n",
		"claude-a      5h         -  [",
		"]  -    waiting…\n",
		"zai-pi        5h  120/1000  [████░░░░",
		"openai-codex",
		"q quit · r read now",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "monthly allowance") {
		t.Errorf("legend shown without a kenari 1mo row:\n%s", got)
	}
}

func TestLayoutWideColour(t *testing.T) {
	in := Input{Lines: mockupLines(), Width: 100, Updated: now, Now: now, Color: true}
	got := Frame(in)
	plain := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(got, "")
	if plain != mockupFrame {
		t.Errorf("colour frame without its codes differs from the plain frame:\n%s", plain)
	}
	for _, want := range []string{"\x1b[32mok\x1b[0m", "\x1b[33mstale\x1b[0m", "\x1b[2mwaiting…\x1b[0m", "\x1b[2mq quit · r read now\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("colour frame lacks %q", want)
		}
	}
}

// The bar's share is held to 0..1 before any conversion, and a tie rounds up.
func TestLayoutWideBarShare(t *testing.T) {
	for _, c := range []struct {
		name     string
		used, of float64
		n, full  int
	}{
		{"58% of 25 cells is 14.5", 58, 100, 25, 15},
		{"25% of 30 cells is 7.5", 25, 100, 30, 8},
		{"over the limit", 1e18, 1, 30, 30},
		{"negative", -5, 100, 30, 0},
		{"NaN", math.NaN(), 100, 30, 0},
		{"no limit", 5, 0, 30, 0},
	} {
		got := cells(c.used, c.of, c.n)
		if full := strings.Count(got, "█"); full != c.full || utf8.RuneCountInString(got) != c.n {
			t.Errorf("%s: %q has %d filled of %d, want %d of %d", c.name, got, full, utf8.RuneCountInString(got), c.full, c.n)
		}
	}
	over := quota.Line{Lane: "zai", Account: "pi", Window: "5h", Used: 1000000000000000000, Limit: 1,
		HasUsed: true, Source: "cmd", State: "ok"}
	got := Frame(Input{Lines: []quota.Line{over}, Width: 80, Updated: now, Now: now})
	if b := bars(got); len(b) != 1 || !strings.Contains(got, "["+strings.Repeat("█", b[0])+"]") {
		t.Errorf("a count over its limit does not draw a full bar:\n%s", got)
	}
}

// One cell per rune, as the board's draw.Cells counts: a label in CJK
// characters still gives a frame and a bar of at least the floor.
func TestLayoutWideRuneLabel(t *testing.T) {
	lines := append(mockupLines(), pct("openai", "東京", "5h", 12, at(25, 18), "api", "ok"))
	got := Frame(Input{Lines: lines, Width: 80, Updated: now, Now: now})
	if !strings.Contains(got, "openai-東京") {
		t.Fatalf("frame lacks the label openai-東京:\n%s", got)
	}
	for _, b := range bars(got) {
		if b < 8 {
			t.Errorf("bar %d is under the floor 8\n%s", b, got)
		}
	}
}

// narrowFrame and lineFrame are frames (c) and (d) of the approved mockup
// (MOCKUP3, D-1908) at 64 and 56 columns, tags stripped.
const narrowFrame = `anjir2 dashboard  updated 14:08 · quota used

claude-a  5h   34%  [██████░░░░░░░░░░░░░]  api     ● 16:00
          1wk  61%  [████████████░░░░░░░]            Mon 09:00
claude-b  5h     -  [░░░░░░░░░░░░░░░░░░░]  api     ●
          1wk    -  [░░░░░░░░░░░░░░░░░░░]
openai    5h   43%  [████████░░░░░░░░░░░]  rollout ● 17:00
          1wk  70%  [█████████████░░░░░░]            Fri 10:00
knr-pi-b  5h   20%  [████░░░░░░░░░░░░░░░]  api     ● 15:00
          1mo  47%  [█████████░░░░░░░░░░]            Dec 1 00:00
sample    5h   25%  [█████░░░░░░░░░░░░░░]  cmd     ● 16:00
          1wk  50%  [██████████░░░░░░░░░]

1mo: kenari monthly allowance
q quit · r read now`

const lineFrameText = `anjir2 dashboard  updated 14:08 · quota used

claude-a  ●  5h 34% · 1wk 61%  api
claude-b  ●  5h  -  · 1wk  -   api
openai   ~●  5h 43% · 1wk 70%  rollout
knr-pi-b  ●  5h 20% · 1mo 47%  api
sample    ●  5h 25% · 1wk 50%  cmd

1mo: kenari monthly allowance
q quit · r read now`

func TestLayoutNarrowMockupFrames(t *testing.T) {
	for _, c := range []struct {
		width int
		want  string
	}{{64, narrowFrame}, {56, lineFrameText}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now})
		if got != c.want {
			t.Errorf("width %d:\n%s\nwant:\n%s", c.width, got, c.want)
		}
	}
}

// Under 80 the bar keeps the rule of the wide form: the widest row is 45
// columns apart from its bar (kenari 1mo), the text stays whole.
func TestLayoutNarrowBarWidth(t *testing.T) {
	for _, c := range []struct{ width, bar int }{{79, 30}, {75, 30}, {70, 25}, {64, 19}, {60, 15}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now})
		for _, b := range bars(got) {
			if b != c.bar {
				t.Fatalf("width %d: bar %d, want %d (all bars aligned)\n%s", c.width, b, c.bar, got)
			}
		}
		for _, line := range strings.Split(got, "\n") {
			if utf8.RuneCountInString(line) > c.width || strings.Contains(line, "…") {
				t.Errorf("width %d: line %q runs over or is clipped", c.width, line)
			}
		}
		for _, want := range []string{"knr-pi-b  5h   20%", "updated 14:08 ·", "Dec 1 00:00\n", "  api     ● 16:00\n"} {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: frame lacks %q:\n%s", c.width, want, got)
			}
		}
		if strings.Contains(got, "resets") || strings.Contains(got, "UTC") || strings.Contains(got, "ok") {
			t.Errorf("width %d: a narrow frame shows a wide word:\n%s", c.width, got)
		}
	}
}

// Compact draws the narrow form on a wide terminal; Full draws a bar of 30
// in every form and clips a row that does not fit, never wraps it.
func TestLayoutNarrowCompactFull(t *testing.T) {
	compact := Frame(Input{Lines: mockupLines(), Width: 120, Updated: now, Now: now, Compact: true})
	if b := bars(compact); len(b) != 10 || b[0] != 30 || !strings.Contains(compact, "knr-pi-b  5h   20%  [") {
		t.Errorf("compact at 120 is not the narrow form with bar 30:\n%s", compact)
	}
	for _, c := range []struct {
		width   int
		compact bool
	}{{56, false}, {70, false}, {100, false}, {120, true}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now, Full: true, Compact: c.compact})
		b := bars(got)
		if len(b) != 10 {
			t.Fatalf("width %d full: %d bars, want 10\n%s", c.width, len(b), got)
		}
		for _, line := range strings.Split(got, "\n") {
			if n := utf8.RuneCountInString(line); n > c.width {
				t.Errorf("width %d full: line %q is %d wide", c.width, line, n)
			}
		}
		for _, n := range b {
			if n != 30 {
				t.Errorf("width %d full: bar %d, want 30\n%s", c.width, n, got)
			}
		}
	}
	got := Frame(Input{Lines: mockupLines(), Width: 56, Updated: now, Now: now, Full: true})
	if want := "claude-a  5h   34%  [██████████░░░░░░░░░░░░░░░░░░░░]  a…"; !strings.Contains(got, want+"\n") {
		t.Errorf("full at 56 lacks the clipped row %q:\n%s", want, got)
	}
}

// A whole percent rounds half up, as the bar does (fmt's %.0f would give 34%).
func TestLayoutNarrowPercent(t *testing.T) {
	lines := []quota.Line{
		pct("claude", "claude:a", "5h", 34.5, at(25, 16), "api", "ok"),
		pct("claude", "claude:a", "1wk", 99.5, at(30, 9), "api", "ok"),
	}
	for _, w := range []int{64, 56} {
		got := Frame(Input{Lines: lines, Width: w, Updated: now, Now: now})
		for _, want := range []string{"35%", "100%"} {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: frame lacks %q:\n%s", w, want, got)
			}
		}
	}
}

func TestLayoutNarrowColour(t *testing.T) {
	strip := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, c := range []struct {
		width int
		want  string
		codes []string
	}{
		{64, narrowFrame, []string{"\x1b[32m●\x1b[0m 16:00", "\x1b[33m●\x1b[0m 17:00", "\x1b[2m●\x1b[0m\n"}},
		{56, lineFrameText, []string{"claude-a  \x1b[32m●\x1b[0m", "openai   \x1b[33m~●\x1b[0m", "claude-b  \x1b[2m●\x1b[0m"}},
	} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now, Color: true})
		if plain := strip.ReplaceAllString(got, ""); plain != c.want {
			t.Errorf("width %d: colour frame without its codes differs:\n%s", c.width, plain)
		}
		for _, want := range append(c.codes, "\x1b[2mq quit · r read now\x1b[0m") {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: colour frame lacks %q", c.width, want)
			}
		}
	}
}

// Under 60 each window name is padded to the widest at its place and the
// source column lines up when accounts have different windows.
func TestLayoutLineAlign(t *testing.T) {
	lines := []quota.Line{
		pct("claude", "claude:a", "5h", 34, at(25, 16), "api", "ok"),
		pct("claude", "claude:a", "1wk", 61, at(30, 9), "api", "ok"),
		pct("kenari", "pi:b", "1mo", 47, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "api", "ok"),
	}
	got := Frame(Input{Lines: lines, Width: 56, Updated: now, Now: now})
	for _, want := range []string{
		"claude-a  ●  5h  34% · 1wk 61%  api\n",
		"knr-pi-b  ●  1mo 47%            api\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
}

// count is a line of a provider that counts (zai): used of limit.
func count(window string, used, limit int64, state string) quota.Line {
	return quota.Line{Lane: "zai", Account: "pi", Window: window, Used: used, Limit: limit, HasUsed: true,
		Resets: at(25, 18), ReadAt: now, Source: "api", State: state}
}

// A frame with no rows still colours: the footer is dimmed in every form.
func TestLayoutEmptyFrame(t *testing.T) {
	strip := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, w := range []int{100, 64, 56} {
		got := Frame(Input{Width: w, Updated: now, Now: now, Color: true})
		if !strings.HasSuffix(got, "\n\x1b[2mq quit · r read now\x1b[0m") {
			t.Errorf("width %d: footer not dimmed:\n%q", w, got)
		}
		if plain := Frame(Input{Width: w, Updated: now, Now: now}); strip.ReplaceAllString(got, "") != plain {
			t.Errorf("width %d: colour changes the text:\n%q\n%q", w, got, plain)
		}
	}
	if got, want := Frame(Input{Width: 64, Updated: now, Now: now}), "anjir2 dashboard  updated 14:08 · quota used\n\n\nq quit · r read now"; got != want {
		t.Errorf("empty frame at 64 = %q, want %q", got, want)
	}
}

// Under 60 a missing value stands under the last digit: before the % cell
// when any reading is a percent or none is a count, at the end when every
// reading counts.
func TestLayoutLineDash(t *testing.T) {
	waiting := []quota.Line{
		pct("claude", "claude:a", "5h", 30, at(25, 12), "api", "ok"),
		pct("claude", "claude:a", "1wk", 40, at(25, 13), "api", "ok"),
	}
	counts := []quota.Line{count("5h", 120, 1000, "ok"), count("1wk", 0, 1000, "unknown")}
	mixed := []quota.Line{waiting[0], pct("claude", "claude:b", "5h", 34, at(25, 16), "api", "ok"), counts[0], counts[1]}
	for _, c := range []struct {
		name  string
		lines []quota.Line
		rows  []string
	}{
		{"all waiting", waiting, []string{"claude-a  ●  5h  -  · 1wk  -   api"}},
		{"count only", counts, []string{"zai-pi  ●  5h 120/1000 · 1wk        -  api"}},
		{"mixed", mixed, []string{
			"claude-a  ●  5h       -                  api",
			"claude-b  ●  5h      34%                 api",
			"zai-pi    ●  5h 120/1000 · 1wk       -   api",
		}},
	} {
		got := Frame(Input{Lines: c.lines, Width: 56, Updated: now, Now: now})
		if want := "\n\n" + strings.Join(c.rows, "\n") + "\n\n"; !strings.Contains(got, want) {
			t.Errorf("%s: frame lacks rows %q:\n%s", c.name, c.rows, got)
		}
	}
}

// Header, legend and footer clip at the width like the rows; a width of 0
// or less is no limit.
func TestLayoutClipWidth(t *testing.T) {
	for _, c := range []struct {
		width int
		want  []string
	}{
		{40, []string{"anjir2 dashboard  updated 14:08 · quota…\n"}},
		{20, []string{"anjir2 dashboard  u…\n", "\n1mo: kenari monthly…\n", "\nq quit · r read now"}},
	} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now})
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: frame lacks %q:\n%s", c.width, want, got)
			}
		}
		for _, line := range strings.Split(got, "\n") {
			if utf8.RuneCountInString(line) > c.width {
				t.Errorf("width %d: line %q runs over", c.width, line)
			}
		}
	}
	for _, w := range []int{0, -1} {
		got := Frame(Input{Lines: mockupLines(), Width: w, Updated: now, Now: now})
		if !strings.HasPrefix(got, "anjir2 dashboard  updated 14:08 · quota used\n") || strings.Count(got, "…") != 0 {
			t.Errorf("width %d is not unlimited:\n%s", w, got)
		}
	}
}

// The short name matches the line's lane exactly: lane kenari-extra keeps
// its name, lane kenari becomes knr; the account part stays.
func TestLayoutNarrowLaneExact(t *testing.T) {
	lines := []quota.Line{
		pct("kenari-extra", "pi:b", "5h", 10, at(25, 18), "api", "ok"),
		pct("kenari", "pi:b", "5h", 10, at(25, 18), "api", "ok"),
	}
	got := Frame(Input{Lines: lines, Width: 64, Updated: now, Now: now})
	for _, want := range []string{"\nkenari-extra-pi-b  5h  10%  [", "\nknr-pi-b           5h  10%  ["} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
}
