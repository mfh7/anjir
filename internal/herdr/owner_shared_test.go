package herdr

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// boundRunner is the runner r that records how long the ctx of an agent
// prompt has left; a ctx without a deadline records nothing.
type boundRunner struct {
	*ownerRunner
	left *time.Duration
}

func (r boundRunner) Run(ctx context.Context, args ...string) (string, error) {
	if d, ok := ctx.Deadline(); ok && len(args) > 1 && args[0] == "agent" {
		*r.left = time.Until(d)
	}
	return r.ownerRunner.Run(ctx, args...)
}

// sharedSeatFixture: an Owned whose manager pane "mgr" is in another
// repository; its shared-seat check answers tag and ok and counts its calls.
func sharedSeatFixture(t *testing.T, tag string, ok bool) (*Owned, *ownerRunner, *fakeQueue, *int, *[]string) {
	t.Helper()
	o, f, _, warnings := ownedFixture(t, t.TempDir(), "", nil)
	f.cwd = t.TempDir()
	o.resolve = func(dir string) (string, error) { return dir, nil }
	q := &fakeQueue{}
	o.SetQueue(q, func(pane string) string { return map[string]string{"mgr": "manager"}[pane] })
	asked := 0
	o.SetShared(func(_ context.Context, pane string, refused *OtherRepoError) (string, string, bool) {
		if pane != "mgr" || refused.Got != f.cwd || refused.Want != o.repo {
			t.Errorf("check asked about %s with %+v", pane, refused)
		}
		asked++
		return tag, "manager", ok
	})
	return o, f, q, &asked, warnings
}

// prompted lists the texts herdr was asked to type with "agent prompt".
func prompted(f *ownerRunner) []string {
	var out []string
	for _, c := range f.calls {
		if len(c) >= 4 && c[0] == "agent" && c[1] == "prompt" {
			out = append(out, c[3])
		}
	}
	return out
}

// TestAdmitSharedSeatTagsMessages: a pane the shared-seat check admits takes
// every message with the tag first: typed by Prompt and Notify once the native
// seat route declines it, queued by QueueMessage and by Send behind a pending
// row; Deliver types a tagged row as it is.
func TestAdmitSharedSeatTagsMessages(t *testing.T) {
	ctx := context.Background()
	o, f, q, _, warnings := sharedSeatFixture(t, "[b] ", true)
	var routed []string
	o.SetSeatRoute(func(_ context.Context, _, text string) bool {
		routed = append(routed, text)
		return false
	})
	if a, err := o.Admit(ctx, "mgr"); err != nil || a != (Admission{Tag: "[b] ", Seat: "manager", Home: f.cwd}) {
		t.Fatalf("Admit = %+v, %v; want the tag, the seat and the home", a, err)
	}
	if err := errors.Join(o.Prompt(ctx, "mgr", "what next?"), o.Notify(ctx, "mgr", "T-1 done"),
		o.QueueMessage(ctx, "mgr", "pointer")); err != nil {
		t.Fatal(err)
	}
	if res, err := o.Send(ctx, "mgr", "behind"); err != nil || res != Queued {
		t.Fatalf("Send behind a pending row = %v, %v; want Queued", res, err)
	}
	if err := o.Deliver(ctx, "mgr", "[b] pointer"); err != nil {
		t.Fatalf("Deliver of a tagged row: %v", err)
	}
	if got, want := prompted(f), []string{"[b] what next?", "[b] T-1 done", "[b] pointer"}; !slices.Equal(got, want) {
		t.Errorf("typed %q, want %q", got, want)
	}
	if want := []string{"[b] what next?", "[b] T-1 done"}; !slices.Equal(routed, want) {
		t.Errorf("the seat route got %q, want %q", routed, want)
	}
	if len(q.msgs) != 2 || q.msgs[0].text != "[b] pointer" || q.msgs[1].text != "[b] behind" {
		t.Errorf("queued %+v, want the two tagged rows", q.msgs)
	}
	if len(*warnings) != 0 {
		t.Errorf("an admitted pane warned: %v", *warnings)
	}
}

