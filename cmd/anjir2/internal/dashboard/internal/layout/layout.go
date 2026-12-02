// Package layout draws one frame of anjir2 dashboard from quota lines: a pure
// function of the lines, the terminal width and the read time. It does no I/O
// and reads no clock. It has three forms: wide (80 columns and more), narrow
// (under 80, or Compact) and one line per account (under 60).
package layout

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// Form thresholds of decision 7: under narrowBelow the narrow corrections
// apply, under lineBelow each account takes one line and no bar.
const (
	narrowBelow = 80
	lineBelow   = 60
)

// Bar limits (decision 7 as changed by D-1895 and D-1897): the bar takes the
// columns left after every other field of the widest row, within these bounds.
const (
	barFloor = 8
	barCap   = 30
)

// Fixed lines of every frame (D-1904, D-1905).
const (
	footer = "q quit · r read now"
	legend = "1mo: kenari monthly allowance"
)

const gap = "  "

// ANSI colours of the status words and the muted lines.
const (
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	dim    = "\x1b[2m"
	reset  = "\x1b[0m"
)

// Input is everything one frame shows.
type Input struct {
	Lines   []quota.Line
	Width   int
	Updated time.Time // when Lines were read; zero shows "loading…"
	Now     time.Time // the clock that decides expired rows
	Color   bool
	Compact bool // the narrow form at any width (decision 5)
	Full    bool // a bar of 30 cells in every form; rows may clip right (decision 5)
}

// row is one window of one account, ready to draw.
type row struct {
	label, window, pct, source, status, resets string
	state                                      string  // ok, stale or waiting: the colour key
	used, of                                   float64 // the bar fills used/of; of 0 is an empty bar
	first                                      bool
}

// Frame returns the frame text, lines joined by "\n", with no trailing newline.
func Frame(in Input) string {
	narrow := in.Compact || in.Width < narrowBelow
	rows := rowsOf(in.Lines, in.Now, narrow)
	// Full wins under 60 too: bars of 30, long rows cut at the right (D-1914).
	if in.Width < lineBelow && !in.Full {
		return lineFrame(in, rows)
	}
	sep := gap // between source, status and reset text
	if narrow {
		sep = " "
	}
	var labelW, windowW, pctW, sourceW, statusW int
	for _, r := range rows {
		labelW = max(labelW, width(r.label))
		windowW = max(windowW, width(r.window))
		pctW = max(pctW, width(r.pct))
		sourceW = max(sourceW, width(r.source))
		statusW = max(statusW, width(r.status))
	}
	pad := func(s string, w int) string { return s + strings.Repeat(" ", w-width(s)) }
	before := func(r row) string {
		return pad(r.label, labelW) + gap + pad(r.window, windowW) + gap +
			strings.Repeat(" ", pctW-width(r.pct)) + r.pct + gap
	}
	after := func(r row) string {
		s := ""
		if r.first {
			s = pad(r.source, sourceW) + sep + pad(r.status, statusW) + sep
		} else if r.resets != "" {
			s = strings.Repeat(" ", sourceW+statusW+2*width(sep))
		}
		if s == "" && r.resets == "" {
			return ""
		}
		return gap + strings.TrimRight(s+r.resets, " ")
	}
	otherMax := 0
	for _, r := range rows {
		otherMax = max(otherMax, width(before(r))+2+width(after(r)))
	}
	bar := max(barFloor, min(barCap, in.Width-otherMax))
	if in.Full {
		bar = barCap
	}
	body := make([]string, 0, len(rows))
	for _, r := range rows {
		body = append(body, before(r)+"["+cells(r.used, r.of, bar)+"]"+after(r))
	}
	out := frameLines(in, narrow, body)
	if in.Color {
		// The status column starts after the bar, a gap, the source column and sep.
		colour(out, rows, func(int) int { return width(before(rows[0])) + bar + 2 + width(gap) + sourceW + width(sep) })
	}
	return strings.Join(out, "\n")
}

