package odd

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// oddT0 is the fixed time base of the detector tests; the ticks they feed are
// a whole number of steps after it.
var oddT0 = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)

// oddRun feeds working, readable ticks with the given tails to a fresh State
// and returns the kind it reported on each of them.
func oddRun(tails []string, step time.Duration) []string {
	var s State
	out := make([]string, len(tails))
	for i, tail := range tails {
		out[i] = s.Observe(oddT0.Add(time.Duration(i)*step), "working", tail, true)
	}
	return out
}

// oddPunctuationLines returns n distinct lines over the two runes "!" and "?",
// each line a different length so no line repeats.
func oddPunctuationLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		var b strings.Builder
		for j := 0; j <= i; j++ {
			if j%2 == 0 {
				b.WriteByte('!')
			} else {
				b.WriteByte('?')
			}
		}
		lines[i] = b.String()
	}
	return lines
}

// oddOrdinaryLines returns n distinct lines of ordinary text, so they are not
// O1's repeated line and hold more than oddMaxChars runes together.
func oddOrdinaryLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("step %d of the run: read the file", i)
	}
	return lines
}

// oddRepeated returns n copies of line.
func oddRepeated(line string, n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = line
	}
	return lines
}

// TestOddDegenerateTailLines pins TailLines and reads rule (a) with fewer,
// exactly and more than 20 non-blank lines.
func TestOddDegenerateTailLines(t *testing.T) {
	if TailLines != 20 {
		t.Fatalf("TailLines = %d, want 20 (design)", TailLines)
	}
	few := oddPunctuationLines(TailLines - 1)
	if degenerate(strings.Join(few, "\n")) {
		t.Fatalf("degenerate(%d lines) = true, want false", len(few))
	}
	exact := oddPunctuationLines(TailLines)
	if !degenerate(strings.Join(exact, "\n")) {
		t.Fatalf("degenerate(%d lines) = false, want true", len(exact))
	}
	// Blank lines between them do not count, so the same 20 lines still hold.
	var spaced []string
	for _, line := range exact {
		spaced = append(spaced, "", "   ", "\t", " │ ", "╰──╯", line)
	}
	if !degenerate(strings.Join(spaced, "\n")) {
		t.Fatalf("degenerate(%d lines with blank lines between) = false, want true", len(exact))
	}
}

// TestOddDegenerateMaxChars pins oddMaxChars and reads rule (a)'s rune count.
func TestOddDegenerateMaxChars(t *testing.T) {
	if oddMaxChars != 2 {
		t.Fatalf("oddMaxChars = %d, want 2 (design)", oddMaxChars)
	}
	lines := oddPunctuationLines(TailLines)
	if !degenerate(strings.Join(lines, "\n")) {
		t.Fatalf("degenerate(20 lines over %d runes) = false, want true", oddMaxChars)
	}
	// One line with a third rune takes the screen out of rule (a).
	lines[TailLines-1] += "x"
	if degenerate(strings.Join(lines, "\n")) {
		t.Fatalf("degenerate(20 lines over %d runes) = true, want false", oddMaxChars+1)
	}
}

// TestOddRepeatLines pins oddRepeatLines and reads rule (b).
func TestOddRepeatLines(t *testing.T) {
	if oddRepeatLines != 10 {
		t.Fatalf("oddRepeatLines = %d, want 10 (design)", oddRepeatLines)
	}
	line := "!!!!!!!!"
	few := append(oddRepeated(line, oddRepeatLines-1), oddOrdinaryLines(11)...)
	if degenerate(strings.Join(few, "\n")) {
		t.Fatalf("degenerate(%d copies among %d lines) = true, want false", oddRepeatLines-1, len(few))
	}
	exact := append(oddRepeated(line, oddRepeatLines), oddOrdinaryLines(10)...)
	if !degenerate(strings.Join(exact, "\n")) {
		t.Fatalf("degenerate(%d copies among %d lines) = false, want true", oddRepeatLines, len(exact))
	}
	// Leading and trailing spaces do not make a line a different one.
	var spaced []string
	for i := 0; i < oddRepeatLines; i++ {
		spaced = append(spaced, strings.Repeat(" ", i%4)+line+strings.Repeat(" ", i%3))
	}
	spaced = append(spaced, oddOrdinaryLines(10)...)
	if !degenerate(strings.Join(spaced, "\n")) {
		t.Fatalf("degenerate(%d copies with spaces among %d lines) = false, want true", oddRepeatLines, len(spaced))
	}
}

