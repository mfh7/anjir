// Package layout draws one frame of anjir2 dashboard from quota lines: a pure
// function of the lines, the terminal width and the clocks it is given. It
// does no I/O and reads no clock. From 60 columns each account is a block, a
// header line and one row per window (the approved mockup, D-1979); under 80,
// or Compact, the block takes the narrow corrections; under 60 each account
// takes one line.
package layout

import (
	"fmt"
	"math"
	"strconv"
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

// row is one window of one account, ready to draw. The first row of an
// account carries its header fields: label, plan, updated and status.
type row struct {
	label, plan, updated, status string
	window, pct, left, end       string  // left is the countdown to the reset
	state                        string  // ok, stale or waiting: the colour key
	used, of                     float64 // the bar fills used/of; of 0 is an empty bar
	first                        bool
	source                       string // the line form's source column
}

// Frame returns the frame text, lines joined by "\n", with no trailing newline.
func Frame(in Input) string {
	narrow := in.Compact || in.Width < narrowBelow
	rows := rowsOf(in.Lines, in.Now, narrow)
	// Full wins under 60 too: bars of 30, long rows cut at the right (D-1914).
	if in.Width < lineBelow && !in.Full {
		return lineFrame(in, rows)
	}
	var windowW, pctW, leftW int
	for _, r := range rows {
		windowW = max(windowW, width(r.window))
		pctW = max(pctW, width(r.pct))
		leftW = max(leftW, width(r.left))
	}
	pad := func(s string, w int) string { return s + strings.Repeat(" ", w-width(s)) }
	lpad := func(s string, w int) string { return strings.Repeat(" ", w-width(s)) + s }
	before := func(r row) string { return gap + pad(r.window, windowW) + " [" }
	after := func(r row) string {
		return "]" + gap + lpad(r.pct, pctW) + gap + lpad(r.left, leftW) + gap + r.end
	}
	otherMax := 0
	for _, r := range rows {
		otherMax = max(otherMax, width(before(r))+width(after(r)))
	}
	bar := max(barFloor, min(barCap, in.Width-otherMax))
	if in.Full {
		bar = barCap
	}
	var body []string
	heads := map[int]row{} // body index of each account header
	for i, r := range rows {
		if r.first {
			if i > 0 {
				body = append(body, "")
			}
			heads[len(body)] = r
			body = append(body, header(r))
		}
		body = append(body, before(r)+cells(r.used, r.of, bar)+after(r))
	}
	out := frameLines(in, narrow, false, body)
	if in.Color {
		for i, r := range heads {
			if out[i+2] == header(r) { // a clipped header stays plain
				out[i+2] = colourHeader(r)
			}
		}
		colour(out, nil, nil) // the muted lines
	}
	return strings.Join(out, "\n")
}

// header is an account's first line: its label, " - " and the plan when one
// is known, the time of its reading when it has one, and its status.
func header(r row) string {
	h := r.label
	if r.plan != "" {
		h += " - " + r.plan
	}
	if r.updated != "" {
		h += gap + r.updated
	}
	return h + gap + r.status
}

// colourHeader is the header with its status in the status colour; the text
// without the codes is header(r).
func colourHeader(r row) string {
	h := header(r)
	return h[:len(h)-len(r.status)] + statusCodes[r.state] + r.status + reset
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
	pctW := 3         // at least a two-digit percent, so a dash keeps its blank % cell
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
	}
	// A dash stands under the last digit, before the % cell: every reading is
	// a percent, a count's too (amount).
	dash := strings.Repeat(" ", pctW-2) + "- "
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
	out := frameLines(in, true, true, body)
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

// frameLines puts the title, the body lines, the legend and the footer
// together, each line clipped to the width. The title names the read time
// only in the line form (stamped): the blocks carry it in each header.
func frameLines(in Input, narrow, stamped bool, body []string) []string {
	title := "anjir2 dashboard · quota used"
	switch {
	case in.Updated.IsZero():
		title = "anjir2 dashboard  loading… · quota used"
	case stamped && narrow:
		title = "anjir2 dashboard  updated " + in.Updated.Format("15:04") + " · quota used"
	}
	out := []string{clip(title, in.Width), ""}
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
// engine's order; the account's first row carries the header fields.
func rowsOf(lines []quota.Line, now time.Time, narrow bool) []row {
	rows := make([]row, 0, len(lines))
	for i, l := range lines {
		first := i == 0 || l.Lane != lines[i-1].Lane || l.Account != lines[i-1].Account
		live := l.State == "ok" || l.State == "stale"
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			live = false
		}
		source := l.Source
		if source == "" {
			source = "-"
		}
		r := row{window: l.Window, pct: "-", left: "-", end: source, source: source, first: first}
		if first {
			r.label, r.plan, r.status = label(l), l.Plan, statusOf(l.State, live)
			r.state = r.status
			if r.state == "waiting…" {
				r.state = "waiting"
			}
			if live && !l.ReadAt.IsZero() {
				r.updated = "updated " + l.ReadAt.In(now.Location()).Format("15:04:05")
				if narrow {
					r.updated = "updated " + l.ReadAt.In(now.Location()).Format("15:04")
				}
			}
			if narrow {
				r.label, r.status = shortLabel(l), "●" // status by colour only
			}
		}
		if live {
			r.pct, r.used, r.of = amount(l, narrow)
		}
		if r.pct != "-" { // a usable reading: a count with no limit has none
			if !l.Resets.IsZero() {
				r.left = countdown(l.Resets.Sub(now))
			}
			switch {
			case l.HasRemaining:
				r.end = rupiah(l.RemainingRp)
			case l.HasUsed && l.Limit > 0:
				r.end = fmt.Sprintf("%d/%d", l.Used, l.Limit)
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// names are the display names of the built-in lanes (the mockup's provider
// headers); another lane shows its own name.
var names = map[string]string{"claude": "Claude", "openai": "OpenAI", "kenari": "Kenari", "zai": "GLM"}

// label names an account: the lane's display name, then a space and the
// account with a leading "<lane>:" dropped and ":" written "-"; a command
// provider's "cmd" account and an empty one show the name alone.
func label(l quota.Line) string {
	return labelWith(l, names)
}

func labelWith(l quota.Line, names map[string]string) string {
	name, ok := names[l.Lane]
	if !ok {
		name = l.Lane
	}
	a := strings.TrimPrefix(l.Account, l.Lane+":")
	if a == "" || a == "cmd" {
		return name
	}
	return name + " " + strings.ReplaceAll(a, ":", "-")
}

// shortNames are the display names of the narrow forms (decision 7: Kenari
// becomes Knr); a lane is matched exactly, so kenari-extra keeps its name.
var shortNames = map[string]string{"claude": "Claude", "openai": "OpenAI", "kenari": "Knr", "zai": "GLM"}

// shortLabel names an account in the narrow forms.
func shortLabel(l quota.Line) string {
	return labelWith(l, shortNames)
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

// amount is the used percent of a live line and the share of its bar, used
// of of: one decimal (whole, rounded half up, in the narrow forms). A provider
// that counts (zai) shows used/limit as a percent held to 100; its counts go
// to the row end.
func amount(l quota.Line, narrow bool) (string, float64, float64) {
	var p, used, of float64
	switch {
	case l.HasUsedPct:
		p, used, of = l.UsedPct, l.UsedPct, 100
	case l.HasUsed && l.Limit > 0:
		used, of = float64(l.Used), float64(l.Limit)
		p = min(100, used*100/of)
	default:
		return "-", 0, 0
	}
	if narrow {
		return fmt.Sprintf("%.0f%%", math.Floor(p+0.5)), used, of
	}
	return fmt.Sprintf("%.1f%%", p), used, of
}

// countdown is the time left to a reset, cut to the minute: days and hours
// from one day, hours and two-digit minutes from one hour, else minutes.
func countdown(d time.Duration) string {
	m := int64(d / time.Minute)
	switch {
	case m >= 24*60:
		return fmt.Sprintf("%dd%dh", m/(24*60), m%(24*60)/60)
	case m >= 60:
		return fmt.Sprintf("%dh%02dm", m/60, m%60)
	}
	return fmt.Sprintf("%dm", m)
}

// rupiah is an amount of rupiah with thousands commas: Rp1,108,213.
func rupiah(n int64) string {
	sign, u := "", uint64(n)
	if n < 0 {
		sign, u = "-", uint64(-(n+1))+1 // math.MinInt64 has no positive
	}
	s := strconv.FormatUint(u, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "Rp" + sign + s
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

// statusCodes are the ANSI colours of the status words and marks.
var statusCodes = map[string]string{"ok": green, "stale": yellow, "waiting": dim}

// colour wraps the status of each account's first row (it starts at column
// col(i) of body row i) and the muted lines in ANSI codes; the text without the
// codes is the frame without colour. A clipped status stays plain.
func colour(out []string, rows []row, col func(int) int) {
	for i, r := range rows {
		line := []rune(out[i+2])
		c := col(i)
		end := c + width(r.status)
		if !r.first || end > len(line) || string(line[c:end]) != r.status {
			continue
		}
		out[i+2] = string(line[:c]) + statusCodes[r.state] + r.status + reset + string(line[end:])
	}
	for i := len(out) - 2; i < len(out); i++ {
		if out[i] != "" {
			out[i] = dim + out[i] + reset
		}
	}
}

// width is the number of terminal columns of s: one per rune.
func width(s string) int { return utf8.RuneCountInString(s) }
