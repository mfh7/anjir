// Package odd is the odd detector of the loop watchdog. It reads the tail the
// observer already holds for one run pane and finds three odd behaviours
// (D-563, D-565):
//
//	O1 degenerate output: a screen of almost no characters, or one line repeated.
//	O2 cycling screen: two screens that come back in turn.
//	O3 frozen behind a timer: one screen, unchanged, for oddFrozenFor.
//
// Every kind must hold on oddHoldTicks consecutive working ticks before it
// counts. The detector has no effect of its own: it keeps a small memory per
// run and reports the kind that counted on this tick. DEGEN1b's mark and the
// flow guard are the readers of that report. The thresholds live here as
// constants, one place, each with the source that set it.
package odd

import (
	"hash/fnv"
	"strings"
	"time"
)

const (
	// TailLines is how many non-blank tail lines O1 reads: the last 20 of
	// the tail the observer already holds (design, "Which odd behaviours" O1).
	TailLines = 20
	// oddMaxChars is how many distinct non-space runes those 20 lines may hold
	// together for O1 rule (a) (design).
	oddMaxChars = 2
	// oddRepeatLines is how often one line must occur among them for O1 rule
	// (b) (design).
	oddRepeatLines = 10
	// oddCycleTicks is the length of the O2 window in ticks, about 2 minutes at
	// the 30 s interval (D-565: "O2: window 4 ticks (2 min), not 10, then the
	// usual 3-tick confirm").
	oddCycleTicks = 4
	// oddCycleValues is how many distinct screens the O2 window must hold,
	// exactly two (design). One screen is O3's case: counting it as O2 would
	// interrupt the 2m25s test command D-565 names as legitimate.
	oddCycleValues = 2
	// oddCycleChanges is how often the value must change between neighbouring
	// window entries for O2, so a value comes back (A,B,A) instead of two calm
	// phases A then B (design, architect, D-610 follow-up). Known miss: a cycle
	// of two ticks per value (A,A,B,B,A,A) never counts. A miss, not a false
	// positive.
	oddCycleChanges = 2
	// oddFrozenFor is how long one screen must stay unchanged for O3, 5 minutes
	// (D-565: "O3: 5 min, not stall_after_minutes (10) ... Keep
	// stall_after_minutes itself unchanged for the existing stall rule").
	// stall_after_minutes is not read here.
	oddFrozenFor = 5 * time.Minute
	// oddHoldTicks is how many consecutive ticks a kind must hold before it
	// counts, 3, about 1.5 minutes (design and D-565, "the usual 3-tick
	// confirm").
	oddHoldTicks = 3

	// oddMinSpacing is the least time between two ticks the detector takes into
	// its memory (proposal inside the design, architect BLOCKING 2): 3
	// consecutive ticks means 1.5 min at the 30 s interval, and a wake tick
	// closer than this is not a new tick for the detector.
	oddMinSpacing = 25 * time.Second

	// Degenerate, Cycling and Frozen are the kinds as the design names
	// them and as DEGEN1b's mark writes them.
	Degenerate = "O1"
	Cycling    = "O2"
	Frozen     = "O3"
)

// oddSpinnerGlyphs are the spinner runes a TUI redraws while it works
// (proposal), besides the Braille block U+2800-U+28FF. Unmasked, a redrawn
// spinner would look like a changed screen and a still one like a frozen
// screen.
const oddSpinnerGlyphs = "✻✽✶✳✢·●○◐◓◑◒"

// State is the detector's memory of one run. It lives in memory only, like
// the observer's seen map: a restarted watchdog starts every run's memory
// empty.
type State struct {
	// holds counts the consecutive ticks each kind has held, in the order O1,
	// O2, O3.
	holds [3]int
	// window holds the hashes of the newest oddCycleTicks normalised tails (O2).
	window []uint64
	// frozen is the hash of the normalised tail O3 watches, frozenSince the tick
	// it was first seen with that hash. frozenKnown is false before the first
	// working tick and after a reset.
	frozen      uint64
	frozenSince time.Time
	frozenKnown bool
	// lastTick is the time of the last working, readable tick taken into the
	// memory. A tick closer than oddMinSpacing to it is not a new tick.
	lastTick time.Time
}

// Observe takes one tick for the run and returns the kind that counted on it
// ("" for none). It reads only the pane status, the tail and whether the tail
// read succeeded, so it makes no source call. A tick that is not a readable
// working tick resets the memory (proposal: a broken streak is not
// "consecutive"), and a tick closer than oddMinSpacing to the last one taken
// leaves it unchanged. On the tick a hold count reaches oddHoldTicks the first
// kind of O1, O2, O3 counts, and the whole memory resets, so the next count of
// the run needs a fresh build-up.
func (s *State) Observe(now time.Time, status, tail string, readable bool) string {
	if status != "working" || !readable {
		s.reset()
		return ""
	}
	if !s.lastTick.IsZero() && now.Sub(s.lastTick) < oddMinSpacing {
		return ""
	}
	s.lastTick = now

	norm := normalizeTail(tail)
	h := hashTail(norm)
	if len(s.window) == oddCycleTicks {
		copy(s.window, s.window[1:])
		s.window[oddCycleTicks-1] = h
	} else {
		s.window = append(s.window, h)
	}
	// The O3 clock starts at the first working tick that shows this screen and
	// restarts at the first tick that shows another one.
	if !s.frozenKnown || h != s.frozen {
		s.frozen = h
		s.frozenSince = now
		s.frozenKnown = true
	}

	held := [3]bool{
		degenerate(tail),
		s.cycling(),
		now.Sub(s.frozenSince) >= oddFrozenFor,
	}
	for i, ok := range held {
		if ok {
			s.holds[i]++
		} else {
			s.holds[i] = 0
		}
	}
	kinds := [3]string{Degenerate, Cycling, Frozen}
	for i, kind := range kinds {
		if s.holds[i] >= oddHoldTicks {
			s.reset()
			return kind
		}
	}
	return ""
}

