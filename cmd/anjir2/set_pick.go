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
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
)

// Seams of set's pick list: the terminal check of stdin and stdout, raw input,
// the key reader and the terminal size. Tests replace them, so no test needs a
// terminal.
var (
	setTerminal = func() bool { return term.IsTerminal(os.Stdin) && term.IsTerminal(os.Stdout) }
	setRawInput = func() (func(), bool) { return term.RawInput(os.Stdin) }
	setInput    = func() <-chan term.Input { return term.ReadInput(os.Stdin, term.EscWait) }
	setSize     = func() (int, int) { return term.Size(os.Stdin) }
)

// setPick sets a seat model key given with no value: on a terminal the user
// picks the model from the list of the seat's harness (or its suggested names
// when it cannot list them), Enter stores it as `set <key> <value>` would and
// Esc or the end of the input changes nothing. Without a terminal it prints the
// numbered list and the usage line. A seat with no harness, or a harness with
// no names, is a usage error; nothing is stored then. When ctx ends while the
// list is open, the list closes, raw input is restored and ctx's error is
// returned with nothing stored. A harness setting that changed while the list
// was open stores nothing either. A hard kill (SIGKILL) cannot restore the
// terminal: `stty sane` does.
func setPick(ctx context.Context, key string) error {
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	ap := app.New(app.Opts{})
	c, err := ap.ModelChoices(ctx, repo, key, setRun)
	if err != nil {
		return err
	}
	seat, _ := app.ModelKeySeat(key)
	if c.Harness == "" {
		return fmt.Errorf("set seat.%s.harness first: the model list comes from the seat's harness\n%s", seat, setUsage)
	}
	if c.ListError != "" {
		fmt.Fprintf(os.Stderr, "anjir2: could not read %s's model list (%s); showing anjir2's suggested names\n", c.Harness, c.ListError)
	}
	if len(c.Models) == 0 {
		return fmt.Errorf("%s lists no models and anjir2 suggests none for it\n%s", c.Harness, setUsage)
	}
	if !setTerminal() {
		printModels(os.Stdout, c.Harness, modelItems(c))
		return errors.New(setUsage)
	}
	restore, ok := setRawInput()
	if !ok {
		printModels(os.Stdout, c.Harness, modelItems(c))
		return errors.New(setUsage)
	}
	defer restore()
	width, height := setSize()
	l := modelList(seat, c, "the seat's harness", width)
	picked, ok, err := pick.Run(untilDone(ctx, setInput()), os.Stdout, &l, width, height)
	if err != nil {
		return err
	}
	return commitPick(ctx, ap, repo, key, picked, ok, pickGuard{key: "seat." + seat + ".harness", value: c.Harness, set: true})
}

// modelItems are c's models as pick rows: the name and its context size.
func modelItems(c app.ModelChoices) []pick.Item {
	items := make([]pick.Item, len(c.Models))
	for i, m := range c.Models {
		items[i] = pick.Item{Name: m.Name, Note: m.Context}
	}
	return items
}

// modelList is the model pick list of set and init for seat: the counts, note
// in the head line's parentheses, a typed name allowed. A harness that cannot
// list its models shows anjir2's suggestions (frame (d)); a head line too long
// for width keeps only its count (frame (f)).
func modelList(seat string, c app.ModelChoices, note string, width int) pick.List {
	l := pick.List{
		Title:  fmt.Sprintf("%s seat: pick a model for %s", capitalize(seat), c.Harness),
		Counts: true,
		Note:   note,
		Items:  modelItems(c),
		Typed:  true,
	}
	if !c.Listed {
		l.Note = c.Harness + " cannot list its models; anjir2's suggestions"
		l.Hint = "type another name to use it as typed"
	}
	if strings.HasSuffix(l.Lines(width, 1)[0], "…") {
		l.Title, l.Note = fmt.Sprintf("%s: model for %s", capitalize(seat), c.Harness), ""
	}
	return l
}

// pickGuard is a setting as it was before a pick list opened: its key, its
// value and whether it was set at all.
type pickGuard struct {
	key, value string
	set        bool
}

// shown is a guard value for a message: unset, "" for an empty value, else the
// value itself.
func shown(value string, set bool) string {
	switch {
	case !set:
		return "unset"
	case value == "":
		return `""`
	}
	return value
}

// commitPick ends a pick list, the model pick's and the harness pick's alike.
// Nothing picked (Esc, the end of the input) or a command context that has
// ended by now stores nothing: it prints "<key>: nothing changed" and returns
// ctx's error. A guard setting whose value or presence changed while the list
// was open stores nothing and says so. Otherwise it stores picked as
// `set <key> <value>` does. ctx is checked after the guard is read, as the
// last step before the store: a cancel after that check no longer stops the
// one upsert that follows.
func commitPick(ctx context.Context, ap *app.App, repo, key, picked string, ok bool, g pickGuard) error {
	var now pickGuard
	if ok {
		value, set, err := app.PeekSetting(repo, g.key)
		if err != nil {
			return err
		}
		now = pickGuard{key: g.key, value: value, set: set}
	}
	if !ok || ctx.Err() != nil {
		fmt.Printf("%s: nothing changed\n", key)
		return ctx.Err()
	}
	if now != g {
		return fmt.Errorf("%s changed from %s to %s while picking; nothing changed", g.key, shown(g.value, g.set), shown(now.value, now.set))
	}
	if err := storeSetting(ctx, ap, repo, key, picked); err != nil {
		return err
	}
	fmt.Printf("set %s %s\n", key, picked)
	return nil
}

// untilDone passes the inputs of in on until in closes or ctx ends, and then
// closes its own channel, so a pick list reading it stops when the command is
// cancelled.
func untilDone(ctx context.Context, in <-chan term.Input) <-chan term.Input {
	out := make(chan term.Input)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case k, ok := <-in:
				if !ok {
					return
				}
				select {
				case out <- k:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

// printModels writes the numbered list of the seat harness's models, frame (e)
// of the mockup: the head line, then one row per model with its note.
func printModels(w io.Writer, harness string, items []pick.Item) {
	fmt.Fprintf(w, "models of %s (the seat's harness):\n", harness)
	nameCol := 0
	for _, it := range items {
		nameCol = max(nameCol, utf8.RuneCountInString(it.Name))
	}
	digits := len(fmt.Sprint(len(items)))
	for i, it := range items {
		row := it.Name
		if it.Note != "" {
			row += strings.Repeat(" ", nameCol-utf8.RuneCountInString(it.Name)) + "  " + it.Note
		}
		fmt.Fprintf(w, "  %*d %s\n", digits, i+1, row)
	}
}

// capitalize is s with its first letter upper case: "code-reviewer" becomes
// "Code-reviewer".
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}
