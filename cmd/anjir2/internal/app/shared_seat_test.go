package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// sharedRunner is a herdr fake: every pane is a claude pane with an empty
// input line in dir. It records every call but "pane get" and "pane read";
// cancel, when set, runs at each "pane get", the owner check's read; err, when
// set, is what every call returns.
type sharedRunner struct {
	dir    string
	typed  []string
	cancel func()
	err    error
	calls  int
}

func (r *sharedRunner) Run(ctx context.Context, args ...string) (string, error) {
	r.calls++
	if r.err != nil {
		return "", r.err
	}
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		if r.cancel != nil {
			r.cancel()
		}
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent":"claude","agent_status":"idle"}}}`, args[2], r.dir), nil
	}
	if len(args) >= 2 && args[0] == "pane" && args[1] == "read" {
		return "❯ ", nil
	}
	r.typed = append(r.typed, strings.Join(args, " "))
	return `{"result":{"type":"ok"}}`, nil
}

// sharedFixture makes repository a, which every pane is in, with no ledger yet,
// and repository b, which sends, with the settings bSet.
func sharedFixture(t *testing.T, bSet map[string]string) (*App, *sharedRunner, string, string) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	a := literalRepo(t)
	b := t.TempDir()
	for _, repo := range []string{a, b} {
		if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	turnSettings(t, b, bSet)
	r := &sharedRunner{dir: a}
	return New(Opts{Herdr: r, Stderr: &bytes.Buffer{}}), r, a, b
}