// reset clears the run's odd memory: no hold counts, an empty O2 window, no O3
// clock. lastTick stays, so a wake tick right after a reset is still not a new
// tick for the detector.
func (s *State) reset() {
	s.holds = [3]int{}
	s.window = s.window[:0]
	s.frozen = 0
	s.frozenSince = time.Time{}
	s.frozenKnown = false
}

// cycling reports whether the O2 window holds exactly oddCycleValues distinct
// screens and the value changes between neighbours at least oddCycleChanges
// times.
func (s *State) cycling() bool {
	if len(s.window) < oddCycleTicks {
		return false
	}
	seen := make(map[uint64]bool, oddCycleTicks)
	changes := 0
	for i, h := range s.window {
		seen[h] = true
		if i > 0 && h != s.window[i-1] {
			changes++
		}
	}
	return len(seen) == oddCycleValues && changes >= oddCycleChanges
}

// degenerate reports whether the raw tail is O1: a screen of at most
// oddMaxChars distinct non-space runes over TailLines lines (rule a), or one
// line repeated oddRepeatLines times among them (rule b). Only the last
// TailLines non-blank lines count; a line of nothing but spaces and
// box-drawing runes is blank, because a TUI's empty panel borders are not
// repeated lines.
func degenerate(tail string) bool {
	lines := oddNonBlankLines(tail)
	if len(lines) > TailLines {
		lines = lines[len(lines)-TailLines:]
	}
	if len(lines) == TailLines {
		chars := make(map[rune]bool, oddMaxChars)
		for _, line := range lines {
			for _, r := range line {
				if r != ' ' {
					chars[r] = true
				}
			}
		}
		if len(chars) <= oddMaxChars {
			return true
		}
	}
	counts := make(map[string]int, len(lines))
	for _, line := range lines {
		key := strings.TrimSpace(line)
		counts[key]++
		if counts[key] >= oddRepeatLines {
			return true
		}
	}
	return false
}

// oddNonBlankLines splits the tail into lines, trims each line's trailing
// spaces, tabs and "\r", and drops the blank ones.
func oddNonBlankLines(tail string) []string {
	var out []string
	for _, line := range strings.Split(tail, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if oddBlankLine(line) {
			continue
		}
		out = append(out, line)
	}
	return out
}

// oddBlankLine reports whether the line holds only spaces and box-drawing runes
// (U+2500-U+257F).
func oddBlankLine(line string) bool {
	for _, r := range line {
		if r == ' ' || (r >= 0x2500 && r <= 0x257F) {
			continue
		}
		return false
	}
	return true
}

// normalizeTail prepares a tail for the O2 and O3 hashes: each line loses its
// trailing spaces, tabs and "\r", each maximal run of ASCII digits becomes one
// "#" (so "9s" and "10s" are the same text), each spinner glyph becomes "*"
// and the blinking tool bullet becomes a space. The lines are joined again
// with "\n". O1 reads the raw tail instead.
func normalizeTail(tail string) string {
	lines := strings.Split(tail, "\n")
	for i, line := range lines {
		lines[i] = normalizeLine(strings.TrimRight(line, " \t\r"))
	}
	return strings.Join(lines, "\n")
}

// normalizeLine masks the digits and the spinner glyphs of one line.
func normalizeLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	digits := false
	for _, r := range line {
		switch {
		case r >= '0' && r <= '9':
			if !digits {
				b.WriteByte('#')
				digits = true
			}
		case oddSpinnerRune(r):
			b.WriteByte('*')
			digits = false
		case r == oddBlinkGlyph:
			b.WriteByte(' ')
			digits = false
		default:
			b.WriteRune(r)
			digits = false
		}
	}
	return b.String()
}

// oddBlinkGlyph is the bullet a TUI blinks in front of a running tool (Claude
// Code's U+23FA, drawn and then replaced by one space, probe 2026-11-28). It
// becomes a space, so its two blink states are one screen for O2 and O3.
const oddBlinkGlyph = '⏺'

// oddSpinnerRune reports whether r is one of the spinner glyphs.
func oddSpinnerRune(r rune) bool {
	if r >= 0x2800 && r <= 0x28FF {
		return true
	}
	return strings.ContainsRune(oddSpinnerGlyphs, r)
}

// hashTail hashes a normalised tail, so an unchanged screen is cheap to compare.
func hashTail(tail string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(tail))
	return h.Sum64()
}
