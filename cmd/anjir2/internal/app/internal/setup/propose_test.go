package setup

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The seat names of the built-in roles, as the tests pin them.
const (
	seatWriter   = "code-writer"
	seatReviewer = "code-reviewer"
)

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories, so no test
// of this package can reach a real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

func fh(name string, models ...string) FoundHarness {
	return FoundHarness{Name: name, Cmd: name, Version: "1", SuggestedModels: models}
}

func TestProposeWriter(t *testing.T) {
	isolateHome(t)
	for name, tc := range map[string]struct {
		found []FoundHarness
		want  SeatProposal
		ok    bool
	}{
		"nothing found":        {nil, SeatProposal{}, false},
		"first with models":    {[]FoundHarness{fh("codex"), fh("pi", "a", "b"), fh("claude", "c")}, SeatProposal{seatWriter, "pi", "a"}, true},
		"none has suggestions": {[]FoundHarness{fh("codex"), fh("pi")}, SeatProposal{seatWriter, "codex", ""}, true},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := ProposeWriter(tc.found, seatWriter)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got %+v %v, want %+v %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	if n := (SeatProposal{Seat: seatWriter, Harness: "codex"}).Note(); n != "no suggested model for codex: set seat.code-writer.model yourself" {
		t.Errorf("note = %q", n)
	}
}

func TestProposeReviewer(t *testing.T) {
	isolateHome(t)
	w := flow.Lane{Harness: "claude", Model: "m1"}
	for name, tc := range map[string]struct {
		found  []FoundHarness
		writer flow.Lane
		want   SeatProposal
		ok     bool
	}{
		"next model on the same harness": {[]FoundHarness{fh("claude", "m1", "m2")}, w, SeatProposal{seatReviewer, "claude", "m2"}, true},
		"model on another harness":       {[]FoundHarness{fh("claude", "m1"), fh("pi", "p1")}, w, SeatProposal{seatReviewer, "pi", "p1"}, true},
		"same model string elsewhere":    {[]FoundHarness{fh("claude", "m1"), fh("pi", "m1", "p2")}, w, SeatProposal{seatReviewer, "pi", "p2"}, true},
		"empty-model harness comes last": {[]FoundHarness{fh("claude", "m1"), fh("codex"), fh("pi", "p1")}, w, SeatProposal{seatReviewer, "pi", "p1"}, true},
		"empty model on another harness": {[]FoundHarness{fh("claude", "m1"), fh("codex")}, w, SeatProposal{seatReviewer, "codex", ""}, true},
		"empty model on writer harness":  {[]FoundHarness{fh("claude")}, flow.Lane{Harness: "claude"}, SeatProposal{}, false},
		"single model":                   {[]FoundHarness{fh("claude", "m1")}, w, SeatProposal{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := ProposeReviewer(tc.found, tc.writer, seatReviewer)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got %+v %v, want %+v %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	if n := (SeatProposal{Seat: seatReviewer, Harness: "codex"}).Note(); n != "no suggested model for codex: set seat.code-reviewer.model yourself" {
		t.Errorf("note = %q", n)
	}
}

func TestNoSecondModelText(t *testing.T) {
	isolateHome(t)
	const tail = "; one-shot runs work, a reviewed run is refused"
	if got := NoSecondModelText(flow.Lane{Harness: "claude", Model: "m1"}); got != "reviewed needs a second model: only claude/m1 is available"+tail {
		t.Errorf("got %q", got)
	}
	if got := NoSecondModelText(flow.Lane{Harness: "codex"}); got != "reviewed needs a second model: only codex (default model) is available"+tail {
		t.Errorf("got %q", got)
	}
}
