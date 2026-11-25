package draw

import (
	"fmt"
	"slices"
	"strings"
	"time"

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
// per model or fold, and the bottom border. titled adds " · quota and errors"
// to the title. It is nil when the board knows no model, or when the width
// leaves no cell for a model row. It reads no OffHours: the not_during rows
// belong to another box (Q8).
func providersBox(s board.Snapshot, width int, titled bool, now time.Time) []row {
	if len(s.Providers) == 0 || width < providersMinBox {
		return nil
	}
	models := providerRows(s.Providers, now)
	inner := width - 4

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
	out = append(out, boxBottom(width, dim))
	return out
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
