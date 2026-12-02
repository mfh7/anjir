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
func TestLayoutWideFloorClips(t *testing.T) {
	got := Frame(Input{Lines: mockupLines(), Width: 70, Updated: now, Now: now})
	for _, b := range bars(got) {
		if b != 8 {
			t.Fatalf("bar %d, want the floor 8\n%s", b, got)
		}
	}
	want := "             1mo  47.1%  [████░░░░]                     resets Dec 1 …"
	if !strings.Contains(got, want+"\n") {
		t.Errorf("frame lacks the clipped kenari 1mo row %q:\n%s", want, got)
	}
	for _, line := range strings.Split(got, "\n") {
		if utf8.RuneCountInString(line) > 70 {
			t.Errorf("line %q is wider than 70", line)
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