// TestSharedSeatAdmitsMessagesTagged: serves holds an entry that no longer
// resolves before b; say reaches the shared architect through deliver, its
// pointer line tagged once and its inbox file in b, untagged.
func TestSharedSeatAdmitsMessagesTagged(t *testing.T) {
	ctx := context.Background()
	app, r, a, b := sharedFixture(t, map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch"})
	turnSettings(t, a, map[string]string{managerPaneKey: "mgr", architectPaneKey: "arch", servesKey: "/elsewhere," + b})
	tag := "[" + filepath.Base(b) + "] "
	hc := app.herdrClient(b)
	if err := hc.Prompt(ctx, "mgr", "what next?"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if err := hc.Deliver(ctx, "mgr", tag+"queued"); err != nil {
		t.Fatalf("Deliver of a tagged row: %v", err)
	}
	if err := hc.Notify(ctx, "arch", "hello"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	res, err := app.Say(ctx, b, "architect", "", "hello")
	if err != nil || res.Path == "" || !strings.HasPrefix(res.Path, filepath.Join(b, inboxPath)) {
		t.Fatalf("Say to a shared seat = %+v, %v; want the inbox file of b", res, err)
	}
	if data, err := os.ReadFile(res.Path); err != nil || string(data) != "hello\n" {
		t.Errorf("inbox file = %q, %v; want the untagged text", data, err)
	}
	want := []string{"agent prompt mgr " + tag + "what next?", "agent prompt mgr " + tag + "queued", "agent prompt arch " + tag + "hello",
		"agent prompt arch " + tag + "anjir2: message, read " + res.Path}
	if !slices.Equal(r.typed, want) {
		t.Fatalf("typed %q, want %q", r.typed, want)
	}
}

// TestSharedSeatQueueAndDeadline: a queued row of a shared seat holds the tag,
// and the 4000-rune cap of the queue counts it; a row queued untagged before
// the pane was shared is refused by Deliver and stays queued; a ctx that is
// done refuses the admission with nothing typed or queued.
func TestSharedSeatQueueAndDeadline(t *testing.T) {
	ctx := context.Background()
	app, r, a, b := sharedFixture(t, map[string]string{managerPaneKey: "mgr"})
	turnSettings(t, a, map[string]string{managerPaneKey: "mgr", servesKey: b})
	tag := "[" + filepath.Base(b) + "] "
	hc := app.herdrClient(b)
	fits := strings.Repeat("é", 4000-len([]rune(tag)))
	if err := errors.Join(hc.QueueMessage(ctx, "mgr", fits), hc.QueueMessage(ctx, "mgr", fits+"é")); err != nil {
		t.Fatal(err)
	}
	if got := pendingTexts(t, b, "mgr"); len(got) != 2 || got[0] != tag+fits || got[1] != tag+fits+"…" {
		t.Fatalf("queued %d rows, want the fitting one whole and the longer one cut with its tag", len(got))
	}
	l, err := ledgerFor(b)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.EnqueuePaneMessage("mgr", "manager", "anjir2: untagged", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := hc.Deliver(ctx, "mgr", "anjir2: untagged"); err == nil || len(pendingTexts(t, b, "mgr")) != 3 {
		t.Errorf("Deliver of an untagged row = %v; want refused and the row kept", err)
	}
	done, cancel := context.WithCancel(ctx)
	r.cancel = cancel // the ctx ends during the admission, after the owner check read
	if err := errors.Join(hc.Prompt(done, "mgr", "late"), hc.QueueMessage(done, "mgr", "late")); err == nil {
		t.Error("a done ctx: want the admission refused")
	}
	if len(r.typed) != 0 || len(pendingTexts(t, b, "mgr")) != 3 {
		t.Fatalf("typed %q, %d rows queued; want nothing typed and no new row", r.typed, len(pendingTexts(t, b, "mgr")))
	}
}

// TestSharedSeatRefusals: b's message is refused with Owns's own text and
// nothing is typed when a does not list b, when a has no serves or no ledger,
// when a names the pane as the other seat, when b names no seat for it, and
// when b names it as both seats;
// a key, Escape, a command and the refresher's /clear are refused even when
// every rule holds.
func TestSharedSeatRefusals(t *testing.T) {
	ctx := context.Background()
	bSeats := map[string]string{managerPaneKey: "mgr"}
	// In aSet, a serves value "b" stands for repository b; nil is no ledger.
	for name, c := range map[string]struct{ aSet, bSet map[string]string }{
		"unlisted repository": {map[string]string{managerPaneKey: "mgr", servesKey: "/elsewhere"}, bSeats},
		"no serves":           {map[string]string{managerPaneKey: "mgr"}, bSeats},
		"no ledger":           {nil, bSeats},
		"different seat":      {map[string]string{managerPaneKey: "other", architectPaneKey: "mgr", servesKey: "b"}, bSeats},
		"ambiguous seat of b": {map[string]string{managerPaneKey: "mgr", architectPaneKey: "mgr", servesKey: "b"}, map[string]string{managerPaneKey: "mgr", architectPaneKey: "mgr"}},
		"not a seat of b":     {map[string]string{managerPaneKey: "mgr", servesKey: "b"}, map[string]string{architectPaneKey: "arch"}},
	} {
		t.Run(name, func(t *testing.T) {
			app, r, a, b := sharedFixture(t, c.bSet)
			if c.aSet != nil {
				if c.aSet[servesKey] == "b" {
					c.aSet[servesKey] = b
				}
				turnSettings(t, a, c.aSet)
			}
			want := (&herdr.OtherRepoError{Pane: "mgr", Got: a, Want: b}).Error()
			hc := app.herdrClient(b)
			for _, err := range []error{hc.Prompt(ctx, "mgr", "what next?"), hc.QueueMessage(ctx, "mgr", "pointer")} {
				if err == nil || err.Error() != want {
					t.Errorf("message = %v, want %s", err, want)
				}
			}
			if len(r.typed) != 0 || len(pendingTexts(t, b, "mgr")) != 0 {
				t.Fatalf("typed %q, queued %q; want nothing", r.typed, pendingTexts(t, b, "mgr"))
			}
		})
	}
	t.Run("control actions", func(t *testing.T) {
		app, r, a, b := sharedFixture(t, bSeats)
		turnSettings(t, a, map[string]string{managerPaneKey: "mgr", servesKey: b})
		want := (&herdr.OtherRepoError{Pane: "mgr", Got: a, Want: b}).Error()
		hc := app.herdrClient(b)
		for name, err := range map[string]error{
			"SendKeys":   hc.SendKeys(ctx, "mgr", "1"),
			"Interrupt":  hc.Interrupt(ctx, "mgr"),
			"RunCommand": hc.RunCommand(ctx, "mgr", []string{"anjir2", "board"}),
			"/clear":     hc.Deliver(ctx, "mgr", "/clear"),
		} {
			if err == nil || err.Error() != want {
				t.Errorf("%s = %v, want %s", name, err, want)
			}
		}
		if len(r.typed) != 0 {
			t.Fatalf("typed %q, want nothing", r.typed)
		}
	})
}

// TestHandoffWriteHomeShared: b's seat pane shared by a stores the handoff in
// a's ledger as well, replacing an older handoff with the same text and a fresh
// time, and types nothing.
func TestHandoffWriteHomeShared(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ seat, key string }{{"architect", architectPaneKey}, {"manager", managerPaneKey}} {
		t.Run(tc.seat, func(t *testing.T) {
			app, r, a, b := sharedFixture(t, map[string]string{tc.key: "pane"})
			turnSettings(t, a, map[string]string{tc.key: "pane", servesKey: b})
			if _, err := app.HandoffWrite(a, tc.seat, "older handoff"); err != nil {
				t.Fatalf("older HandoffWrite: %v", err)
			}
			before := time.Now()
			const text = "goal: new\nnext: step"
			home, note, err := app.HandoffWriteHome(ctx, b, tc.seat, text)
			if err != nil || note != "" || home != a {
				t.Fatalf("HandoffWriteHome = %q, %q, %v; want %q, no note, no error", home, note, err, a)
			}
			got, at, ok, err := app.HandoffShow(a, tc.seat)
			if err != nil || !ok || got != text {
				t.Fatalf("HandoffShow(a) = %q, ok=%v, err=%v; want the new text", got, ok, err)
			}
			if at.IsZero() || at.Before(before) {
				t.Fatalf("HandoffShow(a) time = %v, want not before %v", at, before)
			}
			if len(r.typed) != 0 {
				t.Fatalf("herdr typed %q, want nothing", r.typed)
			}
		})
	}
}

// TestHandoffWriteHomeNotShared: when the seat's pane is not a shared pane of
// another repository, or its repository cannot be told, nothing is stored in a,
// and a note says why; with no pane set herdr is never called.
func TestHandoffWriteHomeNotShared(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		bSet, aSet map[string]string
		ownPane    bool
		failHerdr  bool
		cancel     bool
		note       []string
		noNote     []string
		emptyNote  bool
		noHerdr    bool
	}{
		{
			name:      "no pane set",
			emptyNote: true,
			noHerdr:   true,
		},
		{
			name:      "own pane",
			bSet:      map[string]string{managerPaneKey: "own"},
			ownPane:   true,
			emptyNote: true,
		},
		{
			name: "A does not list B",
			bSet: map[string]string{managerPaneKey: "mgr"},
			aSet: map[string]string{managerPaneKey: "mgr", servesKey: "/elsewhere"},
			note: []string{"a", "does not list", "b"},
		},
		{
			name: "A names another pane as that seat",
			bSet: map[string]string{managerPaneKey: "mgr"},
			aSet: map[string]string{managerPaneKey: "other", servesKey: "b"},
			note: []string{"a", "not in repo"},
		},
		{
			name: "B names the pane as both seats",
			bSet: map[string]string{managerPaneKey: "mgr", architectPaneKey: "mgr"},
			aSet: map[string]string{managerPaneKey: "mgr", servesKey: "b"},
			note: []string{"a"},
		},
		{
			name:      "herdr fails",
			bSet:      map[string]string{managerPaneKey: "mgr"},
			aSet:      map[string]string{managerPaneKey: "mgr", servesKey: "b"},
			failHerdr: true,
			note:      []string{"not known"},
			noNote:    []string{"does not list"},
		},
		{
			name:   "context ends during the pane read",
			bSet:   map[string]string{managerPaneKey: "mgr"},
			aSet:   map[string]string{managerPaneKey: "mgr", servesKey: "b"},
			cancel: true,
			note:   []string{"not known"},
			noNote: []string{"does not list"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, r, a, b := sharedFixture(t, tc.bSet)
			if tc.aSet != nil {
				if tc.aSet[servesKey] == "b" {
					tc.aSet[servesKey] = b
				}
				turnSettings(t, a, tc.aSet)
			}
			if tc.ownPane {
				r.dir = b
			}
			if tc.failHerdr {
				r.err = errors.New("herdr down")
			}
			callCtx := ctx
			if tc.cancel {
				var cancel context.CancelFunc
				callCtx, cancel = context.WithCancel(ctx)
				defer cancel()
				r.cancel = cancel
			}
			home, note, err := app.HandoffWriteHome(callCtx, b, "manager", "goal: x")
			if err != nil {
				t.Fatalf("HandoffWriteHome error = %v, want a note only", err)
			}
			if home != "" {
				t.Errorf("home = %q, want none", home)
			}
			if tc.emptyNote && note != "" {
				t.Errorf("note = %q, want none", note)
			}
			if !tc.emptyNote && note == "" {
				t.Errorf("note is empty, want one naming the cause")
			}
			shown := strings.NewReplacer(a, "a", b, "b").Replace(note)
			for _, want := range tc.note {
				if !strings.Contains(shown, want) {
					t.Errorf("note %q lacks %q", note, want)
				}
			}
			for _, unwanted := range tc.noNote {
				if strings.Contains(note, unwanted) {
					t.Errorf("note %q holds %q, want none", note, unwanted)
				}
			}
			if tc.noHerdr && r.calls != 0 {
				t.Errorf("herdr called %d times, want no call", r.calls)
			}
			if text, _, ok, err := app.HandoffShow(a, "manager"); err != nil || ok {
				t.Errorf("HandoffShow(a) = %q, ok=%v, err=%v; want no handoff", text, ok, err)
			}
			if len(r.typed) != 0 {
				t.Errorf("herdr typed %q, want nothing", r.typed)
			}
		})
	}
}

// TestHandoffWriteHomeStoreFails: a failure of either handoff setting in a's
// ledger leaves a's older handoff whole, keeps b's handoff stored and returns
// an error naming a and saying the handoff is stored in b only.
func TestHandoffWriteHomeStoreFails(t *testing.T) {
	ctx := context.Background()
	for _, key := range []string{"handoff.manager", "handoff.manager.at"} {
		t.Run(key, func(t *testing.T) {
			app, _, a, b := sharedFixture(t, map[string]string{managerPaneKey: "mgr"})
			turnSettings(t, a, map[string]string{managerPaneKey: "mgr", servesKey: b})
			if _, err := app.HandoffWrite(a, "manager", "older handoff"); err != nil {
				t.Fatalf("older HandoffWrite: %v", err)
			}
			_, oldAt, ok, err := app.HandoffShow(a, "manager")
			if err != nil || !ok {
				t.Fatalf("HandoffShow(a) ok=%v err=%v, want the older handoff", ok, err)
			}
			db, err := sql.Open("sqlite", filepath.Join(a, ledgerPath))
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec("CREATE TRIGGER refuse BEFORE INSERT ON settings WHEN NEW.key = '" + key + "' BEGIN SELECT RAISE(ABORT, 'refused by the test'); END")
			if err != nil {
				db.Close()
				t.Fatalf("create trigger: %v", err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 20; i++ {
				if _, err := app.HandoffWrite(b, "manager", "new handoff"); err != nil {
					t.Fatalf("HandoffWrite(b): %v", err)
				}
				home, note, err := app.HandoffWriteHome(ctx, b, "manager", "new handoff")
				if err == nil || !strings.Contains(err.Error(), a) || !strings.Contains(err.Error(), "stored in "+b+" only") || !strings.Contains(err.Error(), "refused by the test") {
					t.Fatalf("HandoffWriteHome error = %v, want one naming a, the trigger and that the handoff is stored in b only", err)
				}
				if home != "" || note != "" {
					t.Errorf("home = %q, note = %q; want none with an error", home, note)
				}
				if text, _, ok, err := app.HandoffShow(b, "manager"); err != nil || !ok || text != "new handoff" {
					t.Fatalf("HandoffShow(b) = %q, ok=%v, err=%v; want the new handoff", text, ok, err)
				}
				text, at, ok, err := app.HandoffShow(a, "manager")
				if err != nil || !ok || text != "older handoff" || !at.Equal(oldAt) {
					t.Fatalf("HandoffShow(a) = %q, ok=%v, at=%v, err=%v; want the older text and time %v", text, ok, at, err, oldAt)
				}
			}
		})
	}
}

// TestSetServes: serves stores each entry resolved to its main worktree and
// clears with an empty value; a relative path, an empty entry, a path in no
// repository, a resolved path with a comma and more than 16 entries are refused.
func TestSetServes(t *testing.T) {
	repo := literalRepo(t)
	b, c := t.TempDir(), t.TempDir()
	wt := filepath.Join(b, "wt")
	mainWorktree = func(dir string) (string, error) {
		switch dir {
		case b, wt, "rel/b":
			return b, nil
		case c:
			return c, nil
		case "/comma":
			return "/a,b", nil
		}
		return "", fmt.Errorf("not a git repository: %s", dir)
	}
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.Set(repo, servesKey, wt+", "+c); err != nil {
		t.Fatalf("Set serves: %v", err)
	}
	if v, _, err := a.Get(repo, servesKey); err != nil || v != b+","+c {
		t.Fatalf("serves = %q, %v; want %q", v, err, b+","+c)
	}
	for _, bad := range []string{"rel/b", b + ",", "/no/repo", "/comma", strings.Repeat(b+",", 16) + b} {
		if err := a.Set(repo, servesKey, bad); err == nil {
			t.Errorf("Set serves %q: want an error", bad)
		}
	}
	if err := a.Set(repo, servesKey, ""); err != nil {
		t.Fatalf("Set serves empty: %v", err)
	}
}

// TestSaySharedSeatHint: say to a pane of a that does not list b is refused
// with Owns's text and the serves hint, and nothing is typed or written.
func TestSaySharedSeatHint(t *testing.T) {
	ctx := context.Background()
	app, r, a, b := sharedFixture(t, map[string]string{architectPaneKey: "arch"})
	turnSettings(t, a, map[string]string{architectPaneKey: "arch"})
	owner := (&herdr.OtherRepoError{Pane: "arch", Got: a, Want: b}).Error()
	want := "send to architect failed: deliver: " + owner + " (" + a + " does not list " + b + " in serves); nothing was sent"
	if _, err := app.Say(ctx, b, "architect", "", "hello"); err == nil || err.Error() != want {
		t.Fatalf("Say = %v, want %s", err, want)
	}
	if _, err := os.Stat(filepath.Join(b, inboxPath)); len(r.typed) != 0 || err == nil {
		t.Errorf("typed %q, inbox %v; want nothing typed and no inbox", r.typed, err)
	}
}