// TestAdmitSharedSeatRefusals: keys, Escape and a command never ask the check,
// and Deliver refuses a text without the tag (the refresher's /clear and wrap
// request). A check that refuses, or admits with an empty tag, leaves every
// message refused with Owns's error and the one warning of a client without
// the check. A refusal that is not another repository's and an own pane never
// ask the check. Nothing refused is typed or queued.
func TestAdmitSharedSeatRefusals(t *testing.T) {
	ctx := context.Background()
	o, f, _, asked, _ := sharedSeatFixture(t, "[b] ", true)
	want := o.Owns(ctx, "mgr")
	for name, err := range map[string]error{
		"SendKeys":   o.SendKeys(ctx, "mgr", "enter"),
		"Interrupt":  o.Interrupt(ctx, "mgr"),
		"RunCommand": o.RunCommand(ctx, "mgr", []string{"anjir2", "board"}),
		"/clear":     o.Deliver(ctx, "mgr", "/clear"),
	} {
		if err == nil || err.Error() != want.Error() {
			t.Errorf("%s = %v, want %v", name, err, want)
		}
	}
	if *asked != 1 || len(f.typed()) != 0 {
		t.Errorf("asked %d, typed %v; want the one Deliver question and nothing typed", *asked, f.typed())
	}
	for _, c := range []struct {
		tag string
		ok  bool
	}{{"[b] ", false}, {"", true}} {
		o, f, q, _, warnings := sharedSeatFixture(t, c.tag, c.ok)
		want := o.Owns(ctx, "mgr")
		_, sendErr := o.Send(ctx, "mgr", "hi")
		if len(*warnings) != 1 {
			t.Errorf("check %q %v: the refused Send warned %q, want one line", c.tag, c.ok, *warnings)
		}
		a, admitErr := o.Admit(ctx, "mgr")
		for _, err := range []error{admitErr, sendErr, o.Prompt(ctx, "mgr", "hi"),
			o.Deliver(ctx, "mgr", c.tag+"hi"), o.QueueMessage(ctx, "mgr", "hi")} {
			if err == nil || err.Error() != want.Error() || a != (Admission{}) {
				t.Errorf("check %q %v: %+v, %v; want %v", c.tag, c.ok, a, err, want)
			}
		}
		if w := []string{want.Error() + "; nothing is typed into it"}; len(f.typed()) != 0 || len(q.msgs) != 0 || !slices.Equal(*warnings, w) {
			t.Errorf("check %q %v: typed %v, queued %v, warned %q", c.tag, c.ok, f.typed(), q.msgs, *warnings)
		}
	}
	o, f, _, asked, _ = sharedSeatFixture(t, "[b] ", true)
	f.getErr = errors.New("herdr down")
	if err := o.Prompt(ctx, "mgr", "hi"); err == nil || *asked != 0 {
		t.Errorf("unreadable cwd: Prompt = %v, asked %d; want an error and no question", err, *asked)
	}
	f.getErr, f.cwd = nil, o.repo
	o.SetHold(func(context.Context, string, string) bool { return true })
	if a, err := o.Admit(ctx, "mgr"); err != nil || a != (Admission{}) || *asked != 0 {
		t.Errorf("own pane: Admit = %+v, %v, asked %d; want the zero Admission and no question", a, err, *asked)
	}
}

// TestSharedSeatHoldAndHint: a shared seat waits while its own repository
// refreshes it: Send queues the tagged line (QueuedHold) and Deliver refuses a
// tagged row, with nothing typed, then types it once the hold ends; both keep
// the seat the admission found though b's seat setting is gone. A refused
// message to a pane of another repository warns once with the hint; a key gets
// no hint, and after a key's warning the hinted line is not printed.
func TestSharedSeatHoldAndHint(t *testing.T) {
	ctx := context.Background()
	o, f, q, _, _ := sharedSeatFixture(t, "[b] ", true)
	o.SetQueue(q, func(string) string { return "" }) // b's seat setting cleared after the admission
	held := true
	var reads []string
	o.SetHold(func(_ context.Context, seat, home string) bool {
		reads = append(reads, seat+"@"+home)
		return held && home == f.cwd
	})
	if res, err := o.Send(ctx, "mgr", "hi"); err != nil || res != QueuedHold {
		t.Fatalf("Send while the home holds = %v, %v; want QueuedHold", res, err)
	}
	if err := o.Deliver(ctx, "mgr", "[b] row"); err == nil || len(f.typed()) != 0 {
		t.Fatalf("Deliver while the home holds = %v, typed %v; want refused, nothing typed", err, f.typed())
	}
	if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "[b] hi"}) {
		t.Errorf("queued %+v, want the tagged line for the admitted seat", q.msgs)
	}
	if want := []string{"manager@", "manager@" + f.cwd, "manager@" + f.cwd}; !slices.Equal(reads, want) {
		t.Errorf("hold reads %q, want %q", reads, want)
	}
	held = false
	var left time.Duration
	o.Client = New(boundRunner{f, &left})
	if err := o.Deliver(ctx, "mgr", "[b] row"); err != nil || !slices.Equal(prompted(f), []string{"[b] row"}) {
		t.Errorf("Deliver after the hold = %v, typed %q; want the row typed", err, prompted(f))
	}
	if left <= 0 || left > seathold.MaxSend {
		t.Errorf("the typed row had %v left, want at most seathold.MaxSend", left)
	}

	o, f, _, _, warnings := sharedSeatFixture(t, "", false)
	o.SetSharedHint(func(_ context.Context, refused *OtherRepoError) string { return " (" + refused.Got + " hint)" })
	want := o.Owns(ctx, "mgr")
	if err := errors.Join(o.Prompt(ctx, "mgr", "hi"), o.Prompt(ctx, "mgr", "again")); err == nil {
		t.Fatal("Prompt to a refused pane: want an error")
	}
	if w := []string{want.Error() + " (" + f.cwd + " hint); nothing is typed into it"}; !slices.Equal(*warnings, w) {
		t.Errorf("warned %q, want %q", *warnings, w)
	}
	o, _, _, _, warnings = sharedSeatFixture(t, "", false)
	o.SetSharedHint(func(context.Context, *OtherRepoError) string { return " (hint)" })
	err := o.SendKeys(ctx, "mgr", "enter")
	_ = o.Prompt(ctx, "mgr", "hi") // the key took the (pane, repo) slot: no hinted line
	if err == nil || !slices.Equal(*warnings, []string{err.Error() + "; nothing is typed into it"}) {
		t.Errorf("SendKeys then Prompt = %v, warned %q; want only the key's refusal, without the hint", err, *warnings)
	}
}

