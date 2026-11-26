package draw

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// providersMinBox is the narrowest width providersBox draws. boxRow always
// draws its two border pieces and the blank after each, four cells together
// (render_box.go), so a narrower box has no room for a provider row.
const providersMinBox = 4

// providerOK is the frame's bold #6fd49a, the colour of an ok row's glyph.
// render.go carries a plain green and no bold one.
const providerOK = "\x1b[1;32m"

// when is the frame's short clock for t: "HH:MM" while t falls on now's local
// day, and "MM-DD HH:MM" otherwise (Q7).
func when(t, now time.Time) string {
	local := t.In(now.Location())
	y, m, d := local.Date()
	if y == now.Year() && m == now.Month() && d == now.Day() {
		return local.Format("15:04")
	}
	return local.Format("01-02 15:04")
}

// providerRow is one provider row of the providers box: one quota lane and
// the models of the day that ran under it (D-1219). The glyph says whether a
// model of the lane is blocked, the name is the lane, and state is the text
// that follows the name column.
type providerRow struct {
	blocked bool
	name    string
	state   []part
}

// providerGlyph is a provider row's mark: a red ✗ when a model of the lane is
// blocked and a bold green ✓ otherwise.
func providerGlyph(pr providerRow) part {
	if pr.blocked {
		return part{"✗ ", ticketRed}
	}
	return part{"✓ ", providerOK}
}

// providersBox is the providers box at width cells: its border rows, one row
// per quota lane, then, in the wide form, the not_during rows, and the
// bottom border. titled adds " · quota and errors" to the title. The wide form
// reads s.OffHours and the narrow one does not, because the approved narrow
// frames have no such row (Q8 b). It is nil when the box has neither a provider
// row nor an off row that fits, or when the width leaves no cell for a content
// row.
func providersBox(s board.Snapshot, width int, titled, wide bool, now time.Time) []row {
	if width < providersMinBox {
		return nil
	}
	models := providerRows(s.Providers, s.Usage, now)
	inner := width - 4
	var off []string
	if wide {
		off = offRowTexts(s.OffHours, inner, now)
	}
	if len(models) == 0 && len(off) == 0 {
		return nil
	}

	// The aligned form gives every state the same column, one cell past the
	// longest name. A single row that would not fit there makes the whole box
	// unaligned, so its rows read glyph, name, blank, state (Q4).
	column := 0
	for _, pr := range models {
		column = max(column, Cells(pr.name))
	}
	aligned := true
	for _, pr := range models {
		if 2+column+1+partsWidth(pr.state) > inner {
			aligned = false
			break
		}
	}

	title := []part{{"providers", bold}}
	if titled {
		title = append(title, part{" · quota and errors", dim})
	}
	out := make([]row, 0, len(models)+2)
	out = append(out, boxTop(title, width, dim))
	for _, pr := range models {
		glyph := providerGlyph(pr)
		if aligned {
			pad := strings.Repeat(" ", column+1-Cells(pr.name))
			content := []part{glyph, {pr.name + pad, ""}}
			content = append(content, pr.state...)
			out = append(out, boxRow(content, width, dim))
			continue
		}
		content := []part{glyph, {pr.name, ""}, {" ", ""}}
		content = append(content, pr.state...)
		if partsWidth(content) <= inner {
			out = append(out, boxRow(content, width, dim))
			continue
		}
		// The row does not fit in one line: the glyph and the name keep their
		// line and the state moves to the next, under four dim blanks.
		out = append(out, boxRow([]part{glyph, {pr.name, ""}}, width, dim))
		out = append(out, boxRow(append([]part{{"    ", dim}}, pr.state...), width, dim))
	}
	for _, text := range off {
		out = append(out, boxRow([]part{{text, dim}}, width, dim))
	}
	out = append(out, boxBottom(width, dim))
	return out
}

// offGroup is one not_during row before layout: the provider it belongs to, the
// windows its models share, and the models themselves.
type offGroup struct {
	provider string
	windows  []string
	models   []string
}

// name is what the group's row shows: the provider with "/*" for a group of
// two or more models, and the model itself for a group of one.
func (g offGroup) name() string {
	if len(g.models) > 1 {
		return sanitize(g.provider) + "/*"
	}
	return sanitize(g.models[0])
}

