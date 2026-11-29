package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/pick"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/config"
)

// rosterNoTerminal is set roster's error without a terminal, after the
// numbered roster.
const rosterNoTerminal = "set roster picks the roster order on a terminal; without one, edit [[roster]] in .anjir2/project.toml"

// rosterNew is the lane list's row that adds a lane through the harness and
// model lists.
const rosterNew = "another lane: pick a harness and a model"

// setPickRoster picks the order of the [[roster]] lanes on a terminal: each
// place takes a roster lane or a new one from set's lists, and done stores the
// picks; Esc, the end of input or a cancel stores nothing. Without a terminal
// it prints the roster and an error.
func setPickRoster(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	f, err := config.ReadRoster(repo)
	if err != nil {
		return err
	}
	if !setTerminal() {
		printRoster(os.Stdout, f.Lanes)
		return errors.New(rosterNoTerminal)
	}
	restore, ok := setRawInput()
	if !ok {
		printRoster(os.Stdout, f.Lanes)
		return errors.New(rosterNoTerminal)
	}
	defer restore()
	keys := untilDone(ctx, setInput())
	width, height := setSize()
	ap := app.New(app.Opts{})
	var choices []app.HarnessChoice
	var order []config.RosterPick
	placed := make([]bool, len(f.Lanes))
	for {
		n := len(order) + 1
		done := "done: store 1 lane"
		if len(order) != 1 {
			done = fmt.Sprintf("done: store %d lanes", len(order))
		}
		l := rosterList(n, f.Lanes, placed, done, len(order) > 0, width)
		name, ok, err := pick.Run(keys, os.Stdout, &l, width, height)
		if err != nil || !ok {
			return rosterSkip(ctx, err)
		}
		if name == done {
			break
		}
		lane, old := config.Lane{}, -1
		if name == rosterNew {
			if choices == nil {
				if choices, err = ap.HarnessChoices(ctx, initLookPath, initRun); err != nil {
					return err
				}
			}
			if lane, ok, err = pickRosterLane(ctx, ap, n, choices, keys, width, height); err != nil || !ok {
				return rosterSkip(ctx, err)
			}
			if i := laneIn(order, lane); i >= 0 {
				fmt.Printf("%s is lane %d already\n", laneName(lane), i+1)
				continue
			}
		}
		for i, l := range f.Lanes {
			if !placed[i] && (name == rosterRow(i, l) || name == rosterNew && sameLane(l, lane)) {
				old, lane = i, l
				break
			}
		}
		if old >= 0 {
			placed[old] = true
		}
		order = append(order, config.RosterPick{Old: old, Lane: lane})
	}
	if ctx.Err() != nil {
		return rosterSkip(ctx, nil)
	}
	if err := config.WriteRoster(f, order); err != nil {
		return err
	}
	fmt.Println("set roster:")
	for i, p := range order {
		fmt.Printf("  %d %s\n", i+1, laneName(p.Lane))
	}
	return nil
}

// rosterList is the lane list for lane n: the roster lanes not picked yet,
// the row that adds a new lane and, once a lane is picked, the done row.
func rosterList(n int, lanes []config.Lane, placed []bool, done string, canEnd bool, width int) pick.List {
	l := pick.List{Title: fmt.Sprintf("Roster lane %d: pick a lane", n), Note: "↑↓ move, Enter pick, Esc cancel", NoFilter: true}
	for i, lane := range lanes {
		if !placed[i] {
			l.Items = append(l.Items, pick.Item{Name: rosterRow(i, lane), Note: laneNote(lane)})
		}
	}
	l.Items = append(l.Items, pick.Item{Name: rosterNew})
	if canEnd {
		l.Items = append(l.Items, pick.Item{Name: done})
	}
	return fit(l, fmt.Sprintf("Lane %d", n), width)
}