// lineFrame is the form under 60 columns: one line per account, no bar and no
// reset text; "~" before the mark shows a stale account.
func lineFrame(in Input, rows []row) string {
	type account struct {
		first row
		parts []string
	}
	var accts []account
	var labelW, partsW int
	pctW := 3 // at least a two-digit percent, so a dash keeps its blank % cell
	hasPct, hasCount := false, false
	var windowW []int // the widest window name at each position
	for _, r := range rows {
		if r.first {
			accts = append(accts, account{first: r})
			labelW = max(labelW, width(r.label))
		}
		a := &accts[len(accts)-1]
		if len(a.parts) == len(windowW) {
			windowW = append(windowW, 0)
		}
		windowW[len(a.parts)] = max(windowW[len(a.parts)], width(r.window))
		a.parts = append(a.parts, "")
		pctW = max(pctW, width(r.pct))
		hasPct = hasPct || strings.HasSuffix(r.pct, "%")
		hasCount = hasCount || strings.Contains(r.pct, "/")
	}
	// A dash stands under the last digit: before the % cell when any reading
	// is a percent (or none is a count), at the end when every reading counts.
	dash := strings.Repeat(" ", pctW-2) + "- "
	if hasCount && !hasPct {
		dash = strings.Repeat(" ", pctW-1) + "-"
	}
	marks := make([]string, len(accts))
	body := make([]string, 0, len(accts))
	i := 0
	for k := range accts {
		a := &accts[k]
		for j := range a.parts {
			r := rows[i]
			i++
			used := strings.Repeat(" ", pctW-width(r.pct)) + r.pct
			if r.pct == "-" {
				used = dash
			}
			a.parts[j] = r.window + strings.Repeat(" ", windowW[j]-width(r.window)) + " " + used
		}
		partsW = max(partsW, width(strings.Join(a.parts, " · ")))
	}
	for k, a := range accts {
		marks[k] = "●"
		if a.first.state == "stale" {
			marks[k] = "~●"
		}
		parts := strings.Join(a.parts, " · ")
		line := a.first.label + strings.Repeat(" ", labelW-width(a.first.label)) + " " +
			strings.Repeat(" ", 2-width(marks[k])) + marks[k] + gap +
			parts + strings.Repeat(" ", partsW-width(parts)) + gap + a.first.source
		body = append(body, line)
	}
	out := frameLines(in, true, body)
	if in.Color {
		firsts := make([]row, len(accts))
		for k, a := range accts {
			firsts[k] = a.first
			firsts[k].status = marks[k]
		}
		colour(out, firsts, func(k int) int { return labelW + 3 - width(marks[k]) })
	}
	return strings.Join(out, "\n")
}

// frameLines puts the header, the body rows, the legend and the footer
// together, each line clipped to the width.
func frameLines(in Input, narrow bool, body []string) []string {
	stamp := "loading…"
	if !in.Updated.IsZero() {
		stamp = "updated " + in.Updated.Format("15:04:05")
		if narrow {
			stamp = "updated " + in.Updated.Format("15:04")
		}
	}
	out := []string{clip("anjir2 dashboard  "+stamp+" · quota used", in.Width), ""}
	for _, b := range body {
		out = append(out, clip(b, in.Width))
	}
	out = append(out, "")
	if hasKenariMonth(in.Lines) {
		out = append(out, clip(legend, in.Width))
	}
	return append(out, clip(footer, in.Width))
}