// TestOddBoxLinesAreBlank checks that a TUI's empty panel borders count as blank
// lines, and a box line with text in it does not.
func TestOddBoxLinesAreBlank(t *testing.T) {
	box := "│                    │"
	corner := "╰────────╯"
	lines := append(oddRepeated(box, 15), oddRepeated(corner, 5)...)
	lines = append(lines, oddOrdinaryLines(5)...)
	if degenerate(strings.Join(lines, "\n")) {
		t.Fatalf("degenerate(%d box-only lines among %d lines) = true, want false", 20, len(lines))
	}
	text := "│ !!!!!!!! │"
	if !degenerate(strings.Join(oddRepeated(text, oddRepeatLines), "\n")) {
		t.Fatalf("degenerate(%d copies of a box line with text) = false, want true", oddRepeatLines)
	}
}

// TestOddCycleTicks pins oddCycleTicks and reads O2's window: A,B,A,B,...
// counts on the sixth tick, after the window fills on the fourth.
func TestOddCycleTicks(t *testing.T) {
	if oddCycleTicks != 4 {
		t.Fatalf("oddCycleTicks = %d, want 4 (D-565)", oddCycleTicks)
	}
	a, b := "screen alpha here", "screen bravo here"
	var tails []string
	for i := 0; i < 8; i++ {
		if i%2 == 0 {
			tails = append(tails, a)
			continue
		}
		tails = append(tails, b)
	}
	got := oddRun(tails, 30*time.Second)
	for i := 0; i < 5; i++ {
		if got[i] != "" {
			t.Fatalf("tick %d = %q, want no count", i+1, got[i])
		}
	}
	if got[5] != Cycling {
		t.Fatalf("tick 6 = %q, want %q", got[5], Cycling)
	}
}

// TestOddCycleValues pins oddCycleValues: a window of three screens is not O2,
// and one screen on every tick is not O2 either (that is O3's case).
func TestOddCycleValues(t *testing.T) {
	if oddCycleValues != 2 {
		t.Fatalf("oddCycleValues = %d, want 2 (design)", oddCycleValues)
	}
	names := []string{"screen alpha here", "screen bravo here", "screen charlie here"}
	var cycle []string
	for i := 0; i < 12; i++ {
		cycle = append(cycle, names[i%3])
	}
	for i, kind := range oddRun(cycle, 30*time.Second) {
		if kind == Cycling {
			t.Fatalf("tick %d = %q with three screens, want no %q", i+1, kind, Cycling)
		}
	}
	var same []string
	for i := 0; i < 8; i++ {
		same = append(same, names[0])
	}
	for i, kind := range oddRun(same, 30*time.Second) {
		if kind != "" {
			t.Fatalf("tick %d of one unchanged screen under %v = %q, want no count", i+1, oddFrozenFor, kind)
		}
	}
}

// TestOddCycleChanges pins oddCycleChanges: two long calm phases are not O2, a
// value that comes back is, and a cycle of two ticks per value is the known
// miss.
func TestOddCycleChanges(t *testing.T) {
	if oddCycleChanges != 2 {
		t.Fatalf("oddCycleChanges = %d, want 2 (design, architect, D-610 follow-up)", oddCycleChanges)
	}
	a, b := "screen alpha here", "screen bravo here"

	// A on four ticks, then B on six: one change only. Ten ticks are under O3's
	// bound, so nothing counts at all.
	phases := append(oddRepeated(a, 4), oddRepeated(b, 6)...)
	for i, kind := range oddRun(phases, 30*time.Second) {
		if kind != "" {
			t.Fatalf("tick %d of two calm phases = %q, want no count", i+1, kind)
		}
	}

	// A,B,B,A,B,B,A,...: the windows ABBA, BBAB and BABB each hold two changes,
	// so the hold fills on ticks 4, 5 and 6.
	var back []string
	for i := 0; i < 8; i++ {
		switch i % 3 {
		case 0:
			back = append(back, a)
		case 1, 2:
			back = append(back, b)
		}
	}
	got := oddRun(back, 30*time.Second)
	for i := 0; i < 5; i++ {
		if got[i] != "" {
			t.Fatalf("tick %d = %q, want no count", i+1, got[i])
		}
	}
	if got[5] != Cycling {
		t.Fatalf("tick 6 = %q, want %q", got[5], Cycling)
	}

	// A,B,B,A,A,B,B,A,...: the windows BBAA and AABB hold one change, so the
	// hold never reaches oddHoldTicks. This is the known miss, not a false
	// positive.
	miss := []string{a, b, b, a, a, b, b, a}
	var missTails []string
	for i := 0; i < 12; i++ {
		missTails = append(missTails, miss[i%len(miss)])
	}
	for i, kind := range oddRun(missTails, 30*time.Second) {
		if kind != "" {
			t.Fatalf("tick %d of the two-ticks-per-value cycle = %q, want no count", i+1, kind)
		}
	}
}

