package herdr

import (
	"context"
	"errors"
	"slices"
	"testing"
)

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
	o.SetShared(func(_ context.Context, pane string, refused *OtherRepoError) (string, bool) {
		if pane != "mgr" || refused.Got != f.cwd || refused.Want != o.repo {
			t.Errorf("check asked about %s with %+v", pane, refused)
		}
		asked++
		return tag, ok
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
// every message with the tag first: typed by Prompt and Notify, never through
// the native seat route, queued by QueueMessage and by Send behind a pending
// row; Deliver types a tagged row as it is.
func TestAdmitSharedSeatTagsMessages(t *testing.T) {
	ctx := context.Background()
	o, f, q, _, warnings := sharedSeatFixture(t, "[b] ", true)
	o.SetSeatRoute(func(context.Context, string, string) bool {
		t.Error("a shared seat took the native route")
		return true
	})
	if tag, err := o.Admit(ctx, "mgr"); err != nil || tag != "[b] " {
		t.Fatalf("Admit = %q, %v; want the tag", tag, err)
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
		tag, admitErr := o.Admit(ctx, "mgr")
		for _, err := range []error{admitErr, sendErr, o.Prompt(ctx, "mgr", "hi"),
			o.Deliver(ctx, "mgr", c.tag+"hi"), o.QueueMessage(ctx, "mgr", "hi")} {
			if err == nil || err.Error() != want.Error() || tag != "" {
				t.Errorf("check %q %v: %q, %v; want %v", c.tag, c.ok, tag, err, want)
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
	if tag, err := o.Admit(ctx, "mgr"); err != nil || tag != "" || *asked != 0 {
		t.Errorf("own pane: Admit = %q, %v, asked %d; want no tag and no question", tag, err, *asked)
	}
}