// offRowTexts is the wide box's not_during rows, by name. A row wider than
// inner cells is left out rather than cut: a cut window list would name hours a
// reader cannot see. That is how Busy's 42-cell box drops its row.
func offRowTexts(entries []board.OffHours, inner int, now time.Time) []string {
	var out []string
	for _, g := range offGroups(entries) {
		text := "  " + g.name() + " off " + strings.Join(zoneWords(g.windows, now), ", ") + " (not_during)"
		if Cells(text) > inner {
			continue
		}
		out = append(out, text)
	}
	return out
}

// offGroups folds the off-hours entries into groups: one group holds the
// entries of one provider that share exactly one window list, in the same
// order. An entry with no window names no row, and a model with no "/" is its
// own provider. The groups come by name.
func offGroups(entries []board.OffHours) []offGroup {
	groups := make([]offGroup, 0, len(entries))
	for _, e := range entries {
		if len(e.Windows) == 0 {
			continue
		}
		provider, _, hasProvider := strings.Cut(e.Model, "/")
		if !hasProvider {
			provider = e.Model
		}
		at := -1
		for i, g := range groups {
			if g.provider == provider && slices.Equal(g.windows, e.Windows) {
				at = i
				break
			}
		}
		if at < 0 {
			groups = append(groups, offGroup{provider: provider, windows: e.Windows, models: []string{e.Model}})
			continue
		}
		groups[at].models = append(groups[at].models, e.Model)
	}
	slices.SortFunc(groups, func(a, b offGroup) int { return strings.Compare(a.name(), b.name()) })
	return groups
}

// zoneWords is a group's windows, sanitized, each with its offset field
// replaced by the clock's zone name where the two agree.
func zoneWords(windows []string, now time.Time) []string {
	out := make([]string, len(windows))
	for i, w := range windows {
		out[i] = zoneWord(sanitize(w), now)
	}
	return out
}

// zoneWord replaces the last blank-separated field of a window with the clock's
// zone name when that field is the clock's offset and the name holds a letter:
// "+07:00" at a WIB clock reads "WIB". A zone name with no letter ("+07") says
// nothing a reader can use, so the stored offset stays. The rest of the window,
// its blanks included, is kept as written: the config parser reads the fields
// with strings.Fields, so a trailing blank or a doubled one is valid.
func zoneWord(window string, now time.Time) string {
	zone, _ := now.Zone()
	if !strings.ContainsFunc(zone, unicode.IsLetter) {
		return window
	}
	runes := []rune(window)
	end := len(runes)
	for end > 0 && unicode.IsSpace(runes[end-1]) {
		end--
	}
	start := end
	for start > 0 && !unicode.IsSpace(runes[start-1]) {
		start--
	}
	if string(runes[start:end]) != now.Format("-07:00") {
		return window
	}
	return string(runes[:start]) + zone + string(runes[end:])
}

// providerRows is the box's rows in frame order, one per quota lane (Q5,
// D-1219): every lane with a blocked model by name, then the others, newest
// start first and by name on a tie.
func providerRows(ps []board.Provider, usage []quota.Line, now time.Time) []providerRow {
	groups := laneGroups(ps)
	slices.SortFunc(groups, func(a, b providerGroup) int {
		if ab, bb := a.blocked(), b.blocked(); ab != bb {
			if ab {
				return -1
			}
			return 1
		}
		if !a.blocked() {
			if c := newestStart(b.models).Compare(newestStart(a.models)); c != 0 {
				return c
			}
		}
		return strings.Compare(a.name, b.name)
	})
	out := make([]providerRow, 0, len(groups))
	for _, g := range groups {
		out = append(out, providerRow{blocked: g.blocked(), name: g.name, state: laneState(g, usage, now)})
	}
	return out
}

// blockedProviderState is a blocked model's state: when the block started, and
// the provider's own label when it is short enough to read (Q6).
func blockedProviderState(p board.Provider, now time.Time) []part {
	state := []part{{"blocked since " + when(p.Since, now), red}}
	label := sanitize(p.Label)
	if label != "" && !strings.ContainsRune(label, ' ') && Cells(label) <= ticketLaneLabelCells {
		state = append(state, part{" · " + label, dim})
	}
	return state
}

// providerGroup is one row before layout: a quota lane and the models of the
// day that ran under it.
type providerGroup struct {
	name   string
	models []board.Provider
}

