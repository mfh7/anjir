package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
)

// harnessPickRepo is setPickRepo with no seat harness set, and with the init
// seams finding only claude (2.3.0) and pi (0.88.3) on the PATH.
func harnessPickRepo(t *testing.T, terminal bool, keys ...term.Input) *bool {
	t.Helper()
	restored := setPickRepo(t, "", "", nil, terminal, keys...)
	oldLook, oldRun := initLookPath, initRun
	t.Cleanup(func() { initLookPath, initRun = oldLook, oldRun })
	versions := map[string]string{"claude": "2.3.0\n", "pi": "0.88.3"}
	initLookPath = func(cmd string) (string, error) {
		if _, ok := versions[cmd]; ok {
			return "/bin/" + cmd, nil
		}
		return "", exec.ErrNotFound
	}
	initRun = func(_ context.Context, name string, _ ...string) (string, error) { return versions[name], nil }
	return restored
}

// pendingEnter is an input channel that already holds an Enter; it cancels
// the command's context first, so the list may read the Enter or see the end.
func pendingEnter(cancel context.CancelFunc) func() <-chan term.Input {
	return func() <-chan term.Input {
		cancel()
		ch := make(chan term.Input, 1)
		ch <- term.Input{Key: term.KeyEnter}
		close(ch)
		return ch
	}
}

// TestSetPickHarness: frame (a) lists every harness anjir2 knows, the
// installed ones first with their versions; Enter stores the picked name,
// typed letters move nothing, and Esc or the end of the input store nothing
// and create no ledger. Without a terminal it prints the numbered list and the
// usage error.
func TestSetPickHarness(t *testing.T) {
	down, enter := term.Input{Key: term.KeyDown}, term.Input{Key: term.KeyEnter}
	t.Run("enter", func(t *testing.T) {
		restored := harnessPickRepo(t, true, down, enter)
		code, out, errOut := executeBoth(t, "set", "seat.code-writer.harness")
		if code != 0 || errOut != "" || !strings.HasSuffix(out, "set seat.code-writer.harness pi\n") || !*restored {
			t.Fatalf("set = %d, stderr %q, stdout %q, restored %v", code, errOut, out, *restored)
		}
		for _, want := range []string{"Code-writer seat: pick a harness (↑↓ move, Enter pick, Esc skip)",
			"  > claude    found 2.3.0", "    pi        found 0.88.3", "    codex     not found"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout lacks %q:\n%q", want, out)
			}
		}
		if v, _ := getSetting(t, "seat.code-writer.harness"); v != "pi" {
			t.Errorf("seat.code-writer.harness = %q; want pi", v)
		}
	})
	t.Run("typing moves nothing", func(t *testing.T) {
		harnessPickRepo(t, true, term.Input{Key: term.KeyRune, Rune: 'p'}, enter)
		if code, out, _ := executeBoth(t, "set", "seat.code-writer.harness"); code != 0 || !strings.HasSuffix(out, "set seat.code-writer.harness claude\n") {
			t.Fatalf("set = %d, stdout %q; want claude, the cursor's row", code, out)
		}
	})
	for _, tc := range []struct {
		name string
		keys []term.Input
	}{{"esc", []term.Input{down, {Key: term.KeyEsc}}}, {"input ends", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			harnessPickRepo(t, true, tc.keys...)
			code, out, _ := executeBoth(t, "set", "seat.code-writer.harness")
			if code != 0 || !strings.HasSuffix(out, "seat.code-writer.harness: nothing changed\n") {
				t.Fatalf("set = %d, stdout %q", code, out)
			}
			repo, err := repoRoot()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("ledger stat = %v; want no ledger created before Enter", err)
			}
		})
	}
	t.Run("no terminal", func(t *testing.T) {
		harnessPickRepo(t, false)
		code, out, errOut := executeBoth(t, "set", "seat.code-writer.harness")
		want := "harnesses anjir2 knows:\n  1 claude    found 2.3.0\n  2 pi        found 0.88.3\n" +
			"  3 codex     not found\n  4 omp       not found\n  5 opencode  not found\n"
		if code != 1 || out != want || errOut != "anjir2: usage: anjir2 set <key> <value>\n" {
			t.Fatalf("set = %d, stdout %q, stderr %q", code, out, errOut)
		}
	})
	t.Run("raw input fails", func(t *testing.T) {
		harnessPickRepo(t, true)
		setRawInput = func() (func(), bool) { return nil, false }
		if code, out, _ := executeBoth(t, "set", "seat.code-writer.harness"); code != 1 || !strings.HasPrefix(out, "harnesses anjir2 knows:\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
	})
	t.Run("30 columns", func(t *testing.T) {
		harnessPickRepo(t, true, term.Input{Key: term.KeyEsc})
		setSize = func() (int, int) { return 30, 24 }
		if _, out, _ := executeBoth(t, "set", "seat.code-writer.harness"); !strings.Contains(out, "\r\x1b[KCode-writer: harness\r\n") {
			t.Errorf("stdout lacks the short head line:\n%q", out)
		}
	})
	t.Run("usage", func(t *testing.T) {
		if !strings.Contains(usage, "a seat harness key with\n                             no value picks the harness from those anjir2 knows, the installed ones first") {
			t.Error("usage does not name the harness pick")
		}
	})
}

