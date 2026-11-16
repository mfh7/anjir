package app_test

import (
	"os"
	"path/filepath"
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
	if !strings.Contains(path, "/.anjir2/inbox/"+id+"/") || !strings.HasSuffix(path, ".note.md") {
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
