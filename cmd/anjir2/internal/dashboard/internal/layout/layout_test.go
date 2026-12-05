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

// in is now plus h hours and m minutes: a reset time of the examples.
func in(h, m int) time.Time {
	return now.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

// planned returns lines with every Plan set to plan.
func planned(plan string, lines ...quota.Line) []quota.Line {
	for i := range lines {
		lines[i].Plan = plan
	}
	return lines
}

// rp is a kenari line (one key, no account: D-1998) with the remaining
// rupiah of its window.
func rp(window string, p float64, left int64, resets time.Time) quota.Line {
	l := pct("kenari", "", window, p, resets, "api", "ok")
	l.RemainingRp, l.HasRemaining = left, true
	return l
}

// mockupLines are the example rows of docs/mockups/quota-dashboard.html
// (MOCKUP4, approved D-1979): two Claude logins (b's windows are over), two
// OpenAI accounts (B on the rollout fallback), kenari with its rupiah, zai's
// counts and a user's command provider.
func mockupLines() []quota.Line {
	var lines []quota.Line
	lines = append(lines, planned("Max 5x",
		pct("claude", "claude:a", "5h", 8, in(3, 48), "api", "ok"),
		pct("claude", "claude:a", "1wk", 30, in(105, 0), "api", "ok"))...)
	lines = append(lines,
		pct("claude", "claude:b", "5h", 12, at(25, 12), "api", "ok"),
		pct("claude", "claude:b", "1wk", 40, at(25, 13), "api", "ok"))
	lines = append(lines, planned("Plus",
		pct("openai", "A", "5h", 17, in(3, 50), "api", "ok"),
		pct("openai", "A", "1wk", 3, in(138, 0), "api", "ok"),
		pct("openai", "B", "5h", 6, in(4, 41), "rollout", "stale"),
		pct("openai", "B", "1wk", 1, in(166, 0), "rollout", "stale"))...)
	lines = append(lines, planned("Studio",
		rp("1mo", 7.6, 1108213, in(508, 0)),
		rp("1wk", 1.2, 296277, in(124, 0)))...)
	lines = append(lines, planned("Lite",
		quota.Line{Lane: "zai", Window: "5h", Used: 0, Limit: 2000, HasUsed: true, ReadAt: now, Source: "api", State: "ok"},
		quota.Line{Lane: "zai", Window: "1wk", Used: 10009, Limit: 10000, HasUsed: true, Resets: in(13, 26), ReadAt: now, Source: "api", State: "ok"})...)
	return append(lines,
		pct("sample", "cmd", "5h", 25, in(1, 52), "cmd", "ok"),
		pct("sample", "cmd", "1wk", 50, time.Time{}, "cmd", "ok"))
}

// mockupFrame is the 120 and 100 column frame of the approved mockup, tags
// stripped; the cap holds the bar at 30. Kenari and GLM name no harness
// (D-1998); the plan texts are the plan names the engine reads.
const mockupFrame = `anjir2 dashboard · quota used

Claude a - Max 5x  updated 14:08:26  ok
  5h  [██░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    8.0%   3h48m  api
  1wk [█████████░░░░░░░░░░░░░░░░░░░░░]   30.0%    4d9h  api

Claude b  waiting…
  5h  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]       -       -  api
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]       -       -  api

OpenAI A - Plus  updated 14:08:26  ok
  5h  [█████░░░░░░░░░░░░░░░░░░░░░░░░░]   17.0%   3h50m  api
  1wk [█░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    3.0%   5d18h  api

OpenAI B - Plus  updated 14:08:26  stale
  5h  [██░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    6.0%   4h41m  rollout
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    1.0%   6d22h  rollout

Kenari - Studio  updated 14:08:26  ok
  1mo [██░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    7.6%   21d4h  Rp1,108,213
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    1.2%    5d4h  Rp296,277

GLM - Lite  updated 14:08:26  ok
  5h  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    0.0%       -  0/2000
  1wk [██████████████████████████████]  100.0%  13h26m  10009/10000

sample  updated 14:08:26  ok
  5h  [████████░░░░░░░░░░░░░░░░░░░░░░]   25.0%   1h52m  cmd
  1wk [███████████████░░░░░░░░░░░░░░░]   50.0%       -  cmd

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

// The widest mockup rows are 37 columns apart from their bar in the wide
// form and 35 in the narrow one (whole percents); headers never set the bar.
func TestLayoutWideBarWidth(t *testing.T) {
	for _, c := range []struct{ width, bar int }{{120, 30}, {80, 30}, {64, 29}, {62, 27}, {60, 25}} {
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

// At the floor a row that still does not fit ends in "…" at the frame width:
// a 40-rune source puts its row 66 columns apart from the bar.
func TestLayoutWideFloorClips(t *testing.T) {
	lines := append(mockupLines(), pct("claude", "claude:c", "5h", 10, in(1, 0), "a-source-name-of-forty-runes-for-a-check", "ok"))
	got := Frame(Input{Lines: lines, Width: 64, Updated: now, Now: now})
	for _, b := range bars(got) {
		if b != 8 {
			t.Fatalf("bar %d, want the floor 8\n%s", b, got)
		}
	}
	want := "  5h  [█░░░░░░░]   10%   1h00m  a-source-name-of-forty-runes-fo…"
	if !strings.Contains(got, want+"\n") {
		t.Errorf("frame lacks the clipped row %q:\n%s", want, got)
	}
	for _, line := range strings.Split(got, "\n") {
		if utf8.RuneCountInString(line) > 64 {
			t.Errorf("line %q is wider than 64", line)
		}
	}
}

// Row values: a failed account waits, an expired window waits, a count over
// its limit shows 100%, a count with no limit shows no countdown and no
// counts, a missing source shows "-", and the countdown cuts to the minute
// in its three forms.
func TestLayoutWideRows(t *testing.T) {
	lines := []quota.Line{
		quota.FailedLine("claude", "claude:a", "no-key"),
		{Lane: "zai", Window: "5h", Used: 1200, Limit: 1000, HasUsed: true,
			Resets: in(50, 5), Source: "api", State: "ok"},
		{Lane: "zai", Window: "1wk", Used: 120, Limit: 1000, HasUsed: true,
			Resets: in(3, 5), Source: "api", State: "ok"},
		pct("openai", "A", "5h", 10, at(25, 14), "api", "ok"),
		pct("openai", "codex", "5h", 10, in(0, 45), "", "ok"),
		{Lane: "zai", Account: "x", Window: "5h", Used: 5, HasUsed: true, Resets: in(1, 0), Source: "api", State: "ok"},
	}
	got := Frame(Input{Lines: lines, Width: 100, Now: now})
	for _, want := range []string{
		"anjir2 dashboard  loading… · quota used\n",
		"\nClaude a  waiting…\n  5h  [",
		"]       -      -  -\n",
		"\nGLM  ok\n",
		"]  100.0%   2d2h  1200/1000\n",
		"]   12.0%  3h05m  120/1000\n",
		"\nOpenAI A  waiting…\n",
		"]   10.0%    45m  -\n",
		"\nGLM x  ok\n  5h  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]       -      -  api",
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

// The header names the plan only when one is known, and the time of the
// account's own reading in the frame clock's zone; a waiting account shows
// no time, a stale one the time of its last reading.
func TestLayoutWideHeader(t *testing.T) {
	wib := time.FixedZone("WIB", 7*3600)
	old := pct("openai", "B", "5h", 6, in(4, 41), "rollout", "stale")
	old.ReadAt = now.Add(-30 * time.Minute)
	lines := []quota.Line{
		pct("openai", "A", "5h", 17, in(3, 50), "api", "ok"),
		old,
		pct("claude", "claude:b", "5h", 12, at(25, 12), "api", "ok"),
	}
	lines[2].Plan = "Pro"
	got := Frame(Input{Lines: lines, Width: 100, Updated: now, Now: now.In(wib)})
	for _, want := range []string{
		"\nOpenAI A  updated 21:08:26  ok\n",
		"\nOpenAI B  updated 20:38:26  stale\n",
		"\nClaude b - Pro  waiting…\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
}

// rupiah groups thousands and keeps a sign, the smallest int64 included.
func TestLayoutRupiah(t *testing.T) {
	for n, want := range map[int64]string{0: "Rp0", 999: "Rp999", 1000: "Rp1,000", 1108213: "Rp1,108,213",
		-5000: "Rp-5,000", math.MinInt64: "Rp-9,223,372,036,854,775,808"} {
		if got := rupiah(n); got != want {
			t.Errorf("rupiah(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLayoutWideColour(t *testing.T) {
	in := Input{Lines: mockupLines(), Width: 100, Updated: now, Now: now, Color: true}
	got := Frame(in)
	plain := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(got, "")
	if plain != mockupFrame {
		t.Errorf("colour frame without its codes differs from the plain frame:\n%s", plain)
	}
	for _, want := range []string{"14:08:26  \x1b[32mok\x1b[0m\n", "\x1b[33mstale\x1b[0m\n", "Claude b  \x1b[2mwaiting…\x1b[0m\n",
		"\x1b[2m1mo: kenari monthly allowance\x1b[0m", "\x1b[2mq quit · r read now\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("colour frame lacks %q", want)
		}
	}
	// A clipped header keeps its text plain.
	clipped := Frame(Input{Lines: mockupLines(), Width: 30, Updated: now, Now: now, Color: true, Full: true})
	if !strings.Contains(clipped, "\nClaude a - Max 5x  updated 14…\n") {
		t.Errorf("clipped header not plain:\n%q", clipped)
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
	if !strings.Contains(got, "\nOpenAI 東京  updated 14:08:26  ok\n") {
		t.Fatalf("frame lacks the label OpenAI 東京:\n%s", got)
	}
	for _, b := range bars(got) {
		if b < 8 {
			t.Errorf("bar %d is under the floor 8\n%s", b, got)
		}
	}
}

// narrowFrame and lineFrameText are the 64 and 56 column frames of the
// approved mockup, tags stripped, with the labels of mockupFrame.
const narrowFrame = `anjir2 dashboard · quota used

Claude a - Max 5x  updated 14:08  ●
  5h  [██░░░░░░░░░░░░░░░░░░░░░░░░░░░]    8%   3h48m  api
  1wk [█████████░░░░░░░░░░░░░░░░░░░░]   30%    4d9h  api

Claude b  ●
  5h  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]     -       -  api
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]     -       -  api

