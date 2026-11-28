package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// piModels is a sample of `pi --list-models` (2026-11-27).
const piModels = "provider  model        context  max-out  thinking  images\n" +
	"openai    gpt-6.2-sol  272K     128K     yes       yes\n" +
	"openai    gpt-6.1-sol  272K     128K     yes       yes\n" +
	"kenari    gpt-6-2-sol  920K     128K     yes       yes\n"

// TestModelWarning: a seat model key is checked against the list of the
// seat's harness: a name the list does not know gets one warning with the
// closest names, a known, bare, suffixed or suggested name none, and a list that
// fails says so. A seat without a harness, a harness that cannot list (claude
// is never run for it) and a key that is no model key start nothing.
func TestModelWarning(t *testing.T) {
	a, repo := setRepo(t)
	var calls []string
	out, fail := piModels, error(nil)
	run := func(_ context.Context, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return out, fail
	}
	check := func(key, value, want string) {
		t.Helper()
		if got := a.ModelWarning(t.Context(), repo, key, value, run); got != want {
			t.Errorf("ModelWarning(%s, %s) = %q, want %q", key, value, got, want)
		}
	}
	check("seat.code-writer.model", "openai/gpt-6.2-soll", "")
	if len(calls) != 0 {
		t.Fatalf("a seat without a harness setting ran %q", calls)
	}
	if err := a.Set(repo, "seat.code-writer.harness", "pi"); err != nil {
		t.Fatal(err)
	}
	check("seat.code-writer.model", "openai/gpt-6.2-soll",
		"openai/gpt-6.2-soll is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol)")
	if want := []string{"pi --list-models"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	check("seat.code-writer.model.reviewed", "openai/gpt-6.2-soll",
		"openai/gpt-6.2-soll is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol)")
	for _, known := range []string{"openai/gpt-6.2-sol", "gpt-6.1-sol", "openai/gpt-6.2-sol:high", "haiku"} {
		check("seat.code-writer.model", known, "")
	}
	check("seat.code-writer.model", "openai/gpt-6.2-soll\n\tB",
		"openai/gpt-6.2-soll  B is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol)")
	check("seat.code-writer.model", "openai/gpt-6.0-sol",
		"openai/gpt-6.0-sol is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol, openai/gpt-6.1-sol)")
	out = "provider model context\np m1 1K\np m2 1K\np m3 1K\np m4 1K\n"
	check("seat.code-writer.model", "p/m9", "p/m9 is not in pi's model list; stored as typed (closest: p/m1, p/m2, p/m3)")
	out = ""
	check("seat.code-writer.model", "x/y", "could not read pi's model list (pi-table: no model in the output); x/y is stored as typed")
	out, fail = "", errors.New("pi: exit status 1")
	check("seat.code-writer.model", "x/y", "could not read pi's model list (pi: exit status 1); x/y is stored as typed")
	fail = errors.New("pi: exit status 1: Error: Server process exited with code 1\n    at serve (unknown)")
	check("seat.code-writer.model", "x/y", "could not read pi's model list (pi: exit status 1: Error: Server process exited with code 1); x/y is stored as typed")
	fail = errors.New(strings.Repeat("e", 200))
	check("seat.code-writer.model", "x/y", "could not read pi's model list ("+strings.Repeat("e", 160)+"); x/y is stored as typed")
	calls = nil
	check("seat.code-writer.effort", "high", "")
	check("seat.code-writer.model", "", "")
	if err := a.Set(repo, "seat.code-reviewer.harness", "claude"); err != nil {
		t.Fatal(err)
	}
	check("seat.code-reviewer.model", "no-such-model", "")
	if len(calls) != 0 {
		t.Errorf("calls = %q, want none (claude cannot list; not a model key; empty value)", calls)
	}
}

// TestRunModelList: the list command gets its deadline even when a process it
// started keeps the output pipe open, its output is capped, and a failure
// carries the exit status and stderr.
func TestRunModelList(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := app.RunModelList(ctx, "sh", "-c", "sleep 15 & sleep 15"); err == nil {
		t.Error("RunModelList past its deadline returned no error")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("RunModelList returned after %v; want the deadline plus the 2 s pipe wait", d)
	}
	// Whole lines of two bytes fill the cap exactly, so none is cut
	// (TestWholeLines covers a cut last line).
	out, err := app.RunModelList(t.Context(), "sh", "-c", "yes a | head -c 2000000")
	if err != nil || len(out) != 1<<20 {
		t.Errorf("RunModelList = %d bytes, %v; want 1048576 bytes and no error", len(out), err)
	}
	if _, err := app.RunModelList(t.Context(), "sh", "-c", "echo boom >&2; exit 3"); err == nil || err.Error() != "sh: exit status 3: boom" {
		t.Errorf("RunModelList error = %v, want %q", err, "sh: exit status 3: boom")
	}
}
