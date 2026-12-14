package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// sharedRunner is a herdr fake: every pane is a claude pane with an empty
// input line in dir. It records every call but "pane get" and "pane read";
// cancel, when set, runs at each "pane get", the owner check's read.
type sharedRunner struct {
	dir    string
	typed  []string
	cancel func()
}

func (r *sharedRunner) Run(ctx context.Context, args ...string) (string, error) {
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
	t.Setenv("HOME", t.TempDir())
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