OpenAI A - Plus  updated 14:08  ●
  5h  [█████░░░░░░░░░░░░░░░░░░░░░░░░]   17%   3h50m  api
  1wk [█░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    3%   5d18h  api

OpenAI B - Plus  updated 14:08  ●
  5h  [██░░░░░░░░░░░░░░░░░░░░░░░░░░░]    6%   4h41m  rollout
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    1%   6d22h  rollout

Kenari - Studio  updated 14:08  ●
  1mo [██░░░░░░░░░░░░░░░░░░░░░░░░░░░]    8%   21d4h  Rp1,108,213
  1wk [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    1%    5d4h  Rp296,277

GLM - Lite  updated 14:08  ●
  5h  [░░░░░░░░░░░░░░░░░░░░░░░░░░░░░]    0%       -  0/2000
  1wk [█████████████████████████████]  100%  13h26m  10009/10000

sample  updated 14:08  ●
  5h  [███████░░░░░░░░░░░░░░░░░░░░░░]   25%   1h52m  cmd
  1wk [███████████████░░░░░░░░░░░░░░]   50%       -  cmd

1mo: kenari monthly allowance
q quit · r read now`

const lineFrameText = `anjir2 dashboard  updated 14:08 · quota used

Claude a  ●  5h    8% · 1wk  30%  api
Claude b  ●  5h    -  · 1wk   -   api
OpenAI A  ●  5h   17% · 1wk   3%  api
OpenAI B ~●  5h    6% · 1wk   1%  rollout
Kenari    ●  1mo   8% · 1wk   1%  api
GLM       ●  5h    0% · 1wk 100%  api
sample    ●  5h   25% · 1wk  50%  cmd

1mo: kenari monthly allowance
q quit · r read now`

func TestLayoutNarrowMockupFrames(t *testing.T) {
	for _, c := range []struct {
		width int
		want  string
	}{{64, narrowFrame}, {59, lineFrameText}, {56, lineFrameText}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now})
		if got != c.want {
			t.Errorf("width %d:\n%s\nwant:\n%s", c.width, got, c.want)
		}
	}
}

// Compact draws the narrow form on a wide terminal; Full draws a bar of 30
// in every form and clips a row that does not fit, never wraps it.
func TestLayoutNarrowCompactFull(t *testing.T) {
	compact := Frame(Input{Lines: mockupLines(), Width: 120, Updated: now, Now: now, Compact: true})
	if b := bars(compact); len(b) != 14 || b[0] != 30 || !strings.Contains(compact, "\nKenari - Studio  updated 14:08  ●\n") {
		t.Errorf("compact at 120 is not the narrow form with bar 30:\n%s", compact)
	}
	for _, c := range []struct {
		width   int
		compact bool
	}{{56, false}, {70, false}, {100, false}, {120, true}} {
		got := Frame(Input{Lines: mockupLines(), Width: c.width, Updated: now, Now: now, Full: true, Compact: c.compact})
		b := bars(got)
		if len(b) != 14 {
			t.Fatalf("width %d full: %d bars, want 14\n%s", c.width, len(b), got)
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
	if want := "  1wk [██████████████████████████████]  100%  13h26m  1…"; !strings.Contains(got, want+"\n") {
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
		{64, narrowFrame, []string{"Claude a - Max 5x  updated 14:08  \x1b[32m●\x1b[0m\n", "OpenAI B - Plus  updated 14:08  \x1b[33m●\x1b[0m\n", "Claude b  \x1b[2m●\x1b[0m\n"}},
		{56, lineFrameText, []string{"Claude a  \x1b[32m●\x1b[0m", "OpenAI B \x1b[33m~●\x1b[0m", "Claude b  \x1b[2m●\x1b[0m"}},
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
		"Claude a     ●  5h  34% · 1wk 61%  api\n",
		"Kenari pi-b  ●  1mo 47%            api\n",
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
	if got, want := Frame(Input{Width: 64, Updated: now, Now: now}), "anjir2 dashboard · quota used\n\n\nq quit · r read now"; got != want {
		t.Errorf("empty frame at 64 = %q, want %q", got, want)
	}
}

// Under 60 a missing value stands under the last digit, before the % cell;
// a count shows as its percent (amount).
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
		{"all waiting", waiting, []string{"Claude a  ●  5h  -  · 1wk  -   api"}},
		{"count only", counts, []string{"GLM pi  ●  5h 12% · 1wk  -   api"}},
		{"mixed", mixed, []string{
			"Claude a  ●  5h  -             api",
			"Claude b  ●  5h 34%            api",
			"GLM pi    ●  5h 12% · 1wk  -   api",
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

// The narrow forms name an account as the wide form does: lane kenari is
// Kenari, another lane keeps its own name; the account part stays.
func TestLayoutNarrowLaneExact(t *testing.T) {
	lines := []quota.Line{
		pct("kenari-extra", "pi:b", "5h", 10, at(25, 18), "api", "ok"),
		pct("kenari", "pi:b", "5h", 10, at(25, 18), "api", "ok"),
	}
	got := Frame(Input{Lines: lines, Width: 64, Updated: now, Now: now})
	for _, want := range []string{"\nkenari-extra pi-b  updated 14:08  ●\n", "\nKenari pi-b  updated 14:08  ●\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
}