// TestSetPickHarnessGuards: a context that ends while the list is open, an
// Enter pending included, stores nothing for either pick; a key whose value
// or presence changed while the list is open stores nothing and says so.
func TestSetPickHarnessGuards(t *testing.T) {
	for _, tc := range []struct{ name, key, harness string }{
		{"harness pick, enter pending", "seat.code-writer.harness", ""},
		{"model pick, enter pending", "seat.code-reviewer.model", "pi"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restored := harnessPickRepo(t, true)
			if tc.harness != "" {
				restored = setPickRepo(t, tc.harness, piList, nil, true)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			setInput = pendingEnter(cancel)
			done := make(chan error, 1)
			go func() { done <- cmdSet(ctx, []string{tc.key}) }()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) || !*restored {
					t.Fatalf("set = %v, restored %v; want context.Canceled and restored", err, *restored)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("set still waits after the context ended")
			}
			if _, ok := getSetting(t, tc.key); ok {
				t.Errorf("%s is set; want nothing stored", tc.key)
			}
		})
	}
	for _, tc := range []struct{ name, before, after, msg string }{
		{"set while picking", "", "codex", `from unset to codex`},
		{"emptied while picking", "pi", "", `from pi to ""`},
		{"set empty while picking", "", "", `from unset to ""`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			harnessPickRepo(t, true)
			repo, err := repoRoot()
			if err != nil {
				t.Fatal(err)
			}
			ap := app.New(app.Opts{})
			if tc.before != "" {
				if err := ap.Set(repo, "seat.code-writer.harness", tc.before); err != nil {
					t.Fatal(err)
				}
			}
			setInput = func() <-chan term.Input {
				if err := ap.Set(repo, "seat.code-writer.harness", tc.after); err != nil {
					t.Error(err)
				}
				ch := make(chan term.Input, 1)
				ch <- term.Input{Key: term.KeyEnter}
				close(ch)
				return ch
			}
			code, _, errOut := executeBoth(t, "set", "seat.code-writer.harness")
			want := "anjir2: seat.code-writer.harness changed " + tc.msg + " while picking; nothing changed\n"
			if code != 1 || errOut != want {
				t.Fatalf("set = %d, stderr %q; want 1, %q", code, errOut, want)
			}
			if v, _ := getSetting(t, "seat.code-writer.harness"); v != tc.after {
				t.Errorf("seat.code-writer.harness = %q; want %q (the other writer's value)", v, tc.after)
			}
		})
	}
	t.Run("keys", func(t *testing.T) {
		for key, want := range map[string]bool{"seat.code-writer.harness": true, "seat..harness": false,
			"seat.code-writer.harness.x": false, "seat.code-writer.model": false, "worker.harness": false} {
			if _, ok := app.HarnessKeySeat(key); ok != want {
				t.Errorf("HarnessKeySeat(%q) = %v; want %v", key, ok, want)
			}
		}
	})
}

// TestCommitPickCancelled: a pick that returned a name stores nothing when the
// command's context has ended by the commit: the cutoff is commitPick's check,
// whichever way the list closed.
func TestCommitPickCancelled(t *testing.T) {
	harnessPickRepo(t, true)
	repo, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var got error
	out := captureStdout(t, func() {
		got = commitPick(ctx, app.New(app.Opts{}), repo, "seat.code-writer.harness", "pi", true, pickGuard{key: "seat.code-writer.harness"})
	})
	if !errors.Is(got, context.Canceled) || out != "seat.code-writer.harness: nothing changed\n" {
		t.Fatalf("commitPick = %v, stdout %q; want context.Canceled and nothing changed", got, out)
	}
	if _, ok := getSetting(t, "seat.code-writer.harness"); ok {
		t.Error("the harness is set; want nothing stored")
	}
}