// TestOwnedSharedHome: SharedHome names the pane's repository only for a pane
// the shared-seat check admits with a tag; an own pane, another owner error,
// an Owned without the check and a pane the check refuses get none.
func TestOwnedSharedHome(t *testing.T) {
	ctx := context.Background()
	o, f, _, _, _ := sharedSeatFixture(t, "[b] ", true)
	refused := o.Owns(ctx, "mgr")
	for _, c := range []struct {
		err  error
		want string
	}{{refused, f.cwd}, {nil, ""}, {errors.New("pane owner: pane mgr reports no cwd"), ""}} {
		if got := o.SharedHome(ctx, "mgr", c.err); got != c.want {
			t.Errorf("SharedHome(%v) = %q, want %q", c.err, got, c.want)
		}
	}
	if got := (&Owned{}).SharedHome(ctx, "mgr", refused); got != "" {
		t.Errorf("SharedHome without a shared-seat check = %q, want none", got)
	}
	for _, ok := range []bool{true, false} {
		o, _, _, _, _ = sharedSeatFixture(t, map[bool]string{true: "", false: "[b] "}[ok], ok)
		if got := o.SharedHome(ctx, "mgr", o.Owns(ctx, "mgr")); got != "" {
			t.Errorf("SharedHome of a pane the check does not admit (ok %v) = %q, want none", ok, got)
		}
	}
}

// TestSharedSeatRoute: a shared Pi seat takes the native route tagged once;
// while its home holds the seat, Admit reports Held and lines queue tagged.
func TestSharedSeatRoute(t *testing.T) {
	ctx := context.Background()
	o, f, q, _, _ := sharedSeatFixture(t, "[b] ", true)
	held := false
	o.SetHold(func(_ context.Context, _, home string) bool { return held && home == f.cwd })
	var routed []string
	o.SetSeatRoute(func(_ context.Context, _, text string) bool {
		routed = append(routed, text)
		return true
	})
	if err := o.Prompt(ctx, "mgr", "what next?"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(routed, []string{"[b] what next?"}) || len(f.typed()) != 0 || len(q.msgs) != 0 {
		t.Fatalf("routed %q, typed %v, queued %+v; want the tagged line on the route only", routed, f.typed(), q.msgs)
	}
	held = true
	if a, err := o.Admit(ctx, "mgr"); err != nil || !a.Held {
		t.Errorf("Admit while the home holds = %+v, %v; want Held", a, err)
	}
	if res, err := o.Send(ctx, "mgr", "later"); err != nil || res != QueuedHold {
		t.Fatalf("Send while the home holds = %v, %v; want QueuedHold", res, err)
	}
	if err := o.Prompt(ctx, "mgr", "late"); err != nil {
		t.Fatal(err)
	}
	if len(routed) != 1 || len(f.typed()) != 0 || len(q.msgs) != 2 || q.msgs[1].text != "[b] late" {
		t.Errorf("routed %q, typed %v, queued %+v; want no route call and the tagged lines queued", routed, f.typed(), q.msgs)
	}
}