// pickRosterLane picks a new lane's harness and then its model from set's
// lists. A harness with no model to pick gives a lane without a model, which
// runs the harness's default. It reports false when a list ended with no pick.
func pickRosterLane(ctx context.Context, ap *app.App, n int, choices []app.HarnessChoice, keys <-chan term.Input, width, height int) (config.Lane, bool, error) {
	hl := fit(pick.List{Title: fmt.Sprintf("Roster lane %d: pick a harness", n), Note: "↑↓ move, Enter pick, Esc cancel",
		NoFilter: true, Items: harnessItems(choices)}, fmt.Sprintf("Lane %d: harness", n), width)
	harness, ok, err := pick.Run(keys, os.Stdout, &hl, width, height)
	if err != nil || !ok {
		return config.Lane{}, false, err
	}
	c, err := ap.ModelChoicesFor(ctx, harness, setRun)
	if err != nil {
		return config.Lane{}, false, err
	}
	if c.ListError != "" {
		fmt.Printf("could not read %s's model list (%s); showing anjir2's suggested names\n", harness, c.ListError)
	}
	if len(c.Models) == 0 {
		fmt.Printf("no suggested model for %s: the lane runs its default model\n", harness)
		return config.Lane{Harness: harness}, true, nil
	}
	ml := pick.List{Title: fmt.Sprintf("Roster lane %d: pick a model for %s", n, harness), Counts: true,
		Note: "type to filter, Enter pick, Esc cancel", Items: modelItems(c), Typed: true}
	if !c.Listed {
		ml.Note = harness + " cannot list its models; anjir2's suggestions"
		ml.Hint = "type another name to use it as typed"
	}
	ml = fit(ml, fmt.Sprintf("Lane %d: model for %s", n, harness), width)
	model, ok, err := pick.Run(keys, os.Stdout, &ml, width, height)
	return config.Lane{Harness: harness, Model: model}, ok && err == nil, err
}

// fit is l with the short head line and no note when its head line is too
// long for width.
func fit(l pick.List, short string, width int) pick.List {
	if strings.HasSuffix(l.Lines(width, 1)[0], "…") {
		l.Title, l.Note = short, ""
	}
	return l
}

// rosterSkip ends set roster with nothing stored: a list error as it is,
// otherwise the line and ctx's error.
func rosterSkip(ctx context.Context, err error) error {
	if err != nil {
		return err
	}
	fmt.Println("roster: nothing changed")
	return ctx.Err()
}

// maxNote is the most runes of a lane row's note: a longer effort would
// shrink every row of the list, the action rows among them (pick.go's name
// column is the width less the widest note).
const maxNote = 14

// rosterRow is the lane list's row of roster lane i: its place in the file and
// its name, so two lanes with the same name stay two rows and a pick names
// one block.
func rosterRow(i int, l config.Lane) string {
	return fmt.Sprintf("%d. %s", i+1, laneName(l))
}

// laneName is a roster lane as the lists show it: its actor, or its harness
// and model, or "(empty lane)" for a [[roster]] that sets neither.
func laneName(l config.Lane) string {
	if l.Actor != "" {
		return "actor " + l.Actor
	}
	if name := strings.TrimSpace(l.Harness + " " + l.Model); name != "" {
		return name
	}
	return "(empty lane)"
}

// laneNote is a roster lane's effort, when it sets one, cut to maxNote runes.
func laneNote(l config.Lane) string {
	if l.Effort == "" {
		return ""
	}
	note := []rune("effort " + l.Effort)
	if len(note) > maxNote {
		return string(note[:maxNote-1]) + "…"
	}
	return string(note)
}

// sameLane reports whether roster lane l runs other's harness and model.
func sameLane(l, other config.Lane) bool {
	return l.Actor == "" && l.Harness == other.Harness && l.Model == other.Model
}

// laneIn is the index of the picked lane that runs lane's harness and model,
// or -1.
func laneIn(order []config.RosterPick, lane config.Lane) int {
	for i, p := range order {
		if sameLane(p.Lane, lane) {
			return i
		}
	}
	return -1
}

// printRoster writes the roster numbered, in the order its lanes are tried.
func printRoster(w io.Writer, lanes []config.Lane) {
	if len(lanes) == 0 {
		fmt.Fprintln(w, "no [[roster]] lanes in .anjir2/project.toml")
		return
	}
	fmt.Fprintln(w, "roster of .anjir2/project.toml (tried in this order):")
	for i, l := range lanes {
		row := laneName(l)
		if note := laneNote(l); note != "" {
			row += "  " + note
		}
		fmt.Fprintf(w, "  %d %s\n", i+1, row)
	}
}
