package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
)

// rosterProject is the project.toml of the roster pick tests: two lanes, the
// first with an effort and a comment.
const rosterProject = `test_cmd = "true"

# writer fallback
[[roster]]
harness = "pi"
model = "m1"
effort = "low"

[[roster]]
harness = "pi"
model = "m2"
`

// rosterPickRepo is harnessPickRepo with rosterProject as the project file;
// it returns the file's path and whether raw input was restored.
func rosterPickRepo(t *testing.T, terminal bool, keys ...term.Input) (string, *bool) {
	t.Helper()
	restored := harnessPickRepo(t, terminal, keys...)
	setRun = func(context.Context, string, ...string) (string, error) { return piList, nil }
	repo, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, ".anjir2", "project.toml")
	if err := os.WriteFile(path, []byte(rosterProject), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, restored
}

// fileText reads path; a read error fails the test.
func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestSetPickRoster: on a terminal, set roster with no value picks the
// roster lanes in order: a lane of the roster keeps its block, a new lane
// comes through the harness and model lists, an unpicked lane goes, and done
// stores the order. Esc on any list, the end of the input, or a new lane the
// order already holds change nothing or are refused.
func TestSetPickRoster(t *testing.T) {
	down, enter, esc := term.Input{Key: term.KeyDown}, term.Input{Key: term.KeyEnter}, term.Input{Key: term.KeyEsc}
	t.Run("reorder and add", func(t *testing.T) {
		// lane 1: pi m2 (second row); lane 2: new, harness pi, model
		// openai/gpt-6.2-sol; lane 3: pi m1; then done.
		path, restored := rosterPickRepo(t, true, down, enter, down, enter, down, enter, enter, enter, down, enter)
		code, out, errOut := executeBoth(t, "set", "roster")
		want := "set roster:\n  1 pi m2\n  2 pi openai/gpt-6.2-sol\n  3 pi m1\n"
		if code != 0 || errOut != "" || !strings.HasSuffix(out, want) || !*restored {
			t.Fatalf("set = %d, stderr %q, stdout %q, restored %v", code, errOut, out, *restored)
		}
		for _, row := range []string{"Roster lane 1: pick a lane (↑↓ move, Enter pick, Esc cancel)", "  > 1. pi m1 ", "effort low",
			"    another lane: pick a harness and a model", "Roster lane 2: pick a harness", "Roster lane 2: pick a model for pi (2; type to filter",
			"    done: store 1 lane", "    done: store 3 lanes"} {
			if !strings.Contains(out, row) {
				t.Errorf("stdout lacks %q", row)
			}
		}
		if strings.Contains(out, "done: store 1 lanes") || strings.Contains(out, "done: store 0 lanes") {
			t.Error("stdout has the plural done row for one lane, or a done row before any pick")
		}
		wantFile := "test_cmd = \"true\"\n\n[[roster]]\nharness = \"pi\"\nmodel = \"m2\"\n\n[[roster]]\nharness = \"pi\"\nmodel = \"openai/gpt-6.2-sol\"\n\n" +
			"# writer fallback\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"low\"\n"
		if got := fileText(t, path); got != wantFile {
			t.Errorf("project.toml =\n%s\nwant\n%s", got, wantFile)
		}
	})
	t.Run("unpicked lane goes", func(t *testing.T) {
		path, _ := rosterPickRepo(t, true, enter, down, down, enter)
		if code, out, _ := executeBoth(t, "set", "roster"); code != 0 || !strings.HasSuffix(out, "set roster:\n  1 pi m1\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
		if got := fileText(t, path); strings.Contains(got, "m2") || !strings.Contains(got, "effort = \"low\"") {
			t.Errorf("project.toml =\n%s", got)
		}
	})
	t.Run("a new lane equal to a roster lane keeps its block", func(t *testing.T) {
		// new lane pi, typed m1: the roster's own pi m1 with its effort.
		path, _ := rosterPickRepo(t, true, down, down, enter, down, enter,
			term.Input{Key: term.KeyRune, Rune: 'm'}, term.Input{Key: term.KeyRune, Rune: '1'}, enter, down, down, enter)
		if code, out, _ := executeBoth(t, "set", "roster"); code != 0 || !strings.HasSuffix(out, "set roster:\n  1 pi m1\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
		if got := fileText(t, path); !strings.Contains(got, "# writer fallback\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"low\"\n") {
			t.Errorf("project.toml =\n%s", got)
		}
	})
	t.Run("a new lane already picked", func(t *testing.T) {
		// lane 1: pi m2; then new pi, typed m2: refused, lane 2 still open; done.
		path, _ := rosterPickRepo(t, true, down, enter, down, enter, down, enter,
			term.Input{Key: term.KeyRune, Rune: 'm'}, term.Input{Key: term.KeyRune, Rune: '2'}, enter, down, down, enter)
		code, out, _ := executeBoth(t, "set", "roster")
		if code != 0 || !strings.Contains(out, "pi m2 is lane 1 already\n") || !strings.HasSuffix(out, "set roster:\n  1 pi m2\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
		if got := fileText(t, path); strings.Contains(got, "m1") {
			t.Errorf("project.toml =\n%s", got)
		}
	})
	t.Run("suggestions, a failed list and a harness with no models", func(t *testing.T) {
		// lane 1: new, claude (no list), sonnet; lane 2: new, pi whose list
		// fails, haiku; lane 3: new, omp (no models); then done.
		path, _ := rosterPickRepo(t, true, down, down, enter, enter, enter,
			down, down, enter, down, enter, down, enter,
			down, down, enter, down, down, down, enter,
			down, down, down, enter)
		setRun = func(context.Context, string, ...string) (string, error) { return "", errors.New("boom") }
		setSize = func() (int, int) { return 120, 24 }
		code, out, errOut := executeBoth(t, "set", "roster")
		if code != 0 || errOut != "" || !strings.HasSuffix(out, "set roster:\n  1 claude sonnet\n  2 pi haiku\n  3 omp\n") {
			t.Fatalf("set = %d, stderr %q, stdout %q", code, errOut, out)
		}
		for _, want := range []string{"Roster lane 1: pick a model for claude (3; claude cannot list its models; anjir2's suggestions)",
			"type another name to use it as typed", "could not read pi's model list (boom); showing anjir2's suggested names\n",
			"no suggested model for omp: the lane runs its default model\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout lacks %q", want)
			}
		}
		wantFile := "test_cmd = \"true\"\n\n[[roster]]\nharness = \"claude\"\nmodel = \"sonnet\"\n\n[[roster]]\nharness = \"pi\"\nmodel = \"haiku\"\n\n" +
			"[[roster]]\nharness = \"omp\"\n"
		if got := fileText(t, path); got != wantFile {
			t.Errorf("project.toml =\n%s\nwant\n%s", got, wantFile)
		}
	})
	t.Run("two lanes with the same name", func(t *testing.T) {
		// Pick the second pi m1 (effort high), then done: only its block stays.
		path, _ := rosterPickRepo(t, true, down, enter, down, down, enter)
		text := "test_cmd = \"true\"\n\n# low\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"low\"\n\n" +
			"# high\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"high\"\n"
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, _ := executeBoth(t, "set", "roster")
		if code != 0 || !strings.Contains(out, "    2. pi m1 ") || !strings.HasSuffix(out, "set roster:\n  1 pi m1\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
		want := "test_cmd = \"true\"\n\n# high\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"high\"\n"
		if got := fileText(t, path); got != want {
			t.Errorf("project.toml = %q; want %q", got, want)
		}
	})
	t.Run("a bare lane is shown and kept", func(t *testing.T) {
		// lane 1: pi m2 (second row); lane 2: the bare lane; then done.
		path, _ := rosterPickRepo(t, true, down, enter, enter, down, down, enter)
		if err := os.WriteFile(path, []byte("test_cmd = \"true\"\n\n[[roster]]\n\n[[roster]]\nharness = \"pi\"\nmodel = \"m2\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, _ := executeBoth(t, "set", "roster")
		if code != 0 || !strings.Contains(out, "  > 1. (empty lane)") || !strings.HasSuffix(out, "set roster:\n  1 pi m2\n  2 (empty lane)\n") {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
		if got, want := fileText(t, path), "test_cmd = \"true\"\n\n[[roster]]\nharness = \"pi\"\nmodel = \"m2\"\n\n[[roster]]\n"; got != want {
			t.Errorf("project.toml = %q; want %q", got, want)
		}
	})
	t.Run("a long effort keeps the action rows whole", func(t *testing.T) {
		path, _ := rosterPickRepo(t, true, esc)
		if err := os.WriteFile(path, []byte("[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \""+strings.Repeat("x", 200)+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		setSize = func() (int, int) { return 60, 24 }
		_, out, _ := executeBoth(t, "set", "roster")
		for _, want := range []string{"    another lane: pick a harness and a model  ", "effort xxxxxx…\r\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout lacks %q:\n%q", want, out)
			}
		}
	})
	t.Run("30 columns", func(t *testing.T) {
		rosterPickRepo(t, true, down, down, enter, esc)
		setSize = func() (int, int) { return 30, 24 }
		_, out, _ := executeBoth(t, "set", "roster")
		for _, want := range []string{"\r\x1b[KLane 1\r\n", "\r\x1b[KLane 1: harness\r\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout lacks the short head line %q:\n%q", want, out)
			}
		}
	})
	// Keys after an Esc would pick on, so the list named in never must not
	// be drawn.
	more := []term.Input{down, down, down, enter, enter}
	for _, tc := range []struct {
		name, never string
		keys        []term.Input
	}{
		{"esc on the lane list", "Roster lane 3", append([]term.Input{down, enter, esc}, more...)},
		{"esc on the harness list", "Roster lane 2", append([]term.Input{down, down, enter, esc}, more...)},
		{"esc on the model list", "Roster lane 2", append([]term.Input{down, down, enter, down, enter, esc}, more...)},
		{"input ends", "Roster lane 3", []term.Input{down, enter}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, restored := rosterPickRepo(t, true, tc.keys...)
			code, out, _ := executeBoth(t, "set", "roster")
			if code != 0 || !strings.HasSuffix(out, "roster: nothing changed\n") || !*restored || strings.Contains(out, tc.never) {
				t.Fatalf("set = %d, stdout %q, restored %v; want no %q", code, out, *restored, tc.never)
			}
			if got := fileText(t, path); got != rosterProject {
				t.Errorf("project.toml changed:\n%s", got)
			}
		})
	}
	t.Run("file changed while picking", func(t *testing.T) {
		// new lane pi openai/gpt-6.2-sol, then done (the fourth row).
		path, _ := rosterPickRepo(t, true, down, down, enter, down, enter, enter, down, down, down, enter)
		changed := rosterProject + "keep_panes = true\n"
		setRun = func(context.Context, string, ...string) (string, error) {
			if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			return piList, nil
		}
		code, _, errOut := executeBoth(t, "set", "roster")
		if code != 1 || !strings.HasSuffix(errOut, "project.toml changed while picking; nothing changed\n") {
			t.Fatalf("set = %d, stderr %q", code, errOut)
		}
		if got := fileText(t, path); got != changed {
			t.Errorf("project.toml =\n%s", got)
		}
	})
	t.Run("cancel at the model lookup", func(t *testing.T) {
		path, _ := rosterPickRepo(t, true, down, down, enter, down, enter)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		setRun = func(context.Context, string, ...string) (string, error) {
			cancel()
			return "", errors.New("signal: killed")
		}
		out, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		oldOut := os.Stdout
		os.Stdout = out
		err = setPickRoster(ctx)
		os.Stdout = oldOut
		if closeErr := out.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if !errors.Is(err, context.Canceled) || !strings.Contains(fileText(t, out.Name()), "roster: nothing changed\n") {
			t.Fatalf("set roster = %v; stdout %q", err, fileText(t, out.Name()))
		}
		if got := fileText(t, path); got != rosterProject {
			t.Errorf("project.toml changed:\n%s", got)
		}
	})
}

// TestSetPickRosterNoTerminal: without a terminal, or when raw input cannot
// start, set roster prints the roster numbered and an error, and writes
// nothing; a value after roster is refused as before.
func TestSetPickRosterNoTerminal(t *testing.T) {
	wantOut := "roster of .anjir2/project.toml (tried in this order):\n  1 pi m1  effort low\n  2 pi m2\n"
	wantErr := "anjir2: " + rosterNoTerminal + "\n"
	t.Run("no terminal", func(t *testing.T) {
		path, _ := rosterPickRepo(t, false)
		code, out, errOut := executeBoth(t, "set", "roster")
		if code != 1 || out != wantOut || errOut != wantErr || fileText(t, path) != rosterProject {
			t.Fatalf("set = %d, stdout %q, stderr %q", code, out, errOut)
		}
	})
	t.Run("raw input fails", func(t *testing.T) {
		rosterPickRepo(t, true)
		setRawInput = func() (func(), bool) { return nil, false }
		if code, out, errOut := executeBoth(t, "set", "roster"); code != 1 || out != wantOut || errOut != wantErr {
			t.Fatalf("set = %d, stdout %q, stderr %q", code, out, errOut)
		}
	})
	t.Run("empty roster", func(t *testing.T) {
		path, _ := rosterPickRepo(t, false)
		if err := os.WriteFile(path, []byte("test_cmd = \"true\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out, _ := executeBoth(t, "set", "roster"); code != 1 || out != "no [[roster]] lanes in .anjir2/project.toml\n" {
			t.Fatalf("set = %d, stdout %q", code, out)
		}
	})
	t.Run("a value is refused", func(t *testing.T) {
		path, _ := rosterPickRepo(t, true)
		if code, _, errOut := executeBoth(t, "set", "roster", "pi"); code != 1 || !strings.HasPrefix(errOut, "anjir2: unknown settings key \"roster\"") || fileText(t, path) != rosterProject {
			t.Fatalf("set roster pi = %d, stderr %q", code, errOut)
		}
	})
	t.Run("usage", func(t *testing.T) {
		for _, line := range []string{"set roster with no value picks the order of the [[roster]] lanes in\n",
			".anjir2/project.toml on a terminal. A new lane comes from the same two lists\n"} {
			if !strings.Contains(usage, line) {
				t.Errorf("usage lacks %q", line)
			}
		}
	})
}
