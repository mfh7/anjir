package app

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// TestRunStoresSharedManagerPane: run stores and stacks only what a shares,
// prints at most one line, and stores nothing once its ctx is done.
func TestRunStoresSharedManagerPane(t *testing.T) {
	shared := func(b string) map[string]string { return map[string]string{managerPaneKey: "mgr", servesKey: b} }
	adopt := func(t *testing.T, ctx context.Context, arch string, aSet func(string) map[string]string) (string, string, []string) {
		app, r, a, b := sharedFixture(t, map[string]string{managerPaneKey: "old", architectPaneKey: arch})
		turnSettings(t, a, aSet(b))
		l, err := ledgerFor(b)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		hc := app.herdrClient(b)
		hc.StackPane = arch
		if err := app.adoptManagerPane(ctx, hc, l, b, "mgr"); err != nil {
			t.Fatal(err)
		}
		got, _, _ := l.Setting(managerPaneKey)
		line := strings.NewReplacer(a, "A", b, "B").Replace(app.opts.Stderr.(*bytes.Buffer).String())
		return got, line, r.typed
	}
	refused := "anjir2: manager.pane not stored: pane owner: pane mgr is in A, not in repo B"
	for _, c := range []struct {
		name, arch string
		aSet       func(string) map[string]string
		stored     string
		line       string
	}{
		{"shared", "arch", shared, "mgr", ""},
		{"architect is the stored pane", "mgr", shared, "mgr", ""},
		{"unlisted", "arch", func(string) map[string]string { return map[string]string{managerPaneKey: "mgr"} }, "old",
			refused + " (A does not list B in serves)\n"},
		{"other seat", "arch", func(b string) map[string]string { return map[string]string{architectPaneKey: "mgr", servesKey: b} }, "old",
			refused + "\n"},
	} {
		if got, line, typed := adopt(t, context.Background(), c.arch, c.aSet); got != c.stored || line != c.line || len(typed) != 0 {
			t.Errorf("%s: manager.pane %q, stderr %q, herdr %q; want %q, %q and no label or stack", c.name, got, line, typed, c.stored, c.line)
		}
	}
	// Count the ctx checks of a store, then end the ctx at the last one, the
	// check right before the store.
	probe := &doneFrom{Context: context.Background()}
	adopt(t, probe, "", shared)
	done := &doneFrom{Context: context.Background(), from: probe.calls}
	if got, line, _ := adopt(t, done, "", shared); got != "old" || line != "anjir2: manager.pane not stored: context canceled\n" {
		t.Errorf("a ctx done before the store: manager.pane %q, stderr %q; want the old value and one line", got, line)
	}
}

// doneFrom is a ctx whose Err is context.Canceled from its from-th call on (0:
// never); calls counts the calls.
type doneFrom struct {
	context.Context
	calls, from int
}

func (c *doneFrom) Err() error {
	c.calls++
	if c.from > 0 && c.calls >= c.from {
		return context.Canceled
	}
	return nil
}

// TestSetSeatPaneShared: manager.pane is settable; a seat pane a shares with b
// is stored with no label, no stack and no line, an own pane gets its label,
// a pane a does not name as that seat prints today's line, a pane of an a that
// does not list b gets the hint, and whitespace is refused.
func TestSetSeatPaneShared(t *testing.T) {
	app, r, a, b := sharedFixture(t, nil)
	turnSettings(t, a, map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch", servesKey: b})
	for key, pane := range map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch"} {
		if err := app.Set(b, key, pane); err != nil {
			t.Fatalf("Set %s: %v", key, err)
		}
		if got, _, _ := app.Get(b, key); got != pane {
			t.Errorf("%s = %q, want %q", key, got, pane)
		}
	}
	stderr := app.opts.Stderr.(*bytes.Buffer)
	if stderr.Len() != 0 || len(r.typed) != 0 {
		t.Fatalf("shared seats: stderr %q, herdr %q; want nothing", stderr, r.typed)
	}
	if err := app.Set(b, architectPaneKey, "lone"); err != nil {
		t.Fatal(err)
	}
	turnSettings(t, a, map[string]string{servesKey: ""})
	if err := app.Set(b, managerPaneKey, "mgr"); err != nil {
		t.Fatal(err)
	}
	refused := "anjir2: %s pane not labelled: pane owner: pane %s is in " + a + ", not in repo " + b + "%s\n"
	want := fmt.Sprintf(refused, "architect", "lone", "") + fmt.Sprintf(refused, "manager", "mgr", " ("+a+" does not list "+b+" in serves)")
	if stderr.String() != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
	r.dir = b
	before := stderr.String()
	if err := app.Set(b, managerPaneKey, "own"); err != nil || !slices.Equal(r.typed, []string{"pane rename own manager"}) || stderr.String() != before {
		t.Errorf("Set of an own manager pane = %v, herdr %q, stderr %q; want the label only", err, r.typed, stderr)
	}
	if err := app.Set(b, managerPaneKey, "m 1"); err == nil || err.Error() != `manager.pane value "m 1" contains whitespace; pane ids have no whitespace` {
		t.Errorf("Set with whitespace = %v", err)
	}
}

