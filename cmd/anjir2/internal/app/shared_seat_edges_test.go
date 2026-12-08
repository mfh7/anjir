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
