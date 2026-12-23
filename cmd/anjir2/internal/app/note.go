package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// NoteMaxBytes is the most bytes a note may hold.
const NoteMaxBytes = 16 << 10

// maxReviewDecisions bounds the different decision ids one task's reviews read.
const maxReviewDecisions = 5

// noteFromMaxRunes bounds the seat name a note records.
const noteFromMaxRunes = 40

// Note files a note for a task's fix round: the text goes to a file in the
// task's inbox and one dispatch event records it. With none it records "no
// note" and writes no file. from defaults to architect and is cut at 40 runes.
// A task that is done or closed is refused: a note reaches only an open fix
// round. With hold it records the ticket's fix hold and writes no file. It
// returns the note file's path, empty for none and hold.
func (a *App) Note(repo, taskID, from string, text []byte, none, hold bool) (string, error) {
	if strings.TrimSpace(taskID) == "" {
		return "", errors.New("task id is empty")
	}
	if hold && (none || len(text) > 0) {
		return "", errors.New("note: --hold takes no file and no --none")
	}
	from = noteFrom(from)
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	task, err := l.Task(taskID)
	if err != nil {
		return "", err
	}
	if task.Status == "done" || task.Status == "closed" {
		return "", fmt.Errorf("the task is %s; a note reaches only an open fix round", task.Status)
	}
	if hold {
		return "", l.AddEvent(taskID, "dispatch", "fix-hold: "+from)
	}
	if none {
		return "", l.AddEvent(taskID, "dispatch", "note: "+from+" none")
	}
	if len(text) > NoteMaxBytes {
		return "", fmt.Errorf("the note exceeds %d bytes", NoteMaxBytes)
	}
	if strings.TrimSpace(string(text)) == "" {
		return "", errors.New("the note is empty")
	}
	dir, err := inboxDir(repo)
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, taskID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create the note folder: %w", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%d.note.md", time.Now().UnixNano()))
	if err := os.WriteFile(path, text, 0o644); err != nil {
		return "", fmt.Errorf("write the note: %w", err)
	}
	if err := l.AddEvent(taskID, "dispatch", "note: "+from+" "+path); err != nil {
		return "", err
	}
	return path, nil
}

// NoteDecisions records the decisions the task's next review and verification
// read: one review-decision event holds the ids of the call, each once. from
// defaults to architect; refusals write nothing.
func (a *App) NoteDecisions(repo, taskID, from string, ids []int64) error {
	if strings.TrimSpace(taskID) == "" {
		return errors.New("task id is empty")
	}
	if len(ids) == 0 {
		return errors.New("no decision id given")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	task, err := l.Task(taskID)
	if err != nil {
		return err
	}
	if task.Status == "done" || task.Status == "closed" {
		return fmt.Errorf("the task is %s; no review follows", task.Status)
	}
	events, err := l.Events(taskID)
	if err != nil {
		return err
	}
	recorded, err := ledger.ReviewDecisionIDs(events)
	if err != nil {
		return err
	}
	decisions, err := l.Decisions()
	if err != nil {
		return err
	}
	known := map[int64]ledger.Decision{}
	for _, d := range decisions {
		known[d.ID] = d
	}
	var unique []int64
	seen := map[int64]bool{}
	for _, id := range ids {
		if id < 1 {
			return fmt.Errorf("decision id %d is below 1", id)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		d, ok := known[id]
		if !ok {
			return fmt.Errorf("no decision D-%d", id)
		}
		if d.Open {
			return fmt.Errorf("D-%d is still open", id)
		}
		unique = append(unique, id)
	}
	all := len(recorded)
	for _, id := range unique {
		if !slices.Contains(recorded, id) {
			all++
		}
	}
	if all > maxReviewDecisions {
		return fmt.Errorf("the task would have %d different review decisions; the limit is %d", all, maxReviewDecisions)
	}
	return l.AddEvent(taskID, "review-decision", ledger.ReviewDecisionLine(unique, noteFrom(from)))
}

// noteFrom is the seat a note records: the given name cut at 40 runes, or
// architect when it is empty.
func noteFrom(from string) string {
	from = strings.TrimSpace(from)
	if from == "" {
		return "architect"
	}
	if utf8.RuneCountInString(from) > noteFromMaxRunes {
		from = string([]rune(from)[:noteFromMaxRunes])
	}
	return from
}
