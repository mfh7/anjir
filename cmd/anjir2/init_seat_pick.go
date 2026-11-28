package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/pick"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// initPickSeats offers the writer seat and then the reviewer seat, each while
// unset, through set's harness and model lists (mockup frame (a)). It reports
// false, with nothing drawn, when raw input cannot start; the caller then asks
// the yes/no question.
func initPickSeats(ctx context.Context, ap *app.App, repo string, found []app.FoundHarness, out io.Writer) (bool, error) {
	restore, ok := setRawInput()
	if !ok {
		return false, nil
	}
	defer restore()
	choices, err := ap.HarnessChoicesOf(found)
	if err != nil {
		return true, err
	}
	keys := untilDone(ctx, setInput())
	rep := app.InitSeats(repo)
	writer := rep.Writer
	if rep.SeatUnset(rep.WriterSeat) {
		lane, ok, err := initPickSeat(ctx, ap, repo, rep.WriterSeat, choices, keys, out, flow.Lane{})
		if err != nil {
			return true, err
		}
		if ok {
			writer = lane
		}
	}
	if !rep.SeatUnset(rep.ReviewerSeat) {
		return true, nil
	}
	if writer.Harness == "" {
		fmt.Fprintln(out, "cannot tell the writer's model: set seat."+rep.ReviewerSeat+".harness and model yourself")
		return true, nil
	}
	_, _, err = initPickSeat(ctx, ap, repo, rep.ReviewerSeat, choices, keys, out, writer)
	return true, err
}

// initPickSeat picks one seat's harness and model and stores them as one pair,
// only when neither key changed since its lists opened. writer is the writer's
// lane for the reviewer seat, empty for the writer seat. It reports the seat's
// lane as stored, the model kept from the settings when the harness has no
// model to pick, and true; false when nothing was stored.
func initPickSeat(ctx context.Context, ap *app.App, repo, seat string, choices []app.HarnessChoice,
	keys <-chan term.Input, out io.Writer, writer flow.Lane) (flow.Lane, bool, error) {
	hKey, mKey := "seat."+seat+".harness", "seat."+seat+".model"
	later := fmt.Sprintf("seat.%s: nothing changed (later: anjir2 set %s, then anjir2 set %s)", seat, hKey, mKey)
	var was []app.SettingState
	for _, k := range []string{hKey, mKey} {
		v, set, err := app.PeekSetting(repo, k)
		if err != nil {
			return flow.Lane{}, false, err
		}
		was = append(was, app.SettingState{Key: k, Value: v, Set: set})
	}
	if was[0].Set {
		fmt.Fprintf(out, "%s was set while init ran: %s\n", hKey, later)
		return flow.Lane{}, false, nil
	}
	width, height := setSize()
	hl := harnessList(seat, harnessItems(choices), width)
	harness, ok, err := pick.Run(keys, out, &hl, width, height)
	if err != nil || !ok {
		return initSkip(ctx, out, later, err)
	}
	lane := flow.Lane{Harness: harness}
	c, err := ap.ModelChoicesFor(ctx, harness, setRun)
	if err != nil {
		return flow.Lane{}, false, err
	}
	if c.ListError != "" {
		fmt.Fprintf(out, "could not read %s's model list (%s); showing anjir2's suggested names\n", harness, c.ListError)
	}
	if len(c.Models) > 0 {
		ml := modelList(seat, c, "type to filter, Enter pick, Esc skip", width)
		if lane.Model, ok, err = pick.Run(keys, out, &ml, width, height); err != nil || !ok {
			return initSkip(ctx, out, later, err)
		}
	} else {
		fmt.Fprintf(out, "no suggested model for %s: set %s yourself\n", harness, mKey)
	}
	set := map[string]string{hKey: harness}
	if lane.Model != "" {
		set[mKey] = lane.Model
	} else if was[1].Set {
		lane.Model = was[1].Value
	}
	if writer.Harness != "" && app.SameModel(writer, lane) {
		name := writer.Harness
		if writer.Model != "" {
			name += "/" + writer.Model
		}
		fmt.Fprintf(out, "the reviewer must run a different model than the writer (%s): %s\n", name, later)
		return flow.Lane{}, false, nil
	}
	if ctx.Err() != nil {
		return initSkip(ctx, out, later, nil)
	}
	now, ok, err := ap.SetIfUnchanged(repo, was, set)
	if err != nil {
		return flow.Lane{}, false, err
	}
	if !ok {
		var old app.SettingState
		for _, w := range was {
			if w.Key == now.Key {
				old = w
			}
		}
		return flow.Lane{}, false, fmt.Errorf("%s changed from %s to %s while picking; nothing changed", now.Key, shown(old.Value, old.Set), shown(now.Value, now.Set))
	}
	fmt.Fprintf(out, "set %s %s\n", hKey, harness)
	if m, ok := set[mKey]; ok {
		if w := ap.ModelWarning(ctx, repo, mKey, m, setRun); w != "" {
			fmt.Fprintf(os.Stderr, "anjir2: %s\n", w)
		}
		fmt.Fprintf(out, "set %s %s\n", mKey, m)
	}
	return lane, true, nil
}

// initSkip ends a seat that stores nothing. A cancelled command prints the
// seat's line and returns ctx's error; a write error is returned as it is;
// otherwise the seat is skipped with its line.
func initSkip(ctx context.Context, out io.Writer, later string, err error) (flow.Lane, bool, error) {
	if err != nil {
		return flow.Lane{}, false, err
	}
	fmt.Fprintln(out, later)
	return flow.Lane{}, false, ctx.Err()
}