// TestOddFrozenFor pins oddFrozenFor: a tail that changes only in its digits is
// one screen, and five minutes of it counts on the third tick after the bound.
func TestOddFrozenFor(t *testing.T) {
	if oddFrozenFor != 5*time.Minute {
		t.Fatalf("oddFrozenFor = %v, want 5m (D-565)", oddFrozenFor)
	}
	var s State
	for elapsed := 0; elapsed <= 360; elapsed += 30 {
		tail := fmt.Sprintf("working (%ds)", elapsed)
		kind := s.Observe(oddT0.Add(time.Duration(elapsed)*time.Second), "working", tail, true)
		want := ""
		if elapsed >= 360 {
			want = Frozen
		}
		if kind != want {
			t.Fatalf("at %ds = %q, want %q", elapsed, kind, want)
		}
	}
	// A run whose working ticks span 4m59s never reaches the bound.
	var short State
	for _, elapsed := range []int{0, 150, 299} {
		kind := short.Observe(oddT0.Add(time.Duration(elapsed)*time.Second), "working", "working (9s)", true)
		if kind != "" {
			t.Fatalf("at %ds of a 4m59s run = %q, want no count", elapsed, kind)
		}
	}
}

// TestOddMinSpacing pins oddMinSpacing: a wake tick closer to the last tick
// taken than the spacing is not a new tick for the detector, while any tick that
// is not a working one still resets at once.
func TestOddMinSpacing(t *testing.T) {
	if oddMinSpacing != 25*time.Second {
		t.Fatalf("oddMinSpacing = %v, want 25s (proposal inside the design, architect BLOCKING 2)", oddMinSpacing)
	}
	o1 := strings.Join(oddPunctuationLines(TailLines), "\n")

	// Ticks every 5 s: the detector takes the ones at 0, 25 and 50 s.
	var s State
	var counted []string
	for elapsed := 0; elapsed <= 60; elapsed += 5 {
		kind := s.Observe(oddT0.Add(time.Duration(elapsed)*time.Second), "working", o1, true)
		if kind != "" {
			counted = append(counted, fmt.Sprintf("%ds: %s", elapsed, kind))
		}
	}
	if len(counted) != 1 || counted[0] != "50s: "+Degenerate {
		t.Fatalf("counts at 5 s spacing = %v, want [50s: %s]", counted, Degenerate)
	}

	// The same tail on ticks at 0, 30 and 60 s counts on the third tick.
	var spaced State
	for i, elapsed := range []int{0, 30, 60} {
		kind := spaced.Observe(oddT0.Add(time.Duration(elapsed)*time.Second), "working", o1, true)
		want := ""
		if elapsed == 60 {
			want = Degenerate
		}
		if kind != want {
			t.Fatalf("tick %d at %ds = %q, want %q", i+1, elapsed, kind, want)
		}
	}

	// One idle tick 5 s after a working tick resets at once, though the spacing
	// would have skipped a working tick there.
	var reset State
	if kind := reset.Observe(oddT0, "working", o1, true); kind != "" {
		t.Fatalf("first tick = %q, want no count", kind)
	}
	if kind := reset.Observe(oddT0.Add(5*time.Second), "idle", o1, true); kind != "" {
		t.Fatalf("idle tick = %q, want no count", kind)
	}
	if kind := reset.Observe(oddT0.Add(35*time.Second), "working", o1, true); kind != "" {
		t.Fatalf("working tick after the reset = %q, want no count", kind)
	}
	if kind := reset.Observe(oddT0.Add(65*time.Second), "working", o1, true); kind != "" {
		t.Fatalf("second working tick after the reset = %q, want no count", kind)
	}
}

// TestOddHoldTicks pins oddHoldTicks: a hold that breaks starts again at zero.
func TestOddHoldTicks(t *testing.T) {
	if oddHoldTicks != 3 {
		t.Fatalf("oddHoldTicks = %d, want 3 (design and D-565)", oddHoldTicks)
	}
	o1 := strings.Join(oddPunctuationLines(TailLines), "\n")
	tails := []string{o1, o1, "a calm screen here", o1, o1, o1}
	for i, kind := range oddRun(tails, 30*time.Second) {
		want := ""
		if i == 5 {
			want = Degenerate
		}
		if kind != want {
			t.Fatalf("tick %d = %q, want %q", i+1, kind, want)
		}
	}
}

