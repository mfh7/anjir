package main

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// seatPickRepo is a repository with no seat lane set, the init seams finding
// claude (2.3.0) and pi (0.88.3), pi listing piList, and the set seams on a
// terminal of 80x24 that feed keys to the pick lists. It returns the repo and
// whether raw input was restored.
func seatPickRepo(t *testing.T, keys ...term.Input) (string, *bool) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	testenv.Home(t, t.TempDir())
	t.Chdir(repo)
	oldLook, oldRun := initLookPath, initRun
	oldSetRun, oldTerm, oldRaw, oldIn, oldSize := setRun, setTerminal, setRawInput, setInput, setSize
	t.Cleanup(func() {
		initLookPath, initRun = oldLook, oldRun
		setRun, setTerminal, setRawInput, setInput, setSize = oldSetRun, oldTerm, oldRaw, oldIn, oldSize
	})
	versions := map[string]string{"claude": "2.3.0\n", "pi": "0.88.3"}
	initLookPath = func(cmd string) (string, error) {
		if _, ok := versions[cmd]; ok {
			return "/bin/" + cmd, nil
		}
		return "", exec.ErrNotFound
	}
	initRun = func(_ context.Context, name string, _ ...string) (string, error) { return versions[name], nil }
	setRun = func(context.Context, string, ...string) (string, error) { return piList, nil }
	restored := new(bool)
	setTerminal = func() bool { return true }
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
	return repo, restored
}

// runSeatPick runs init's lane offer on a terminal and returns its output.
func runSeatPick(t *testing.T, repo string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := initHarnesses(t.Context(), app.New(app.Opts{}), repo, bufio.NewReader(strings.NewReader("")), &out,
		initLookPath, initRun, true)
	return out.String(), err
}

// wantSettings checks each seat key's stored value; "" means unset.
func wantSettings(t *testing.T, want map[string]string) {
	t.Helper()
	for key, w := range want {
		v, ok := getSetting(t, key)
		if w == "" && ok || w != "" && v != w {
			t.Errorf("%s = %q (set %v); want %q", key, v, ok, w)
		}
	}
}

