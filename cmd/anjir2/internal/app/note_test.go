package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// noteTask creates a task in the repo's ledger and returns its id.
func noteTask(t *testing.T, repo string) (string, *ledger.Ledger) {
	t.Helper()
	l := openLedger(t, repo)
	id, err := l.NewTask("Fix x", "reviewed", "t/1-fix-x")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	return id, l
}

// noteEvents returns the dispatch lines of a task.
func noteEvents(t *testing.T, l *ledger.Ledger, id string) []string {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var lines []string
	for _, event := range events {
		if event.Kind == "dispatch" {
			lines = append(lines, event.Line)
		}
	}
	return lines
}

// inboxNotes returns the note files of a task's inbox, empty when the folder
// does not exist.
func inboxNotes(t *testing.T, repo, id string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2", "inbox", id))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the inbox: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestNoteWritesFileAndEvent: a note lands in the task's inbox and records one
// dispatch event naming its path and the seat.
func TestNoteWritesFileAndEvent(t *testing.T) {
	repo := initRepo(t)
	id, l := noteTask(t, repo)

	path, err := app.New(app.Opts{}).Note(repo, id, "", []byte("FIX DESIGN: parse the last byte\n"), false, false)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the note: %v", err)
	}
	if string(data) != "FIX DESIGN: parse the last byte\n" {
		t.Fatalf("note text = %q", data)
	}
	if !strings.Contains(path, filepath.FromSlash("/.anjir2/inbox/"+id+"/")) || !strings.HasSuffix(path, ".note.md") {
		t.Fatalf("note path = %q, want a .note.md file in the task's inbox", path)
	}
	want := "note: architect " + path
	if lines := noteEvents(t, l, id); len(lines) != 1 || lines[0] != want {
		t.Fatalf("dispatch events = %q, want [%q]", lines, want)
	}
}

