package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// handWriterLine is the dispatch line a hand writer leaves at its seat open.
func handWriterLine(seat, sha string) string {
	return handWriterPrefix + seat + " on fake/hand-model pane hand-pane from " + sha + ", dirty: none"
}

// handCommitLine is the dispatch line the flow records for its own hand commit.
func handCommitLine(sha string) string {
	return handCommitPrefix + sha
}

// blockingVerdictEvent is the verdict event that bounds a note round.
func blockingVerdictEvent(id int64) ledger.Event {
	return ledger.Event{ID: id, Kind: "verdict", Line: "VERDICT: blocking: x"}
}

// TestPlanHandContinueLimit: the hand continue is planned one continue below
// the limit and refused at the limit.
func TestPlanHandContinueLimit(t *testing.T) {
	base := ContinueInput{
		Task:           ledger.Task{ID: "T-9", Status: "stopped"},
		Request:        Request{Tier: TierOneShot, Seat: "code-writer"},
		HasRequest:     true,
		Worktree:       "/tmp/wt",
		WorktreeExists: true,
		WorktreeClean:  false,
		Tip:            "sha-1",
		Runs: []ledger.Run{
			{ID: 1, Task: "T-9", Role: "code-writer", Origin: ledger.OriginHand, Status: "done"},
		},
		Events: []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: handWriterLine("code-writer", "sha-1")},
		},
	}

	t.Run("one below the limit is planned", func(t *testing.T) {
		in := base
		in.Continues = continueLimit - 1
		plan, ok := planHandContinue(in, false)
		if !ok {
			t.Fatalf("planHandContinue = %+v, false; want a plan", plan)
		}
		if plan.Next != NextHandCommit || !plan.HandWriter || plan.Reason != "" {
			t.Fatalf("plan = %+v, want the hand commit plan", plan)
		}
	})

	t.Run("at the limit is refused", func(t *testing.T) {
		in := base
		in.Continues = continueLimit
		plan, ok := planHandContinue(in, false)
		if !ok {
			t.Fatalf("planHandContinue = %+v, false; want a refusal", plan)
		}
		if plan.Next != "" || !strings.Contains(plan.Reason, "continue is limited") {
			t.Fatalf("plan = %+v, want the continue limit refusal", plan)
		}
	})
}

// TestHandBaseFirstEvent: a hand writer's dispatch at index 0 is read, sha and
// id. The idx < 0 guard is EQUIVALENT: the required "hand writer " prefix puts
// the " from " separator at byte 12 or later, never at byte 0.
func TestHandBaseFirstEvent(t *testing.T) {
	events := []ledger.Event{
		{ID: 7, Kind: "dispatch", Line: handWriterLine("code-writer", "sha-1")},
	}
	sha, id, ok := handBase(events)
	if !ok || sha != "sha-1" || id != 7 {
		t.Fatalf("handBase = %q, %d, %v; want sha-1, 7, true", sha, id, ok)
	}
}

// TestHandCommitAfterBoundary: a hand commit event at afterID is not returned,
// the one right after it is.
func TestHandCommitAfterBoundary(t *testing.T) {
	events := []ledger.Event{
		{ID: 5, Kind: "dispatch", Line: handCommitLine("sha-1")},
	}
	if id, ok := handCommitAfter(events, 5); ok {
		t.Fatalf("handCommitAfter(afterID=5) = %d, true; want the event at the boundary skipped", id)
	}
	if id, ok := handCommitAfter(events, 4); !ok || id != 5 {
		t.Fatalf("handCommitAfter(afterID=4) = %d, %v; want 5, true", id, ok)
	}
}

// TestCheckpointAfterBoundary: only a checkpoint strictly after afterID counts,
// and a non-checkpoint event after it is skipped.
func TestCheckpointAfterBoundary(t *testing.T) {
	written := `{"stage":"written","sha":"sha-2"}`
	events := []ledger.Event{
		{ID: 5, Kind: "checkpoint", Line: written},
		{ID: 6, Kind: "checkpoint", Line: `{"stage":"tested","sha":"sha-3"}`},
	}

	if cp, ok := checkpointAfter(events[:1], 5); ok {
		t.Fatalf("checkpointAfter(afterID=5) = %+v, true; want the event at the boundary skipped", cp)
	}
	cp, ok := checkpointAfter(events, 5)
	if !ok || cp.Stage != "tested" || cp.SHA != "sha-3" {
		t.Fatalf("checkpointAfter(afterID=5) = %+v, %v; want the newest checkpoint after it", cp, ok)
	}
	nonCheckpoint := []ledger.Event{{ID: 6, Kind: "dispatch", Line: written}}
	if cp, ok := checkpointAfter(nonCheckpoint, 5); ok {
		t.Fatalf("checkpointAfter = %+v, true; want a non-checkpoint event skipped", cp)
	}
	if cp, ok := checkpointAfter(events, 6); ok {
		t.Fatalf("checkpointAfter(afterID=6) = %+v, true; want no checkpoint after it", cp)
	}
}

