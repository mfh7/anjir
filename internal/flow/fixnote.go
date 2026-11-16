package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fixHoldMax is the longest a fix waits for an architect note.
const fixHoldMax = 10 * time.Minute

// fixHoldPrefix starts the dispatch line that marks a ticket for a fix hold.
const fixHoldPrefix = "fix-hold: "

// The event lines a note round writes and reads.
const (
	notePrefix     = "note: "
	usesNotePrefix = "fix: uses note "
	usesNoNoteLine = "fix: uses no note"
)

// fixNote is the note a fix round uses: the seat that filed it and the file's
// path. An empty path with filed set is "none".
type fixNote struct {
	from string
	path string
}

// architectNote sends the one line that tells the architect seat a fix waits.
func (d Deps) architectNote(ctx context.Context, s reviewStep) error {
	if d.ArchitectNotify == nil {
		return errors.New("no architect seat")
	}
	return d.ArchitectNotify(ctx, fmt.Sprintf("%s: blocking code review held for your note (at most 10m): anjir2 note %s <file> | anjir2 note %s --none; findings: anjir2 show %s", s.id, s.id, s.id, s.id))
}

// fixFindings returns the findings a fix round uses: the reviewer's findings,
// plus the reference to the architect note filed for this round when there is
// one. A marked ticket tells the architect seat once, then waits up to
// fixHoldMax for a note; an unmarked fix starts at once. The verification
// receives the same text.
func (d Deps) fixFindings(ctx context.Context, s reviewStep, findings string) (string, error) {
	events, err := d.Ledger.Events(s.id)
	if err != nil {
		return "", outside(fmt.Errorf("read the events for a note: %w", err))
	}
	note, filed := noteFor(events)
	if !filed {
		held := s.req.FixHold
		for _, event := range events {
			if event.Kind == "dispatch" && strings.HasPrefix(event.Line, fixHoldPrefix) {
				held = true
				break
			}
		}
		if held {
			if err := d.architectNote(ctx, s); err != nil {
				if e := s.note("dispatch", fmt.Sprintf("fix: no hold: the architect seat cannot be told (%v)", err)); e != nil {
					return "", e
				}
			} else {
				note, filed, err = d.waitFixNote(ctx, s, fixHoldMax)
				if err != nil {
					return "", err
				}
			}
		}
	}
	if !filed || note.path == "" {
		return findings, s.note("dispatch", usesNoNoteLine)
	}
	if _, err := os.ReadFile(note.path); err != nil {
		if e := s.note("dispatch", fmt.Sprintf("fix: warning: the note %s cannot be read: %v; the fix goes on with the review findings", note.path, err)); e != nil {
			return "", e
		}
		return findings, s.note("dispatch", usesNoNoteLine)
	}
	if err := s.note("dispatch", usesNotePrefix+note.path); err != nil {
		return "", err
	}
	return appendFixNote(findings, note), nil
}

// waitFixNote holds the fix up to hold for a note: one dispatch event records
// the hold, then it polls the events until a note is filed or the hold ends.
func (d Deps) waitFixNote(ctx context.Context, s reviewStep, hold time.Duration) (fixNote, bool, error) {
	line := fmt.Sprintf("fix: holding up to %s for an architect note (anjir2 note %s <file> or --none)", hold, s.id)
	if err := s.note("dispatch", line); err != nil {
		return fixNote{}, false, err
	}
	deadline := d.clock().Add(hold)
	for {
		// The events are read before the deadline check: a note and the end of
		// the hold in the same poll read the note.
		events, err := d.Ledger.Events(s.id)
		if err != nil {
			return fixNote{}, false, outside(fmt.Errorf("read the events while holding the fix: %w", err))
		}
		if note, filed := noteFor(events); filed {
			return note, true, nil
		}
		if !d.clock().Before(deadline) {
			break
		}
		if err := sleepCtx(ctx, d.pollInterval()); err != nil {
			return fixNote{}, false, outside(fmt.Errorf("hold the fix for an architect note: %w", err))
		}
	}
	if err := s.note("dispatch", fmt.Sprintf("fix: no note within %s; the fix goes on with the review findings", hold)); err != nil {
		return fixNote{}, false, err
	}
	return fixNote{}, false, nil
}

