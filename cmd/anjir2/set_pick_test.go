package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piList is a pi model table with two models, as setRun returns it.
const piList = "provider model context\nopenai gpt-6.2-sol 272K\nopenai gpt-6.1-sol 128K\n"

// setPickRepo is a repository for the set pick tests with the seat's harness
// set to harness ("" for none) and setRun answering list, or failing with
// listErr. The terminal seams answer terminal; keys go to the pick list.
func setPickRepo(t *testing.T, harness, list string, listErr error, terminal bool, keys ...term.Input) *bool {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	testenv.Home(t, t.TempDir())
	t.Chdir(repo)
	oldRun, oldTerm, oldRaw, oldIn, oldSize := setRun, setTerminal, setRawInput, setInput, setSize
	t.Cleanup(func() { setRun, setTerminal, setRawInput, setInput, setSize = oldRun, oldTerm, oldRaw, oldIn, oldSize })
	setRun = func(context.Context, string, ...string) (string, error) { return list, listErr }
	restored := new(bool)
	setTerminal = func() bool { return terminal }
	setRawInput = func() (func(), bool) { return func() { *restored = true }, true }
	setInput = func() <-chan term.Input {
		ch := make(chan term.Input, len(keys))
		for _, k := range keys {
			ch <- k
		}
		close(ch)
		return ch
	}
	setSize = func() (int, int) { return 80, 24 }
	for _, s := range []string{"code-reviewer", "code-writer"} {
		if harness != "" {
			if code, _, errOut := executeBoth(t, "set", "seat."+s+".harness", harness); code != 0 {
				t.Fatalf("set harness: %d %q", code, errOut)
			}
		}
	}
	return restored
}

// getSetting is `anjir2 get key`: the value and whether it is set.
func getSetting(t *testing.T, key string) (string, bool) {
	t.Helper()
	code, out, _ := executeBoth(t, "get", key)
	return strings.TrimSuffix(out, "\n"), code == 0
}

// TestSetPickTerminal: on a terminal, set with a seat model key and no value
// draws the pick list of the seat's harness; Enter stores the picked name, as
// set <key> <value> does, and Esc stores nothing. Raw input is restored.
func TestSetPickTerminal(t *testing.T) {
	down := term.Input{Key: term.KeyDown}
	for _, tc := range []struct {
		name  string
		keys  []term.Input
		tail  string
		value string
	}{
		{"enter", []term.Input{down, {Key: term.KeyEnter}}, "set seat.code-reviewer.model openai/gpt-6.1-sol\n", "openai/gpt-6.1-sol"},
		{"typed", []term.Input{{Key: term.KeyRune, Rune: 'x'}, {Key: term.KeyEnter}}, "set seat.code-reviewer.model x\n", "x"},
		{"esc", []term.Input{down, {Key: term.KeyEsc}}, "seat.code-reviewer.model: nothing changed\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restored := setPickRepo(t, "pi", piList, nil, true, tc.keys...)
			code, out, errOut := executeBoth(t, "set", "seat.code-reviewer.model")
			wantErr := ""
			if tc.value == "x" {
				wantErr = "anjir2: x is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol, openai/gpt-6.1-sol)\n"
			}
			if code != 0 || errOut != wantErr || !strings.HasSuffix(out, tc.tail) {
				t.Fatalf("set = %d, stderr %q, stdout %q; want 0, %q, ending %q", code, errOut, out, wantErr, tc.tail)
			}
			if !strings.Contains(out, "Code-reviewer seat: pick a model for pi (2; the seat's harness)") ||
				!strings.Contains(out, "  > openai/gpt-6.2-sol  272K") {
				t.Errorf("stdout lacks the first frame:\n%q", out)
			}
			if !*restored {
				t.Error("raw input not restored")
			}
			if value, ok := getSetting(t, "seat.code-reviewer.model"); ok != (tc.value != "") || ok && value != tc.value {
				t.Errorf("stored %q (set %v), want %q", value, ok, tc.value)
			}
		})
	}
}

// TestSetPickNoTerminal: without a terminal the list is printed numbered, the
// usage line follows and nothing is stored; the tier key works the same way.
func TestSetPickNoTerminal(t *testing.T) {
	for _, key := range []string{"seat.code-reviewer.model", "seat.code-writer.model.one-shot"} {
		t.Run(key, func(t *testing.T) {
			setPickRepo(t, "pi", piList, nil, false)
			code, out, errOut := executeBoth(t, "set", key)
			wantOut := "models of pi (the seat's harness):\n  1 openai/gpt-6.2-sol  272K\n  2 openai/gpt-6.1-sol  128K\n"
			if code != 1 || out != wantOut || errOut != "anjir2: usage: anjir2 set <key> <value>\n" {
				t.Fatalf("set %s = %d, stdout %q, stderr %q", key, code, out, errOut)
			}
			if _, ok := getSetting(t, key); ok {
				t.Errorf("%s is set; want nothing stored", key)
			}
		})
	}
}

