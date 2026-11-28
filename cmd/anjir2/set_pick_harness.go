package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/pick"
)

// setPickHarness is setPick for a seat harness key given with no value: the
// list holds every harness anjir2 knows, the installed ones first with their
// versions (mockup frame (a)), and commitPick ends it. Names cannot be typed: a
// harness the table lacks has no command to start. Nothing reads or creates
// the ledger before Enter but PeekSetting.
func setPickHarness(ctx context.Context, key string) error {
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	ap := app.New(app.Opts{})
	seat, _ := app.HarnessKeySeat(key)
	choices, err := ap.HarnessChoices(ctx, initLookPath, initRun)
	if err != nil {
		return err
	}
	if len(choices) == 0 {
		return fmt.Errorf("anjir2 knows no harness\n%s", setUsage)
	}
	items := make([]pick.Item, len(choices))
	for i, c := range choices {
		items[i] = pick.Item{Name: c.Name, Note: "not found"}
		if c.Found {
			items[i].Note = "found " + c.Version
		}
	}
	if !setTerminal() {
		printHarnesses(os.Stdout, items)
		return errors.New(setUsage)
	}
	value, set, err := app.PeekSetting(repo, key)
	if err != nil {
		return err
	}
	restore, ok := setRawInput()
	if !ok {
		printHarnesses(os.Stdout, items)
		return errors.New(setUsage)
	}
	defer restore()
	l := pick.List{
		Title:    fmt.Sprintf("%s seat: pick a harness", capitalize(seat)),
		Note:     "↑↓ move, Enter pick, Esc skip",
		NoFilter: true,
		Items:    items,
	}
	width, height := setSize()
	if strings.HasSuffix(l.Lines(width, 1)[0], "…") {
		l.Title, l.Note = fmt.Sprintf("%s: harness", capitalize(seat)), ""
	}
	picked, ok, err := pick.Run(untilDone(ctx, setInput()), os.Stdout, &l, width, height)
	if err != nil {
		return err
	}
	return commitPick(ctx, ap, repo, key, picked, ok, pickGuard{key: key, value: value, set: set})
}

// printHarnesses writes the numbered list of the harnesses anjir2 knows, each
// with whether it was found.
func printHarnesses(w io.Writer, items []pick.Item) {
	fmt.Fprintln(w, "harnesses anjir2 knows:")
	nameCol := 0
	for _, it := range items {
		nameCol = max(nameCol, utf8.RuneCountInString(it.Name))
	}
	digits := len(fmt.Sprint(len(items)))
	for i, it := range items {
		pad := strings.Repeat(" ", nameCol-utf8.RuneCountInString(it.Name))
		fmt.Fprintf(w, "  %*d %s%s  %s\n", digits, i+1, it.Name, pad, it.Note)
	}
}