// noteFor returns the note a fix round uses, and whether a note was filed for
// the round: the newest "fix: uses note" event after the newest blocking
// verdict, else the newest "note: <from> <path>" event after it. "none" files
// a note with no path.
func noteFor(events []ledger.Event) (fixNote, bool) {
	start := noteVerdictIndex(events)
	for i := len(events) - 1; i > start; i-- {
		if events[i].Kind != "dispatch" {
			continue
		}
		if path, ok := strings.CutPrefix(events[i].Line, usesNotePrefix); ok {
			return fixNote{from: noteFrom(events, path), path: path}, true
		}
	}
	for i := len(events) - 1; i > start; i-- {
		if events[i].Kind != "dispatch" {
			continue
		}
		if from, path, ok := parseNoteLine(events[i].Line); ok {
			return fixNote{from: from, path: path}, true
		}
	}
	return fixNote{}, false
}

// fixBasis returns the note the fix start recorded and whether it recorded a
// basis: the newest "fix: uses note" or "fix: uses no note" after the boundary.
func fixBasis(events []ledger.Event) (fixNote, bool) {
	start := noteVerdictIndex(events)
	for i := len(events) - 1; i > start; i-- {
		if events[i].Kind != "dispatch" {
			continue
		}
		if events[i].Line == usesNoNoteLine {
			return fixNote{}, true
		}
		if path, ok := strings.CutPrefix(events[i].Line, usesNotePrefix); ok {
			return fixNote{from: noteFrom(events, path), path: path}, true
		}
	}
	return fixNote{}, false
}

// noteVerdictIndex is the index of the newest blocking verdict, -1 when there is none.
func noteVerdictIndex(events []ledger.Event) int {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "verdict" {
			continue
		}
		line := strings.TrimPrefix(events[i].Line, "verify: ")
		if v, ok := parseVerdict(line); ok && !v.ok {
			return i
		}
	}
	return -1
}

// parseNoteLine reads one "note: <from> <path>" line. The path is the
// leftmost absolute suffix that ends in .note.md, so a from with spaces and a
// path with spaces both stay whole. "none" says no note. ok is false for any
// other line.
func parseNoteLine(line string) (from, path string, ok bool) {
	rest, found := strings.CutPrefix(line, notePrefix)
	if !found {
		return "", "", false
	}
	if rest == "none" || strings.HasSuffix(rest, " none") {
		return "", "", true
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] != ' ' {
			continue
		}
		if p := rest[i+1:]; absolutePath(p) && strings.HasSuffix(p, ".note.md") {
			return strings.TrimRight(rest[:i], " "), p, true
		}
	}
	return "", "", false
}

// absolutePath reports whether p starts like an absolute filesystem path.
func absolutePath(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	return len(p) > 2 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// noteFrom is the seat that filed the note at path, "" when no note event
// names it.
func noteFrom(events []ledger.Event, path string) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "dispatch" {
			continue
		}
		if from, rest, ok := parseNoteLine(events[i].Line); ok && rest == path {
			return from
		}
	}
	return ""
}

// appendFixNote adds the note reference to the findings. The note's text is
// never inlined: the fix and the verification read the file.
func appendFixNote(findings string, note fixNote) string {
	return findings + "\n\n" + fixNoteBlock(note)
}

// fixNoteBlock is the one line that names a note to the fix and the
// verification.
func fixNoteBlock(note fixNote) string {
	if note.from == "" {
		return fmt.Sprintf("Architect note: read %s before you act; where it differs from the findings above, the note wins.", note.path)
	}
	return fmt.Sprintf("Architect note (%s): read %s before you act; where it differs from the findings above, the note wins.", note.from, note.path)
}
