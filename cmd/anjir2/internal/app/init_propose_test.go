package app

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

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
			got, ok := proposeWriter(tc.found, seatWriter)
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
			got, ok := proposeReviewer(tc.found, tc.writer, seatReviewer)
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
	if got := noSecondModelText(flow.Lane{Harness: "claude", Model: "m1"}); got != "reviewed needs a second model: only claude/m1 is available"+tail {
		t.Errorf("got %q", got)
	}
	if got := noSecondModelText(flow.Lane{Harness: "codex"}); got != "reviewed needs a second model: only codex (default model) is available"+tail {
		t.Errorf("got %q", got)
	}
}

// offerRepo is a temp directory with an empty .anjir2 folder and a temp HOME. It is no git repository, so
// nothing here starts a process.
func offerRepo(t *testing.T) string {
	t.Helper()
	isolateHome(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

func runOffer(t *testing.T, repo string, found []FoundHarness, input string, terminal bool) string {
	t.Helper()
	var out bytes.Buffer
	if err := New(Opts{}).OfferSeats(repo, found, bufio.NewReader(strings.NewReader(input)), &out, terminal); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

const (
	writerQ   = "Set the code-writer to claude/m1 (anjir2 set seat.code-writer.harness claude && anjir2 set seat.code-writer.model m1)? [y/N] "
	reviewerQ = "Set the code-reviewer to claude/m2 (anjir2 set seat.code-reviewer.harness claude && anjir2 set seat.code-reviewer.model m2)? [y/N] "
	laterW    = "to do it later: anjir2 set seat.code-writer.harness claude\nto do it later: anjir2 set seat.code-writer.model m1\n"
	laterR    = "to do it later: anjir2 set seat.code-reviewer.harness claude\nto do it later: anjir2 set seat.code-reviewer.model m2\n"
)

func TestOfferSeatsYesWritesBothAndReportNoLongerListsThem(t *testing.T) {
	repo := offerRepo(t)
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "y\nYES \n", true)
	want := writerQ + "set seat.code-writer.harness claude\nset seat.code-writer.model m1\n" +
		reviewerQ + "set seat.code-reviewer.harness claude\nset seat.code-reviewer.model m2\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
	if got := unsetKeys(reportSeats(repo)); len(got) != 0 {
		t.Errorf("ReportInit still lists %v", got)
	}
}

func TestOfferSeatsNoAnswerWritesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		input    string
		terminal bool
		eol      bool // the answer ended without a newline, so a newline is printed
	}{
		"n":            {"n\nn\n", true, false},
		"empty line":   {"\n\n", true, false},
		"EOF":          {"", true, true},
		"EOF after y":  {"y", true, true},
		"maybe":        {"maybe\nmaybe\n", true, false},
		"non-terminal": {"y\ny\n", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			repo := offerRepo(t)
			out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, tc.input, tc.terminal)
			nl := ""
			if !tc.terminal || tc.eol {
				nl = "\n"
			}
			// The reviewer is computed against the writer proposal, also after a no.
			want := writerQ + nl + laterW + reviewerQ + nl + laterR
			if out != want {
				t.Fatalf("output:\n%s\nwant:\n%s", out, want)
			}
			if got := unsetKeys(reportSeats(repo)); len(got) != 4 {
				t.Errorf("unset = %v, want all four", got)
			}
		})
	}
}