// TestNoteHoldRecordsEvent: --hold records one fix-hold event and writes no
// file; it refuses a file or --none, and a done task is refused.
func TestNoteHoldRecordsEvent(t *testing.T) {
	repo := initRepo(t)
	id, l := noteTask(t, repo)
	a := app.New(app.Opts{})

	path, err := a.Note(repo, id, "architect", nil, false, true)
	if err != nil {
		t.Fatalf("Note hold: %v", err)
	}
	if path != "" {
		t.Fatalf("note path = %q, want none for a hold", path)
	}
	want := "fix-hold: architect"
	if lines := noteEvents(t, l, id); len(lines) != 1 || lines[0] != want {
		t.Fatalf("dispatch events = %q, want [%q]", lines, want)
	}
	if entries := inboxNotes(t, repo, id); len(entries) != 0 {
		t.Fatalf("inbox files = %q, want none", entries)
	}
	for _, c := range []struct {
		name string
		text []byte
		none bool
	}{
		{"text", []byte("a note"), false},
		{"none", nil, true},
	} {
		if _, err := a.Note(repo, id, "architect", c.text, c.none, true); err == nil || !strings.Contains(err.Error(), "note: --hold takes no file and no --none") {
			t.Fatalf("%s: Note error = %v, want the hold refusal", c.name, err)
		}
	}
	if lines := noteEvents(t, l, id); len(lines) != 1 {
		t.Fatalf("dispatch events = %q, want only the hold", lines)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if _, err := a.Note(repo, id, "architect", nil, false, true); err == nil || !strings.Contains(err.Error(), "the task is done; a note reaches only an open fix round") {
		t.Fatalf("done: Note error = %v, want the done refusal", err)
	}
}

// TestNoteRefusesOversizedAndClosed: an oversized note and a note for a done
// task are refused, and neither writes a file.
func TestNoteRefusesOversizedAndClosed(t *testing.T) {
	repo := initRepo(t)
	id, l := noteTask(t, repo)
	a := app.New(app.Opts{})

	big := strings.Repeat("x", app.NoteMaxBytes+1)
	if _, err := a.Note(repo, id, "architect", []byte(big), false, false); err == nil {
		t.Fatal("Note: want the oversized note refused")
	}
	if lines := noteEvents(t, l, id); len(lines) != 0 {
		t.Fatalf("dispatch events = %q, want none", lines)
	}
	if entries := inboxNotes(t, repo, id); len(entries) != 0 {
		t.Fatalf("inbox files = %q, want none", entries)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if _, err := a.Note(repo, id, "architect", []byte("a note"), false, false); err == nil || !strings.Contains(err.Error(), "the task is done; a note reaches only an open fix round") {
		t.Fatalf("Note error = %v, want the done refusal", err)
	}
	if lines := noteEvents(t, l, id); len(lines) != 0 {
		t.Fatalf("dispatch events = %q, want none", lines)
	}
}

// addDecisions records n answered decisions and returns their ids.
func addDecisions(t *testing.T, l *ledger.Ledger, n int) []int64 {
	t.Helper()
	ids := make([]int64, n)
	for i := range ids {
		d, err := l.AddDecision("Question?", "Answer.", "user", "")
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = d
	}
	return ids
}

// TestNoteDecisions: one call writes one review-decision event with the exact
// line; a repeated id is accepted and recorded once; the fifth id is accepted.
func TestNoteDecisions(t *testing.T) {
	repo := initRepo(t)
	id, l := noteTask(t, repo)
	a := app.New(app.Opts{})
	d := addDecisions(t, l, 5)
	for _, c := range []struct {
		from string
		ids  []int64
	}{{"", d[:2]}, {"user", []int64{d[2], d[2]}}, {"architect", d[3:5]}, {"architect", d[:1]}} {
		if err := a.NoteDecisions(repo, id, c.from, c.ids); err != nil {
			t.Fatalf("NoteDecisions(%s, %v): %v", c.from, c.ids, err)
		}
	}
	got, err := l.EventLines("review-decision", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"D-1,D-2 by architect", "D-3 by user", "D-4,D-5 by architect", "D-1 by architect"}
	if !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

// TestNoteDecisionsRefused: every refusal of NoteDecisions writes no event.
func TestNoteDecisionsRefused(t *testing.T) {
	a := app.New(app.Opts{})
	cases := []struct {
		name, task, status, want string
		ids                      []int64
		recorded                 bool
	}{
		{"empty task id", "  ", "", "task id is empty", []int64{1}, false},
		{"no id", "", "", "no decision id", nil, false},
		{"id below 1", "", "", "below 1", []int64{0}, false},
		{"unknown task", "T-99", "", "task not found", []int64{1}, false},
		{"task done", "", "done", "the task is done; no review follows", []int64{1}, false},
		{"task closed", "", "closed", "the task is closed; no review follows", []int64{1}, false},
		{"unknown decision", "", "", "no decision D-99", []int64{99}, false},
		{"open decision", "", "", "is still open", []int64{7}, false},
		{"six ids in one call", "", "", "limit is 5", []int64{1, 2, 3, 4, 5, 6}, false},
		{"sixth id after five recorded", "", "", "limit is 5", []int64{6}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := initRepo(t)
			id, l := noteTask(t, repo)
			addDecisions(t, l, 6)
			if _, err := l.AddOpenDecision("Open?", ""); err != nil {
				t.Fatal(err)
			}
			if c.status != "" {
				if err := l.SetStatus(id, c.status); err != nil {
					t.Fatal(err)
				}
			}
			wantEvents := 0
			if c.recorded {
				if err := a.NoteDecisions(repo, id, "", []int64{1, 2, 3, 4, 5}); err != nil {
					t.Fatal(err)
				}
				wantEvents = 1
			}
			task := id
			if c.task != "" {
				task = c.task
			}
			if err := a.NoteDecisions(repo, task, "", c.ids); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("NoteDecisions error = %v, want %q", err, c.want)
			}
			if lines, _ := l.EventLines("review-decision", ""); len(lines) != wantEvents {
				t.Fatalf("events = %q, want %d", lines, wantEvents)
			}
		})
	}
}