// blocked reports whether a model of the group is blocked.
func (g providerGroup) blocked() bool {
	return slices.ContainsFunc(g.models, func(p board.Provider) bool { return p.Blocked })
}

// laneGroups folds the models into one group per lane, models by name.
func laneGroups(ps []board.Provider) []providerGroup {
	sorted := slices.Clone(ps)
	slices.SortFunc(sorted, func(a, b board.Provider) int { return strings.Compare(a.Model, b.Model) })
	var groups []providerGroup
	at := make(map[string]int)
	for _, p := range sorted {
		lane := sanitize(p.Lane)
		if lane == "" {
			lane = sanitize(p.Model)
		}
		i, seen := at[lane]
		if !seen {
			i = len(groups)
			at[lane] = i
			groups = append(groups, providerGroup{name: lane})
		}
		groups[i].models = append(groups[i].models, p)
	}
	return groups
}

// laneState is a row's state: when the lane's first block started (with the
// label only when one model is blocked), first so that a cut row never hides a
// block, then the lane's usage, then the tasks that run the lane now and, when
// one capped model runs, its cap.
func laneState(g providerGroup, usage []quota.Line, now time.Time) []part {
	var state []part
	if b, n := firstBlock(g.models); n > 0 {
		if n > 1 {
			b.Label = ""
		}
		state = append(blockedProviderState(b, now), part{" · ", dim})
	}
	state = append(state, usageParts(g.name, usage)...)
	if ids := inUseIDs(g.models); len(ids) > 0 {
		state = append(state, part{" · in use by " + strings.Join(ids, ", "), dim})
		var capped []board.Provider
		for _, p := range g.models {
			if len(p.InUse) > 0 && p.Cap > 0 {
				capped = append(capped, p)
			}
		}
		if len(capped) == 1 {
			state = append(state, part{fmt.Sprintf(" · cap %d lines", capped[0].Cap), dim})
		}
	}
	return state
}

// firstBlock is the blocked model of models whose block started first, and the
// number of blocked models.
func firstBlock(models []board.Provider) (board.Provider, int) {
	var first board.Provider
	n := 0
	for _, p := range models {
		if !p.Blocked {
			continue
		}
		if n == 0 || p.Since.Before(first.Since) {
			first = p
		}
		n++
	}
	return first, n
}

// usageParts is the usage of lane from the lines anjir2 quota prints: "27% 5h"
// (whole percent, rounded down, so only a full window reads 100%) or
// "10004/10000 1wk" per window, and "unreadable (<reason>)" for a line that
// could not be read. The account goes before its windows only when the
// lane has more than one. A lane with no line reads "usage not read".
func usageParts(lane string, usage []quota.Line) []part {
	var lines []quota.Line
	accounts := make(map[string]bool)
	for _, l := range usage {
		if sanitize(l.Lane) == lane {
			lines = append(lines, l)
			accounts[l.Account] = true
		}
	}
	if len(lines) == 0 {
		return []part{{"usage not read", dim}}
	}
	var out []part
	prev := ""
	for i, l := range lines {
		text := ""
		if i > 0 {
			text = " · "
		}
		if len(accounts) > 1 && (i == 0 || l.Account != prev) {
			text += sanitize(l.Account) + " "
		}
		prev = l.Account
		switch {
		case l.Reason != "":
			out = append(out, part{text, ""}, part{"unreadable (" + sanitize(l.Reason) + ")", yellow})
			continue
		case l.HasUsedPct:
			text += strconv.Itoa(int(l.UsedPct)) + "%"
		case l.HasUsed:
			text += fmt.Sprintf("%d/%d", l.Used, l.Limit)
		default:
			text += "-"
		}
		out = append(out, part{text + " " + sanitize(l.Window), ""})
	}
	return out
}

// newestStart is the latest start among models.
func newestStart(models []board.Provider) time.Time {
	var newest time.Time
	for _, p := range models {
		if p.LastStart.After(newest) {
			newest = p.LastStart
		}
	}
	return newest
}

// inUseIDs is the tasks that run any of models, each once, in id order.
func inUseIDs(models []board.Provider) []string {
	seen := make(map[string]bool)
	var ids []string
	for _, p := range models {
		for _, id := range p.InUse {
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, board.IDCmp)
	return ids
}