func TestOfferSeatsSingleModelGetsNoReviewerQuestion(t *testing.T) {
	repo := offerRepo(t)
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1")}, "n\n", true)
	want := writerQ + laterW + "reviewed needs a second model: only claude/m1 is available; one-shot runs work, a reviewed run is refused\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestOfferSeatsEmptyModelQuestionAndNote(t *testing.T) {
	repo := offerRepo(t)
	out := runOffer(t, repo, []FoundHarness{fh("codex"), fh("pi")}, "y\nn\n", true)
	want := "no suggested model for codex: set seat.code-writer.model yourself\n" +
		"Set the code-writer to codex (anjir2 set seat.code-writer.harness codex)? [y/N] set seat.code-writer.harness codex\n" +
		"no suggested model for pi: set seat.code-reviewer.model yourself\n" +
		"Set the code-reviewer to pi (anjir2 set seat.code-reviewer.harness pi)? [y/N] to do it later: anjir2 set seat.code-reviewer.harness pi\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestOfferSeatsSetSeatGetsNoProposal(t *testing.T) {
	repo := offerRepo(t)
	setSettings(t, repo, map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model": "m1"})
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "n\n", true)
	if want := reviewerQ + laterR; out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestOfferSeatsNothingFoundIsSilent(t *testing.T) {
	repo := offerRepo(t)
	if out := runOffer(t, repo, nil, "y\n", true); out != "" {
		t.Fatalf("output %q", out)
	}
}

func TestOfferSeatsReviewerAgainstRosterWriter(t *testing.T) {
	repo := offerRepo(t)
	writeProject(t, repo, chainLane("claude", "m1"))
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "n\n", true)
	if want := reviewerQ + laterR; out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

// An actor-backed writer counts as its actor's lane: ada is claude/m1, so the reviewer must be m2.
func TestOfferSeatsReviewerAgainstActorWriter(t *testing.T) {
	repo := offerRepo(t)
	writeProject(t, repo, "\n[[actors]]\nname = \"ada\"\nmodel = \"m1\"\nworkstations = [\"claude\"]\n\n[seats.code-writer]\nactor = \"ada\"\n")
	if got := reportSeats(repo).Writer; got.Harness != "claude" || got.Model != "m1" {
		t.Fatalf("writer lane = %+v, want claude/m1", got)
	}
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "n\n", true)
	if want := reviewerQ + laterR; out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestOfferSeatsActorFromLedgerSetting(t *testing.T) {
	repo := offerRepo(t)
	writeProject(t, repo, "\n[[actors]]\nname = \"ada\"\nmodel = \"m1\"\nworkstations = [\"claude\"]\n\n[seats.code-writer]\nactor = \"ada\"\n")
	setSettings(t, repo, map[string]string{"seat.code-writer.model": "m2"})
	if got := reportSeats(repo).Writer; got.Harness != "claude" || got.Model != "m2" {
		t.Fatalf("writer lane = %+v, want claude/m2: a setting wins over the actor", got)
	}
}

func TestOfferSeatsEOFMovesToNewLineOnce(t *testing.T) {
	repo := offerRepo(t)
	out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "", true)
	if !strings.Contains(out, "[y/N] \nto do it later: ") || strings.Contains(out, "[y/N] to do it later") {
		t.Errorf("EOF output:\n%s", out)
	}
	if n := strings.Count(out, "[y/N] \nto do it later: anjir2 set seat.code-writer.harness"); n != 1 {
		t.Errorf("writer newline count = %d", n)
	}
	out = runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "n\nn\n", true)
	if strings.Contains(out, "\n\n") {
		t.Errorf("an n answer added a blank line:\n%s", out)
	}
}

const unknownWriterLine = "cannot tell the writer's model: set seat.code-reviewer.harness and model yourself\n"

func TestOfferSeatsUnresolvedWriterLaneGetsNoReviewerProposal(t *testing.T) {
	// config.Load rejects an actor without workstations, so the project is empty
	// and the actor of the ledger setting is undefined; the harness stays empty.
	for name, body := range map[string]string{
		"undefined actor":       "",
		"actor no workstations": "\n[[actors]]\nname = \"ada\"\nmodel = \"m1\"\nworkstations = []\n",
	} {
		t.Run(name, func(t *testing.T) {
			repo := offerRepo(t)
			writeProject(t, repo, body)
			setSettings(t, repo, map[string]string{"seat.code-writer.actor": "ada"})
			if got := reportSeats(repo).Writer; got.Harness != "" {
				t.Fatalf("writer lane = %+v, want an empty harness", got)
			}
			out := runOffer(t, repo, []FoundHarness{fh("claude", "m1", "m2")}, "y\ny\n", true)
			if out != unknownWriterLine {
				t.Errorf("output %q, want %q", out, unknownWriterLine)
			}
			if strings.Contains(out, "seat.code-reviewer.harness claude") || strings.Contains(out, "Set the code-reviewer") {
				t.Errorf("a reviewer was proposed:\n%s", out)
			}
		})
	}
}