// TestHandWriterCommitAfterBase: the hand commit step reads the report after
// the base and records its own hand commit when none is there. The
// event.ID <= baseID guard is EQUIVALENT: ledger ids are unique, so the event
// at baseID is the hand writer's own dispatch, which matches neither the
// report branch nor the hand commit branch.
func TestHandWriterCommitAfterBase(t *testing.T) {
	t.Run("report after base is seen", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHandWriter(t, e, handReq())
		e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
		handReport(t, e, id)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		events, err := e.led.Events(id)
		if err != nil {
			t.Fatal(err)
		}
		var reportEventID int64
		for _, event := range events {
			if event.Kind == "report" {
				reportEventID = event.ID
			}
		}
		if reportEventID == 0 {
			t.Fatalf("no report event; events = %+v", events)
		}
		written := 0
		for _, cp := range checkpoints(t, e.led, id) {
			if cp.Stage != "written" {
				continue
			}
			written++
			if cp.ReportID != reportEventID {
				t.Fatalf("written checkpoint ReportID = %d, want the report event %d", cp.ReportID, reportEventID)
			}
		}
		if written != 1 {
			t.Fatalf("written checkpoints = %d, want 1", written)
		}
	})

	t.Run("hand commit after base counts as committed", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHandWriter(t, e, handReq())
		if err := e.led.AddEvent(id, "report", "hand work"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.AddEvent(id, "dispatch", handCommitLine("sha-1")); err != nil {
			t.Fatal(err)
		}
		e.git.headFn = func(int) string { return "sha-2" }

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if got := countLines(eventLines(t, e.led, id, "dispatch"), handCommitPrefix); got != 1 {
			t.Fatalf("hand commit events = %d, want the one already recorded", got)
		}
		if e.git.commits != 0 {
			t.Fatalf("commits = %d, want none: the flow's hand commit is the tip", e.git.commits)
		}
	})

	t.Run("missing hand commit is recorded", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHandWriter(t, e, handReq())
		e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
		handReport(t, e, id)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if got := countLines(eventLines(t, e.led, id, "dispatch"), handCommitPrefix); got != 1 {
			t.Fatalf("hand commit events = %d, want the flow's own hand commit", got)
		}
	})
}

// countLines counts the lines that start with prefix.
func countLines(lines []string, prefix string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
}

// TestWaitFixNoteTimeoutNote: a hold that ends with no note records the timeout
// line and returns no error; a failed recording comes back as an error.
func TestWaitFixNoteTimeoutNote(t *testing.T) {
	const hold = 5 * time.Millisecond

	t.Run("no note within the hold", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)

		note, filed, err := e.deps.waitFixNote(context.Background(), noteStep(e, id), hold)
		if err != nil {
			t.Fatalf("waitFixNote: %v", err)
		}
		if filed || note != (fixNote{}) {
			t.Fatalf("waitFixNote = %+v, %v; want no note", note, filed)
		}
		want := "fix: no note within " + hold.String() + "; the fix goes on with the review findings"
		if lines := eventLines(t, e.led, id, "dispatch"); !hasLine(lines, want) {
			t.Fatalf("dispatch events = %q, want %q", lines, want)
		}
	})

	t.Run("recording the timeout fails", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)
		calls := 0
		step := reviewStep{id: id, note: func(kind, line string) error {
			calls++
			if calls == 2 {
				return errors.New("the ledger is closed")
			}
			return e.led.AddEvent(id, kind, line)
		}}

		_, _, err := e.deps.waitFixNote(context.Background(), step, hold)
		if err == nil || !strings.Contains(err.Error(), "the ledger is closed") {
			t.Fatalf("waitFixNote error = %v, want the recording failure", err)
		}
	})
}

// TestNoteForAfterVerdict: the note round reads a "fix: uses note" or a
// "note: <from> <path>" dispatch after the newest blocking verdict, and nothing
// at or before it.
func TestNoteForAfterVerdict(t *testing.T) {
	const path = "/tmp/design.note.md"

	t.Run("uses note right after the verdict", func(t *testing.T) {
		events := []ledger.Event{
			blockingVerdictEvent(1),
			{ID: 2, Kind: "dispatch", Line: "note: architect " + path},
			{ID: 3, Kind: "dispatch", Line: usesNotePrefix + path},
		}
		note, filed := noteFor(events)
		if !filed || note.path != path || note.from != "architect" {
			t.Fatalf("noteFor = %+v, %v; want the note %q from architect", note, filed, path)
		}
	})

	t.Run("non-dispatch event is ignored", func(t *testing.T) {
		events := []ledger.Event{
			blockingVerdictEvent(1),
			{ID: 2, Kind: "report", Line: usesNotePrefix + path},
		}
		if note, filed := noteFor(events); filed {
			t.Fatalf("noteFor = %+v, true; want a non-dispatch event ignored", note)
		}
	})

	t.Run("note line right after the verdict", func(t *testing.T) {
		events := []ledger.Event{
			blockingVerdictEvent(1),
			{ID: 2, Kind: "dispatch", Line: "note: architect " + path},
		}
		note, filed := noteFor(events)
		if !filed || note.path != path || note.from != "architect" {
			t.Fatalf("noteFor = %+v, %v; want the note %q from architect", note, filed, path)
		}
	})

	t.Run("note at or before the verdict is not used", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: "note: architect " + path},
			blockingVerdictEvent(2),
		}
		if note, filed := noteFor(events); filed {
			t.Fatalf("noteFor = %+v, true; want the note before the verdict ignored", note)
		}
	})

	t.Run("no verdict and no events", func(t *testing.T) {
		if note, filed := noteFor(nil); filed {
			t.Fatalf("noteFor(nil) = %+v, true; want no note", note)
		}
	})
}

