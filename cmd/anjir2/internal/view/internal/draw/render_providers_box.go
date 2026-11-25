package draw

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/board"
)

// providersMinBox is the narrowest width providersBox draws. boxRow always
// draws its two border pieces and the blank after each, four cells together
// (render_box.go), so a narrower box has no room for a model row.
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

// providerRow is one model row of the providers box: a blocked model, a capped
// model, or the fold of one provider's other models. The glyph says which of
// the two states it is in, the name is the model or "<provider>/*", and state
// is the text that follows the name column.
type providerRow struct {
	blocked bool
	name    string
	state   []part
}

// providerGlyph is a model row's mark: a red ✗ for a blocked model and a bold
// green ✓ for an ok one.
func providerGlyph(pr providerRow) part {
	if pr.blocked {
		return part{"✗ ", ticketRed}
	}
	return part{"✓ ", providerOK}
}

// providersBox is the providers box at width cells: its border rows, one row
// per model or fold, then, in the wide form, the not_during rows, and the
// bottom border. titled adds " · quota and errors" to the title. The wide form
// reads s.OffHours and the narrow one does not, because the approved narrow
// frames have no such row (Q8 b). It is nil when the box has neither a model
// row nor an off row that fits, or when the width leaves no cell for a content
// row.
func providersBox(s board.Snapshot, width int, titled, wide bool, now time.Time) []row {
	if width < providersMinBox {
		return nil
	}
	models := providerRows(s.Providers, now)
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

// providerRows is the box's model rows in frame order: every blocked model by
// name, then the ok rows, newest start first and by name on a tie.
func providerRows(ps []board.Provider, now time.Time) []providerRow {
	blocked := make([]board.Provider, 0, len(ps))
	ok := make([]board.Provider, 0, len(ps))
	for _, p := range ps {
		if p.Blocked {
			blocked = append(blocked, p)
			continue
		}
		ok = append(ok, p)
	}
	slices.SortFunc(blocked, func(a, b board.Provider) int { return strings.Compare(a.Model, b.Model) })

	out := make([]providerRow, 0, len(ps))
	for _, p := range blocked {
		out = append(out, providerRow{
			blocked: true,
			name:    sanitize(p.Model),
			state:   blockedProviderState(p, now),
		})
	}
	for _, g := range okProviderGroups(ok) {
		out = append(out, providerRow{name: g.name, state: okProviderState(g, now)})
	}
	return out
}

// blockedProviderState is a blocked row's state: when the block started, and
// the provider's own label when it is short enough to read (Q6).
func blockedProviderState(p board.Provider, now time.Time) []part {
	state := []part{{"blocked since " + when(p.Since, now), red}}
	label := sanitize(p.Label)
	if label != "" && !strings.ContainsRune(label, ' ') && Cells(label) <= ticketLaneLabelCells {
		state = append(state, part{" · " + label, dim})
	}
	return state
}

// providerGroup is one ok row before layout: a capped model or a model with no
// provider part keeps its own name, and the provider's other models fold into
// one row named "<provider>/*".
type providerGroup struct {
	name   string
	models []board.Provider
}

// okProviderGroups folds the ok models into rows, each provider's models into
// one, and orders the rows by the newest start of their models, newest first,
// then by name.
func okProviderGroups(ps []board.Provider) []providerGroup {
	slices.SortFunc(ps, func(a, b board.Provider) int { return strings.Compare(a.Model, b.Model) })
	groups := make([]providerGroup, 0, len(ps))
	folded := make(map[string]int)
	for _, p := range ps {
		provider, _, hasProvider := strings.Cut(p.Model, "/")
		if p.Cap > 0 || !hasProvider {
			groups = append(groups, providerGroup{name: sanitize(p.Model), models: []board.Provider{p}})
			continue
		}
		i, seen := folded[provider]
		if !seen {
			i = len(groups)
			folded[provider] = i
			groups = append(groups, providerGroup{name: sanitize(provider) + "/*"})
		}
		groups[i].models = append(groups[i].models, p)
	}
	slices.SortFunc(groups, func(a, b providerGroup) int {
		if c := newestStart(b.models).Compare(newestStart(a.models)); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	return groups
}

// okProviderState is an ok row's state: the word, then at most one detail, the
// first that holds (Q5).
func okProviderState(g providerGroup, now time.Time) []part {
	ids := inUseIDs(g.models)
	used := newestUsed(g.models)
	state := []part{{"ok", green}}
	switch {
	case len(ids) > 0 && len(g.models) == 1 && g.models[0].Cap > 0:
		state = append(state, part{fmt.Sprintf(" · cap %d lines", g.models[0].Cap), dim})
	case len(ids) > 0:
		state = append(state, part{" · in use by " + strings.Join(ids, ", "), dim})
	case !used.IsZero():
		state = append(state, part{" · last used " + when(used, now), dim})
	}
	return state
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

// newestUsed is the latest end among the models that ended a run.
func newestUsed(models []board.Provider) time.Time {
	var newest time.Time
	for _, p := range models {
		if p.LastUsed.After(newest) {
			newest = p.LastUsed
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