// rowsOf turns lines into rows: the lines of one account are adjacent in the
// engine's order; the account's first row carries the label, source and status.
func rowsOf(lines []quota.Line, now time.Time, narrow bool) []row {
	rows := make([]row, 0, len(lines))
	for i, l := range lines {
		first := i == 0 || l.Lane != lines[i-1].Lane || l.Account != lines[i-1].Account
		live := l.State == "ok" || l.State == "stale"
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			live = false
		}
		r := row{window: l.Window, pct: "-", first: first}
		if first {
			r.label, r.source, r.status = label(l), l.Source, statusOf(l.State, live)
			r.state = r.status
			if r.state == "waiting…" {
				r.state = "waiting"
			}
			if narrow {
				r.label, r.status = shortLabel(l), "●" // status by colour only
			}
			if r.source == "" {
				r.source = "-"
			}
		}
		if live {
			r.pct, r.used, r.of = amount(l, narrow)
			if !l.Resets.IsZero() {
				r.resets = "resets " + resetText(l.Window, l.Resets) + " UTC"
				if narrow {
					r.resets = resetText(l.Window, l.Resets)
				}
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// label names an account: the lane, then the account with a leading
// "<lane>:" dropped and ":" written "-"; a command provider's "cmd" account and
// an empty one show the lane alone.
func label(l quota.Line) string {
	a := strings.TrimPrefix(l.Account, l.Lane+":")
	if a == "" || a == "cmd" {
		return l.Lane
	}
	return l.Lane + "-" + strings.ReplaceAll(a, ":", "-")
}

// shortLanes are the shorter lane names of the narrow forms (decision 7:
// kenari-pi-b becomes knr-pi-b); other lanes keep their names.
var shortLanes = map[string]string{"kenari": "knr"}

// shortLabel matches the line's lane exactly, so a lane such as kenari-extra
// keeps its name; the account part of the label stays.
func shortLabel(l quota.Line) string {
	if s, ok := shortLanes[l.Lane]; ok {
		return s + strings.TrimPrefix(label(l), l.Lane)
	}
	return label(l)
}

// statusOf is the status word: ok, stale, or waiting… for a line with no
// usable reading (unknown, or expired against the frame's clock).
func statusOf(state string, live bool) string {
	switch {
	case !live:
		return "waiting…"
	case state == "stale":
		return "stale"
	}
	return "ok"
}

// amount is the used text of a live line and the share of its bar, used of
// of: a percent with one decimal of 100 (whole, rounded half up, in the narrow
// forms), or used/limit where the provider counts (zai).
func amount(l quota.Line, narrow bool) (string, float64, float64) {
	switch {
	case l.HasUsedPct && narrow:
		return fmt.Sprintf("%.0f%%", math.Floor(l.UsedPct+0.5)), l.UsedPct, 100
	case l.HasUsedPct:
		return fmt.Sprintf("%.1f%%", l.UsedPct), l.UsedPct, 100
	case l.HasUsed && l.Limit > 0:
		return fmt.Sprintf("%d/%d", l.Used, l.Limit), float64(l.Used), float64(l.Limit)
	}
	return "-", 0, 0
}

// resetText is the reset time in UTC: the clock for 5h, the weekday and clock
// for 1wk, the date and clock for any other window.
func resetText(window string, t time.Time) string {
	t = t.UTC()
	switch window {
	case "5h":
		return t.Format("15:04")
	case "1wk":
		return t.Format("Mon 15:04")
	}
	return t.Format("Jan 2 15:04")
}

// cells draws a bar of n cells, filled by round half up of used/of × n. The
// share is held to 0..1 before any conversion: nothing used, a negative or NaN
// value and no limit give an empty bar, used at or over the limit a full one.
// used×n/of keeps a tie such as 58% of 25 cells (14.5) exact.
func cells(used, of float64, n int) string {
	full := 0
	switch {
	case !(of > 0) || !(used > 0):
	case used >= of:
		full = n
	default:
		full = min(n, int(math.Floor(used*float64(n)/of+0.5)))
	}
	return strings.Repeat("█", full) + strings.Repeat("░", n-full)
}

// clip cuts a line longer than w to w columns, the last one "…". A width of
// 0 or less is no limit.
func clip(s string, w int) string {
	if width(s) <= w || w < 1 {
		return s
	}
	r := []rune(s)
	return string(r[:w-1]) + "…"
}

// hasKenariMonth reports whether a kenari 1mo window is shown.
func hasKenariMonth(lines []quota.Line) bool {
	for _, l := range lines {
		if l.Lane == "kenari" && l.Window == "1mo" {
			return true
		}
	}
	return false
}

// colour wraps the status of each account's first row (it starts at column
// col(i) of body row i) and the muted lines in ANSI codes; the text without the
// codes is the frame without colour. A clipped status stays plain.
func colour(out []string, rows []row, col func(int) int) {
	codes := map[string]string{"ok": green, "stale": yellow, "waiting": dim}
	for i, r := range rows {
		line := []rune(out[i+2])
		c := col(i)
		end := c + width(r.status)
		if !r.first || end > len(line) || string(line[c:end]) != r.status {
			continue
		}
		out[i+2] = string(line[:c]) + codes[r.state] + r.status + reset + string(line[end:])
	}
	for i := len(out) - 2; i < len(out); i++ {
		if out[i] != "" {
			out[i] = dim + out[i] + reset
		}
	}
}

// width is the number of terminal columns of s: one per rune.
func width(s string) int { return utf8.RuneCountInString(s) }