// TestSetPickFallbacks: a seat with no harness, a failed list command and a
// harness that cannot list each give their line; nothing is stored.
func TestSetPickFallbacks(t *testing.T) {
	for _, tc := range []struct {
		name, harness string
		listErr       error
		out, errOut   string
	}{
		{"no harness", "", nil, "",
			"anjir2: set seat.code-reviewer.harness first: the model list comes from the seat's harness\nusage: anjir2 set <key> <value>\n"},
		{"list fails", "pi", errors.New("exit status 1: boom"), "models of pi (the seat's harness):\n  1 sonnet\n  2 haiku\n",
			"anjir2: could not read pi's model list (exit status 1: boom); showing anjir2's suggested names\nanjir2: usage: anjir2 set <key> <value>\n"},
		{"cannot list", "claude", nil, "models of claude (the seat's harness):\n  1 sonnet\n  2 opus\n  3 fable\n",
			"anjir2: usage: anjir2 set <key> <value>\n"},
		{"no names", "codex", errors.New("boom"), "",
			"anjir2: could not read codex's model list (boom); showing anjir2's suggested names\nanjir2: codex lists no models and anjir2 suggests none for it\nusage: anjir2 set <key> <value>\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setPickRepo(t, tc.harness, "", tc.listErr, false)
			code, out, errOut := executeBoth(t, "set", "seat.code-reviewer.model")
			if code != 1 || out != tc.out || errOut != tc.errOut {
				t.Fatalf("set = %d, stdout %q, stderr %q; want 1, %q, %q", code, out, errOut, tc.out, tc.errOut)
			}
			if _, ok := getSetting(t, "seat.code-reviewer.model"); ok {
				t.Error("the model is set; want nothing stored")
			}
		})
	}
}

// TestSetPickOtherKeyNoValue: every other key with no value keeps the usage
// error, and the usage text names the pick.
func TestSetPickOtherKeyNoValue(t *testing.T) {
	setPickRepo(t, "pi", piList, nil, true)
	for _, key := range []string{"watchdog", "seat.code-reviewer.harness.x", "seat.code-reviewer.model.a.b", "seat..model", "seat.code-writer.model.bogus"} {
		if code, out, errOut := executeBoth(t, "set", key); code != 1 || out != "" || errOut != "anjir2: usage: anjir2 set <key> <value>\n" {
			t.Errorf("set %s = %d, %q, %q; want the usage error", key, code, out, errOut)
		}
	}
	if !strings.Contains(usage, "a seat model key with no value picks the model from the list of the seat's harness") {
		t.Error("usage does not name the pick")
	}
}

// TestSetPickEdges: raw input that cannot be turned on falls back to the
// numbered list and the usage error; input that ends changes nothing; a frame
// too narrow for the head line draws mockup (f)'s short head with its count.
func TestSetPickEdges(t *testing.T) {
	t.Run("raw input fails", func(t *testing.T) {
		setPickRepo(t, "pi", piList, nil, true)
		setRawInput = func() (func(), bool) { return nil, false }
		code, out, errOut := executeBoth(t, "set", "seat.code-reviewer.model")
		if code != 1 || !strings.HasPrefix(out, "models of pi (the seat's harness):\n") || errOut != "anjir2: usage: anjir2 set <key> <value>\n" {
			t.Fatalf("set = %d, stdout %q, stderr %q", code, out, errOut)
		}
	})
	t.Run("input ends", func(t *testing.T) {
		restored := setPickRepo(t, "pi", piList, nil, true)
		code, out, _ := executeBoth(t, "set", "seat.code-reviewer.model")
		if code != 0 || !strings.HasSuffix(out, "seat.code-reviewer.model: nothing changed\n") || !*restored {
			t.Fatalf("set = %d, stdout %q, restored %v", code, out, *restored)
		}
		if _, ok := getSetting(t, "seat.code-reviewer.model"); ok {
			t.Error("the model is set; want nothing stored")
		}
	})
	t.Run("60 columns", func(t *testing.T) {
		setPickRepo(t, "pi", piList, nil, true, term.Input{Key: term.KeyEsc})
		setSize = func() (int, int) { return 60, 24 }
		_, out, _ := executeBoth(t, "set", "seat.code-reviewer.model")
		if !strings.Contains(out, "\r\x1b[KCode-reviewer: model for pi (2)\r\n") {
			t.Errorf("stdout lacks the short head line:\n%q", out)
		}
	})
}

// TestSetPickCancel: a command context that ends while the list is open
// closes the list: setPick returns the context's error, raw input is restored
// and nothing is stored.
func TestSetPickCancel(t *testing.T) {
	restored := setPickRepo(t, "pi", piList, nil, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	setInput = func() <-chan term.Input {
		cancel() // the list is about to open; its input never ends on its own
		return make(chan term.Input)
	}
	done := make(chan error, 1)
	go func() { done <- setPick(ctx, "seat.code-reviewer.model") }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || !*restored {
			t.Fatalf("setPick = %v, restored %v; want context.Canceled and restored", err, *restored)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("setPick still waits for keys after the context ended")
	}
	if _, ok := getSetting(t, "seat.code-reviewer.model"); ok {
		t.Error("the model is set; want nothing stored")
	}
}

// TestSetPickHarnessChanged: a harness setting changed while the list is open
// stores nothing and says so.
func TestSetPickHarnessChanged(t *testing.T) {
	setPickRepo(t, "pi", piList, nil, true)
	repo, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	setInput = func() <-chan term.Input {
		if err := app.New(app.Opts{}).Set(repo, "seat.code-reviewer.harness", "claude"); err != nil {
			t.Error(err)
		}
		ch := make(chan term.Input, 1)
		ch <- term.Input{Key: term.KeyEnter}
		close(ch)
		return ch
	}
	code, _, errOut := executeBoth(t, "set", "seat.code-reviewer.model")
	if code != 1 || errOut != "anjir2: seat.code-reviewer.harness changed from pi to claude while picking; nothing changed\n" {
		t.Fatalf("set = %d, stderr %q", code, errOut)
	}
	if _, ok := getSetting(t, "seat.code-reviewer.model"); ok {
		t.Error("the model is set; want nothing stored")
	}
}
