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
// that follows the name column. A lane whose usage names two or more accounts
// has one account row each, and its state keeps only the block and in-use
// text.
type providerRow struct {
	blocked  bool
	name     string
	state    []part
	accounts []accountRow
}

// accountRow is one account of a lane: its name and its usage windows.
type accountRow struct {
	name  string
	state []part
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
	title := []part{{"providers", bold}}
	if titled {
		title = append(title, part{" · quota and errors", dim})
	}
	if slices.ContainsFunc(models, func(pr providerRow) bool { return len(pr.accounts) > 0 }) {
		out := []row{boxTop(title, width, dim)}
		out = append(out, accountBoxRows(models, width)...)
		for _, text := range off {
			out = append(out, boxRow([]part{{text, dim}}, width, dim))
		}
		return append(out, boxBottom(width, dim))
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

// accountBoxRows is the provider rows of a box where a lane has account rows
// (BOARDCUT A): each account on its own row under its lane, indented four
// cells, and every state, the lanes' and the accounts', in one column three
// cells past the widest lane or account label. A state that does not fit at
// that column moves to the next row under four blanks.
func accountBoxRows(models []providerRow, width int) []row {
	column := accountColumn(models)
	var out []row
	for _, pr := range models {
		out = append(out, labelRows([]part{providerGlyph(pr), {pr.name, ""}}, pr.state, column, width)...)
		for _, a := range pr.accounts {
			out = append(out, labelRows([]part{{"    " + a.name, ""}}, a.state, column, width)...)
		}
	}
	return out
}

// accountColumn is the state column of a box with account rows: three cells
// past the widest lane label (glyph and name) or account label (four blanks
// and name).
func accountColumn(models []providerRow) int {
	column := 0
	for _, pr := range models {
		column = max(column, 2+Cells(pr.name))
		for _, a := range pr.accounts {
			column = max(column, 4+Cells(a.name))
		}
	}
	return column + 3
}

// accountsNeed is the width at which every account row of the box keeps its
// usage on its own line at the box's state column: four border cells and the
// widest account row, at least providersMinWidth. It is 0 when no lane has
// account rows. Lane rows are not counted: a blocked lane's text and a running
// lane's in-use text may wrap, as the approved frames show (D-1219).
func accountsNeed(s board.Snapshot, now time.Time) int {
	models := providerRows(s.Providers, s.Usage, now)
	column := accountColumn(models)
	need := 0
	for _, pr := range models {
		for _, a := range pr.accounts {
			need = max(need, 4+column+partsWidth(a.state))
		}
	}
	if need == 0 {
		return 0
	}
	return max(need, providersMinWidth)
}

// labelRows is label with state at column on one row, or the label alone when
// state is empty. A state that does not fit at column takes the next row
// under four dim blanks.
func labelRows(label, state []part, column, width int) []row {
	if len(state) == 0 {
		return []row{boxRow(label, width, dim)}
	}
	if column+partsWidth(state) <= width-4 {
		content := append(slices.Clone(label), part{strings.Repeat(" ", column-partsWidth(label)), ""})
		return []row{boxRow(append(content, state...), width, dim)}
	}
	return []row{boxRow(label, width, dim), boxRow(append([]part{{"    ", dim}}, state...), width, dim)}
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
	widths := percentWidths(groups, usage)
	out := make([]providerRow, 0, len(groups))
	for _, g := range groups {
		pr := providerRow{blocked: g.blocked(), name: g.name, accounts: accountRows(g.name, usage, widths)}
		if len(pr.accounts) > 0 {
			pr.state = laneHead(g, now)
		} else {
			pr.state = laneState(g, usage, widths, now)
		}
		out = append(out, pr)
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
// one capped model runs, its cap. A lane with no lines whose every model has
// no quota table reads "no quota table" instead of "usage not read".
func laneState(g providerGroup, usage []quota.Line, widths map[string]int, now time.Time) []part {
	var state []part
	if b, n := firstBlock(g.models); n > 0 {
		widths = nil
		if n > 1 {
			b.Label = ""
		}
		state = append(blockedProviderState(b, now), part{" · ", dim})
	}
	lines := laneLines(g.name, usage)
	if len(lines) == 0 && allNoTable(g.models) {
		state = append(state, part{"no quota table", dim})
	} else {
		state = append(state, usageParts(lines, widths)...)
	}
	return append(state, inUseParts(g.models)...)
}

// allNoTable reports whether every model of the group has NoTable.
func allNoTable(ps []board.Provider) bool {
	if len(ps) == 0 {
		return false
	}
	return !slices.ContainsFunc(ps, func(p board.Provider) bool { return !p.NoTable })
}

// laneHead is the state of a lane with account rows: the block and in-use
// text of laneState, without the usage the account rows carry.
func laneHead(g providerGroup, now time.Time) []part {
	var head []part
	if b, n := firstBlock(g.models); n > 0 {
		if n > 1 {
			b.Label = ""
		}
		head = blockedProviderState(b, now)
	}
	use := inUseParts(g.models)
	if len(head) == 0 && len(use) > 0 {
		use[0].text = strings.TrimPrefix(use[0].text, " · ")
	}
	return append(head, use...)
}

// inUseParts is " · in use by <ids>" for the tasks that run models and, when
// one capped model runs, " · cap <n> lines"; nothing when none runs.
func inUseParts(models []board.Provider) []part {
	ids := inUseIDs(models)
	if len(ids) == 0 {
		return nil
	}
	out := []part{{" · in use by " + strings.Join(ids, ", "), dim}}
	var capped []board.Provider
	for _, p := range models {
		if len(p.InUse) > 0 && p.Cap > 0 {
			capped = append(capped, p)
		}
	}
	if len(capped) == 1 {
		out = append(out, part{fmt.Sprintf(" · cap %d lines", capped[0].Cap), dim})
	}
	return out
}

// accountRows is the account rows of lane, in the order anjir2 quota prints
// the accounts, each with its own windows; nil when the lane's lines name
// fewer than two accounts.
func accountRows(lane string, usage []quota.Line, widths map[string]int) []accountRow {
	accounts := accountLines(lane, usage)
	if len(accounts) < 2 {
		return nil
	}
	out := make([]accountRow, 0, len(accounts))
	for _, lines := range accounts {
		name := sanitize(lines[0].Account)
		if name == "" {
			// An API key has no account (D-1998): its row names the lane.
			name = lane
		}
		out = append(out, accountRow{name: name, state: usageParts(lines, widths)})
	}
	return out
}

// accountLines is the quota lines of lane split by account, in the order anjir2
// quota prints the accounts.
func accountLines(lane string, usage []quota.Line) [][]quota.Line {
	var out [][]quota.Line
	at := make(map[string]int)
	for _, l := range usage {
		if sanitize(l.Lane) != lane {
			continue
		}
		i, seen := at[l.Account]
		if !seen {
			i = len(out)
			at[l.Account] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], l)
	}
	return out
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

// laneLines is the quota lines of lane, in the order anjir2 quota prints them.
func laneLines(lane string, usage []quota.Line) []quota.Line {
	var lines []quota.Line
	for _, l := range usage {
		if sanitize(l.Lane) == lane {
			lines = append(lines, l)
		}
	}
	return lines
}

// usageParts is one row's usage from the lines anjir2 quota prints: "27% 5h"
// (whole percent, rounded down, so only a full window reads 100%) or
// "10004/10000 1wk" per window, and "unreadable (<reason>)" for a line that
// could not be read. A percent with a column (percentColumns) is padded on the
// left to that column's width in widths. A row with no line reads "usage not
// read".
func usageParts(lines []quota.Line, widths map[string]int) []part {
	if len(lines) == 0 {
		return []part{{"usage not read", dim}}
	}
	columns := percentColumns(lines)
	var out []part
	for i, l := range lines {
		text := ""
		if i > 0 {
			text = " · "
		}
		switch {
		case l.Ended:
			out = append(out, part{text, ""}, part{"subscription not active", yellow})
			continue
		case l.Reason != "":
			words := "unreadable (" + sanitize(l.Reason)
			if l.Code != "" {
				words += ", code " + sanitize(l.Code)
			}
			out = append(out, part{text, ""}, part{words + ")", yellow})
			continue
		case l.HasUsedPct:
			pct := strconv.Itoa(int(l.UsedPct)) + "%"
			text += strings.Repeat(" ", max(0, widths[columns[i]]-Cells(pct))) + pct
		case l.HasUsed:
			text += fmt.Sprintf("%d/%d", l.Used, l.Limit)
		default:
			text += "-"
		}
		out = append(out, part{text + " " + sanitize(l.Window), ""})
	}
	return out
}

// percentColumns is, for each window of one row, the column its percent lines
// up in, or "" when it has none. A column is the row's windows in order and the
// window's position, so two rows share it only when they list the same windows
// in the same order. Only the leading run of readable percents has columns: a
// count, a dash or an unreadable text before a window has its own width, so
// that window's start cell depends on it.
func percentColumns(lines []quota.Line) []string {
	windows := make([]string, len(lines))
	for j, l := range lines {
		windows[j] = sanitize(l.Window)
	}
	signature := strings.Join(windows, "\x00")
	columns := make([]string, len(lines))
	for i, l := range lines {
		if l.Reason != "" || !l.HasUsedPct {
			break
		}
		columns[i] = signature + "\x00" + strconv.Itoa(i)
	}
	return columns
}

// percentWidths is, per column (percentColumns), the widest percent in display
// cells among the rows whose usage starts the state: each account's lines for a
// lane with account rows, else the lane's lines unless the lane is blocked (its
// block text comes first, laneState). Those rows start their state at one cell
// in the aligned and account forms, so a column's percents line up there.
func percentWidths(groups []providerGroup, usage []quota.Line) map[string]int {
	widths := make(map[string]int)
	for _, g := range groups {
		rows := accountLines(g.name, usage)
		if len(rows) < 2 {
			if _, n := firstBlock(g.models); n > 0 {
				continue
			}
			rows = [][]quota.Line{laneLines(g.name, usage)}
		}
		for _, lines := range rows {
			for i, column := range percentColumns(lines) {
				if column != "" {
					widths[column] = max(widths[column], Cells(strconv.Itoa(int(lines[i].UsedPct))+"%"))
				}
			}
		}
	}
	return widths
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