// TestOddNotWorkingResets checks that a tick that is not a readable working one
// clears the hold counts and the O3 clock, at once.
func TestOddNotWorkingResets(t *testing.T) {
	o1 := strings.Join(oddPunctuationLines(TailLines), "\n")
	breaks := []struct {
		name     string
		status   string
		readable bool
	}{
		{"idle", "idle", true},
		{"blocked", "blocked", true},
		{"unknown", "unknown", true},
		{"unreadable", "working", false},
	}
	for _, br := range breaks {
		var s State
		var counted []string
		feed := func(step int, status string, readable bool) {
			kind := s.Observe(oddT0.Add(time.Duration(step)*30*time.Second), status, o1, readable)
			if kind != "" {
				counted = append(counted, kind)
			}
		}
		feed(0, "working", true)
		feed(1, "working", true)
		feed(2, br.status, br.readable)
		feed(3, "working", true)
		feed(4, "working", true)
		if len(counted) != 0 {
			t.Fatalf("%s tick: counts %v, want none", br.name, counted)
		}
	}

	// The O3 clock restarts after the reset: a frozen screen with one idle tick
	// at 3m00s counts first at 9m30s.
	var s State
	var counted []int
	for elapsed := 0; elapsed <= 600; elapsed += 30 {
		status := "working"
		if elapsed == 180 {
			status = "idle"
		}
		kind := s.Observe(oddT0.Add(time.Duration(elapsed)*time.Second), status, "same frozen screen", true)
		if kind != "" {
			counted = append(counted, elapsed)
		}
	}
	if len(counted) != 1 || counted[0] != 570 {
		t.Fatalf("O3 counts (s) = %v, want [570]", counted)
	}
}

// TestOddResetsAfterSighting checks that a count clears the memory, so the next
// count needs a fresh build-up and O3 never counts on an O1 screen.
func TestOddResetsAfterSighting(t *testing.T) {
	o1 := strings.Join(oddPunctuationLines(TailLines), "\n")
	got := oddRun(oddRepeated(o1, 6), 30*time.Second)
	for i, kind := range got {
		want := ""
		if i == 2 || i == 5 {
			want = Degenerate
		}
		if kind != want {
			t.Fatalf("tick %d = %q, want %q", i+1, kind, want)
		}
	}
	// The same static screen for 8 minutes: each O1 count restarts the O3 clock,
	// so O3 never counts on it.
	for i, kind := range oddRun(oddRepeated(o1, 17), 30*time.Second) {
		if kind == Frozen {
			t.Fatalf("tick %d = %q on an O1 screen, want no %q", i+1, kind, Frozen)
		}
	}
}

// TestOddNormalizeTail checks the masking O2 and O3 read: the digits and the
// spinner glyphs change every tick, the normalised text does not.
func TestOddNormalizeTail(t *testing.T) {
	same := []struct{ a, b string }{
		{"elapsed 9s\n", "elapsed 10s  \n"},
		{"⠋ Working", "⠙ Working"},
		{"✻ Thinking", "· Thinking"},
	}
	for _, c := range same {
		if normalizeTail(c.a) != normalizeTail(c.b) {
			t.Fatalf("normalizeTail(%q) = %q, normalizeTail(%q) = %q, want the same",
				c.a, normalizeTail(c.a), c.b, normalizeTail(c.b))
		}
	}
	if normalizeTail("abc") == normalizeTail("abd") {
		t.Fatalf("normalizeTail(\"abc\") and normalizeTail(\"abd\") are the same, want different")
	}
	if got := normalizeTail("12:05:59"); got != "#:#:#" {
		t.Fatalf("normalizeTail(\"12:05:59\") = %q, want %q", got, "#:#:#")
	}
}

// TestOddBlinkingToolBullet: the bullet Claude Code blinks in front of a
// running tool (U+23FA, then one space) is one screen, so a pane that runs a
// long tool is never O2. The tails are the two blink states of the probe's
// pane, digits differing as the elapsed time grows.
func TestOddBlinkingToolBullet(t *testing.T) {
	on := "\u23fa Running 1 shell command \u00b7 2m 3s\u2026\n  \u23bf  $ go test ./... (2m 3s)\n"
	off := "  Running 1 shell command \u00b7 2m 33s\u2026\n  \u23bf  $ go test ./... (2m 33s)\n"
	if got, want := normalizeTail(on), normalizeTail(off); got != want {
		t.Fatalf("normalizeTail(on) = %q, normalizeTail(off) = %q, want the same", got, want)
	}
	tails := []string{on, off, on, off, on, off, on, off}
	for i, kind := range oddRun(tails, 30*time.Second) {
		if kind != "" {
			t.Fatalf("tick %d: kind %q, want none for a blinking tool bullet", i, kind)
		}
	}
	if normalizeTail("\u23fa a") == normalizeTail("* a") {
		t.Fatal("the blinking bullet normalises like a spinner glyph, want a space")
	}
}