// TestFixBasisAfterVerdict: the fix start's basis is read after the newest
// blocking verdict, and nothing at or before it.
func TestFixBasisAfterVerdict(t *testing.T) {
	const path = "/tmp/design.note.md"

	t.Run("uses no note right after the verdict", func(t *testing.T) {
		events := []ledger.Event{
			blockingVerdictEvent(1),
			{ID: 2, Kind: "dispatch", Line: usesNoNoteLine},
		}
		note, ok := fixBasis(events)
		if !ok || note != (fixNote{}) {
			t.Fatalf("fixBasis = %+v, %v; want the no-note basis", note, ok)
		}
	})

	t.Run("uses note right after the verdict", func(t *testing.T) {
		events := []ledger.Event{
			blockingVerdictEvent(1),
			{ID: 2, Kind: "dispatch", Line: "note: architect " + path},
			{ID: 3, Kind: "dispatch", Line: usesNotePrefix + path},
		}
		note, ok := fixBasis(events)
		if !ok || note.path != path || note.from != "architect" {
			t.Fatalf("fixBasis = %+v, %v; want the note %q from architect", note, ok, path)
		}
	})

	t.Run("basis at the verdict index is not read", func(t *testing.T) {
		events := []ledger.Event{blockingVerdictEvent(1)}
		if note, ok := fixBasis(events); ok {
			t.Fatalf("fixBasis = %+v, true; want no basis at the verdict index", note)
		}
	})

	t.Run("no verdict and no events", func(t *testing.T) {
		if note, ok := fixBasis(nil); ok {
			t.Fatalf("fixBasis(nil) = %+v, true; want no basis", note)
		}
	})
}

// TestNoteVerdictIndexFirstEvent: a blocking verdict at index 0 is the
// boundary, index 0, not -1.
func TestNoteVerdictIndexFirstEvent(t *testing.T) {
	events := []ledger.Event{
		blockingVerdictEvent(1),
		{ID: 2, Kind: "dispatch", Line: usesNoNoteLine},
	}
	if got := noteVerdictIndex(events); got != 0 {
		t.Fatalf("noteVerdictIndex = %d, want 0", got)
	}
}

// TestParseNoteLineFirstSpace: the path is the leftmost absolute .note.md
// suffix, so a from with spaces stays whole, and a line with no space is no
// match.
func TestParseNoteLineFirstSpace(t *testing.T) {
	const path = "/abs/x.note.md"

	from, got, ok := parseNoteLine(notePrefix + "the architect " + path)
	if !ok || from != "the architect" || got != path {
		t.Fatalf("parseNoteLine = %q, %q, %v; want the architect, %q, true", from, got, ok, path)
	}
	if from, got, ok := parseNoteLine(notePrefix + "architect " + path); !ok || from != "architect" || got != path {
		t.Fatalf("parseNoteLine = %q, %q, %v; want architect, %q, true", from, got, ok, path)
	}
	if from, got, ok := parseNoteLine(notePrefix + "x"); ok || from != "" || got != "" {
		t.Fatalf("parseNoteLine(note: x) = %q, %q, %v; want no match", from, got, ok)
	}
}

// TestNoteFromSeat: the seat of the newest note dispatch that names the path,
// including one at index 0; other kinds, other paths and no match give "".
func TestNoteFromSeat(t *testing.T) {
	const path = "/abs/x.note.md"
	const other = "/abs/other.note.md"

	t.Run("newest note event naming the path", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: "note: architect " + path},
			{ID: 2, Kind: "dispatch", Line: "note: code-writer " + path},
		}
		if got := noteFrom(events, path); got != "code-writer" {
			t.Fatalf("noteFrom = %q, want code-writer", got)
		}
	})

	t.Run("note event at index 0", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: "note: architect " + path},
		}
		if got := noteFrom(events, path); got != "architect" {
			t.Fatalf("noteFrom = %q, want architect", got)
		}
	})

	t.Run("non-dispatch event is ignored", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "report", Line: "note: architect " + path},
		}
		if got := noteFrom(events, path); got != "" {
			t.Fatalf("noteFrom = %q, want no seat", got)
		}
	})

	t.Run("note for another path is not used", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: "note: architect " + other},
		}
		if got := noteFrom(events, path); got != "" {
			t.Fatalf("noteFrom = %q, want no seat", got)
		}
	})

	t.Run("no match", func(t *testing.T) {
		if got := noteFrom(nil, path); got != "" {
			t.Fatalf("noteFrom = %q, want no seat", got)
		}
	})
}