// TestInitSeatPicks: on a terminal init offers each unset seat's lane through
// set's harness list and then that harness's model list (mockup frame (a), and
// frame (d) for a harness that cannot list), and stores the pair after the
// model pick. Esc or the end of the input on either list stores nothing for
// that seat, and a reviewer pick on the writer's model stores nothing.
func TestInitSeatPicks(t *testing.T) {
	down, enter, esc := term.Input{Key: term.KeyDown}, term.Input{Key: term.KeyEnter}, term.Input{Key: term.KeyEsc}
	t.Run("frame a", func(t *testing.T) {
		repo, restored := seatPickRepo(t, down, enter, enter, enter, enter)
		setSize = func() (int, int) { return 120, 24 }
		out, err := runSeatPick(t, repo)
		if err != nil || !*restored {
			t.Fatalf("init = %v, restored %v:\n%s", err, *restored, out)
		}
		for _, want := range []string{
			"Code-writer seat: pick a harness (↑↓ move, Enter pick, Esc skip)",
			"  > claude    found 2.3.0", "    pi        found 0.88.3", "    codex     not found",
			"Code-writer seat: pick a model for pi (2; type to filter, Enter pick, Esc skip)",
			"  > openai/gpt-6.2-sol  272K",
			"set seat.code-writer.harness pi\nset seat.code-writer.model openai/gpt-6.2-sol\n",
			"Code-reviewer seat: pick a harness (↑↓ move, Enter pick, Esc skip)",
			"Code-reviewer seat: pick a model for claude (3; claude cannot list its models; anjir2's suggestions)",
			"set seat.code-reviewer.harness claude\nset seat.code-reviewer.model sonnet\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%q", want, out)
			}
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model": "openai/gpt-6.2-sol",
			"seat.code-reviewer.harness": "claude", "seat.code-reviewer.model": "sonnet"})
	})
	t.Run("frame f", func(t *testing.T) {
		repo, _ := seatPickRepo(t, enter, enter, enter, enter)
		setSize = func() (int, int) { return 60, 24 }
		out, err := runSeatPick(t, repo)
		for _, want := range []string{"Code-writer: model for claude (3)\r\n", "Code-reviewer: harness\r\n"} {
			if err != nil || !strings.Contains(out, want) {
				t.Errorf("init = %v; output lacks %q:\n%q", err, want, out)
			}
		}
	})
	t.Run("a set seat is not offered, versions read once", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, enter, enter)
		for k, v := range map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model": "opus"} {
			if err := app.New(app.Opts{}).Set(repo, k, v); err != nil {
				t.Fatal(err)
			}
		}
		runs := map[string]int{}
		run := initRun
		initRun = func(ctx context.Context, name string, args ...string) (string, error) {
			runs[name]++
			return run(ctx, name, args...)
		}
		out, err := runSeatPick(t, repo)
		if err != nil || strings.Contains(out, "Code-writer seat") || strings.Contains(out, "seat.code-writer") || !strings.Contains(out, "set seat.code-reviewer.harness pi\nset seat.code-reviewer.model openai/gpt-6.2-sol\n") {
			t.Fatalf("init = %v:\n%q", err, out)
		}
		if runs["claude"] != 1 || runs["pi"] != 1 {
			t.Errorf("version commands = %v; want each once (init's detection)", runs)
		}
	})
	t.Run("list fails, then a harness with no models", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, enter, enter, down, down, enter)
		look := initLookPath
		initLookPath = func(cmd string) (string, error) {
			if cmd == "omp" {
				return "/bin/omp", nil
			}
			return look(cmd)
		}
		setRun = func(context.Context, string, ...string) (string, error) { return "", errors.New("boom") }
		out, err := runSeatPick(t, repo)
		for _, want := range []string{
			"could not read pi's model list (boom); showing anjir2's suggested names\n",
			"set seat.code-writer.harness pi\nset seat.code-writer.model sonnet\n",
			"no suggested model for omp: set seat.code-reviewer.model yourself\nset seat.code-reviewer.harness omp\n",
		} {
			if err != nil || !strings.Contains(out, want) {
				t.Errorf("init = %v; output lacks %q:\n%q", err, want, out)
			}
		}
		wantSettings(t, map[string]string{"seat.code-reviewer.harness": "omp", "seat.code-reviewer.model": ""})
	})
	t.Run("esc on the harness list", func(t *testing.T) {
		repo, _ := seatPickRepo(t, esc)
		out, err := runSeatPick(t, repo)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"seat.code-writer: nothing changed (later: anjir2 set seat.code-writer.harness, then anjir2 set seat.code-writer.model)\n",
			"cannot tell the writer's model: set seat.code-reviewer.harness and model yourself\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%q", want, out)
			}
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "", "seat.code-writer.model": ""})
	})
	t.Run("esc on the model list stores no harness", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, enter, esc)
		out, err := runSeatPick(t, repo)
		if err != nil || !strings.Contains(out, "seat.code-writer: nothing changed") {
			t.Fatalf("init = %v:\n%q", err, out)
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "", "seat.code-writer.model": ""})
	})
	t.Run("input ends", func(t *testing.T) {
		repo, restored := seatPickRepo(t)
		out, err := runSeatPick(t, repo)
		if err != nil || !*restored || !strings.Contains(out, "seat.code-writer: nothing changed") {
			t.Fatalf("init = %v, restored %v:\n%q", err, *restored, out)
		}
		if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
			t.Errorf("ledger stat = %v; want no ledger created", err)
		}
	})
	t.Run("reviewer on the writer's model", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, enter, enter, down, enter, enter)
		out, err := runSeatPick(t, repo)
		want := "the reviewer must run a different model than the writer (pi/openai/gpt-6.2-sol): seat.code-reviewer: nothing changed"
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("init = %v; output lacks %q:\n%q", err, want, out)
		}
		wantSettings(t, map[string]string{"seat.code-writer.model": "openai/gpt-6.2-sol", "seat.code-reviewer.harness": "", "seat.code-reviewer.model": ""})
	})
	for _, tc := range []struct{ key, value, msg string }{
		{"seat.code-writer.model", "opus", "seat.code-writer.model changed from unset to opus while picking; nothing changed"},
		{"seat.code-writer.harness", "claude", "seat.code-writer.harness changed from unset to claude while picking; nothing changed"},
	} {
		t.Run("changed while picking: "+tc.key, func(t *testing.T) {
			repo, _ := seatPickRepo(t, down, enter, enter)
			first := true
			setSize = func() (int, int) {
				if first {
					first = false
					if err := app.New(app.Opts{}).Set(repo, tc.key, tc.value); err != nil {
						t.Fatal(err)
					}
				}
				return 80, 24
			}
			_, err := runSeatPick(t, repo)
			if err == nil || err.Error() != tc.msg {
				t.Fatalf("init = %v; want %q", err, tc.msg)
			}
			want := map[string]string{"seat.code-writer.harness": "", "seat.code-writer.model": ""}
			want[tc.key] = tc.value
			wantSettings(t, want)
		})
	}
	t.Run("reviewer filled while the writer picks", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, enter, enter)
		first := true
		setSize = func() (int, int) {
			if first {
				first = false
				if err := app.New(app.Opts{}).Set(repo, "seat.code-reviewer.harness", "claude"); err != nil {
					t.Fatal(err)
				}
			}
			return 80, 24
		}
		out, err := runSeatPick(t, repo)
		want := "seat.code-reviewer.harness was set while init ran: seat.code-reviewer: nothing changed"
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "Code-reviewer seat") {
			t.Fatalf("init = %v; want %q and no reviewer list:\n%q", err, want, out)
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "pi", "seat.code-reviewer.harness": "claude", "seat.code-reviewer.model": ""})
	})
	t.Run("cancel at the model lookup", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, down, down, down, enter)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		setRun = func(context.Context, string, ...string) (string, error) {
			cancel()
			return "", errors.New("signal: killed")
		}
		var out strings.Builder
		err := initHarnesses(ctx, app.New(app.Opts{}), repo, bufio.NewReader(strings.NewReader("")), &out, initLookPath, initRun, true)
		if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "seat.code-writer: nothing changed") {
			t.Fatalf("init = %v; want context.Canceled and the seat's line:\n%q", err, out.String())
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "", "seat.code-writer.model": ""})
	})
	t.Run("a kept model reaches the reviewer check", func(t *testing.T) {
		repo, _ := seatPickRepo(t, down, down, down, enter, down, enter,
			term.Input{Key: term.KeyRune, Rune: 'm'}, term.Input{Key: term.KeyRune, Rune: '1'}, enter)
		if err := app.New(app.Opts{}).Set(repo, "seat.code-writer.model", "m1"); err != nil {
			t.Fatal(err)
		}
		out, err := runSeatPick(t, repo)
		want := "the reviewer must run a different model than the writer (omp/m1): seat.code-reviewer: nothing changed"
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("init = %v; output lacks %q:\n%q", err, want, out)
		}
		wantSettings(t, map[string]string{"seat.code-writer.harness": "omp", "seat.code-writer.model": "m1", "seat.code-reviewer.harness": "", "seat.code-reviewer.model": ""})
	})
}

// TestInitSeatPickFallsBack: without raw input, or without a terminal on
// stdout, init asks the yes/no question as before the pick lists; nothing is
// drawn and nothing is stored for an empty answer.
func TestInitSeatPickFallsBack(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		raw      bool
	}{{"no raw input", true, false}, {"stdout not a terminal", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := seatPickRepo(t, term.Input{Key: term.KeyEnter})
			setTerminal = func() bool { return tc.terminal }
			raw := tc.raw
			setRawInput = func() (func(), bool) { return func() {}, raw }
			out, err := runSeatPick(t, repo)
			if err != nil || !strings.Contains(out, "Set the code-writer to ") || strings.Contains(out, "pick a harness") {
				t.Fatalf("init = %v:\n%q", err, out)
			}
			wantSettings(t, map[string]string{"seat.code-writer.harness": ""})
		})
	}
}