// TestSharedSeatRefusalHint: b's refused message to a pane of a, which lists
// no serves, warns once with the hint naming serves; once a lists b, a refusal
// with another cause (a pane a does not name as that seat) gets no hint.
func TestSharedSeatRefusalHint(t *testing.T) {
	app, _, a, b := sharedFixture(t, map[string]string{managerPaneKey: "hint-mgr", architectPaneKey: "hint-arch"})
	hc := app.herdrClient(b)
	refused := "anjir2: pane owner: pane %s is in " + a + ", not in repo " + b + "%s; nothing is typed into it\n"
	if err := hc.Prompt(context.Background(), "hint-mgr", "what next?"); err == nil {
		t.Fatal("Prompt: want refused")
	}
	turnSettings(t, a, map[string]string{servesKey: b})
	if err := hc.Prompt(context.Background(), "hint-arch", "hello"); err == nil {
		t.Fatal("Prompt to a pane a does not name: want refused")
	}
	want := fmt.Sprintf(refused, "hint-mgr", " ("+a+" does not list "+b+" in serves)") + fmt.Sprintf(refused, "hint-arch", "")
	if got := app.opts.Stderr.(*bytes.Buffer).String(); got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

// TestSharedSeatWaitsForHomeRefresh: while a refreshes its manager, b's line to
// the shared manager is queued tagged (the shared architect, not held, is
// typed), and b's typed drain (a real observer tick over b's queue) types
// nothing and keeps the row, also when the tick's ctx ends during it; once a's
// hold has ended the drain types the row.
func TestSharedSeatWaitsForHomeRefresh(t *testing.T) {
	ctx := context.Background()
	app, r, a, b := sharedFixture(t, map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch"})
	hold := func(since time.Time) map[string]string {
		return map[string]string{seathold.StateKey("manager"): seathold.StateWrapRequested,
			seathold.SinceKey("manager"): since.UTC().Format(time.RFC3339Nano)}
	}
	turnSettings(t, a, map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch", servesKey: b})
	turnSettings(t, a, hold(time.Now()))
	tag := "[" + filepath.Base(b) + "] "
	hc := app.herdrClient(b)
	if res, err := hc.Send(ctx, "mgr", "what next?"); err != nil || res != herdr.QueuedHold {
		t.Fatalf("Send = %v, %v; want QueuedHold", res, err)
	}
	if res, err := hc.Send(ctx, "arch", "hello"); err != nil || res != herdr.Sent {
		t.Fatalf("Send to the shared architect, whom a does not hold = %v, %v; want Sent", res, err)
	}
	l, err := ledgerFor(b)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	obs := loop.NewLedgerObserver(l, r, inboxFor(b), t.TempDir(), time.Hour, managerPaneKey, architectPaneKey, t.TempDir(), loop.SeatNames{Manager: "manager", Architect: "architect"})
	obs.WithQueue(hc, loop.LedgerQueue(l), func(string) bool { return true })
	prompts := func() (out []string) {
		for _, c := range r.typed {
			if strings.HasPrefix(c, "agent prompt ") {
				out = append(out, c)
			}
		}
		return out
	}
	done, cancel := context.WithCancel(ctx)
	obs.Tick(ctx)
	r.cancel = cancel
	obs.Tick(done)
	r.cancel = nil
	arch := []string{"agent prompt arch " + tag + "hello"}
	if got := pendingTexts(t, b, "mgr"); !slices.Equal(prompts(), arch) || !slices.Equal(got, []string{tag + "what next?"}) {
		t.Fatalf("while a holds: typed %q, queued %q; want nothing typed and the row kept", prompts(), got)
	}
	turnSettings(t, a, hold(time.Now().Add(-seathold.HoldMax-time.Minute)))
	obs.Tick(ctx)
	if got := prompts(); !slices.Equal(got, append(arch, "agent prompt mgr "+tag+"what next?")) || len(pendingTexts(t, b, "mgr")) != 0 {
		t.Errorf("after the hold: typed %q; want the row typed and delivered", got)
	}
}

// TestSharedSeatHomeHold: the hold check of a shared seat reads a's hold under
// ctx; a done ctx and a malformed hold of a count as held, while b's own hold
// read keeps today's rule.
func TestSharedSeatHomeHold(t *testing.T) {
	_, _, a, b := sharedFixture(t, nil)
	held := seatHold(b)
	done, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, c := range []struct {
		state, since string
		want         bool
	}{{"", "", false}, {"normal", now, false}, {"bogus", now, true}, {"normal", "yesterday", true}, {seathold.StateWrapRequested, "", true}} {
		turnSettings(t, a, map[string]string{seathold.StateKey("manager"): c.state, seathold.SinceKey("manager"): c.since})
		if got := held(context.Background(), "manager", a); got != c.want {
			t.Errorf("state %q since %q: held %v, want %v", c.state, c.since, got, c.want)
		}
	}
	turnSettings(t, a, map[string]string{seathold.StateKey("manager"): "", seathold.SinceKey("manager"): ""})
	if !held(done, "manager", a) || held(done, "manager", "") {
		t.Error("a done ctx: want a's hold held and b's own read unchanged (not held)")
	}
}
