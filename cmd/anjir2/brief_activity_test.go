package main

import (
	"path/filepath"
	"testing"
	"time"
)

// TestBriefCheckMarksActivity: brief check marks "brief check <file name>" for
// the board while it checks and ends the mark before it returns, with a finding
// too; a file it cannot read is refused before any mark.
func TestBriefCheckMarksActivity(t *testing.T) {
	var marks []string
	ended := 0
	old := markActivity
	t.Cleanup(func() { markActivity = old })
	markActivity = func(repo, text string, _ time.Time) func() {
		marks = append(marks, text)
		return func() { ended++ }
	}
	briefRepo(t)
	clean := writeBrief(t, cleanBriefText(t))
	finding := writeBrief(t, briefQuestions)
	for _, tc := range []struct {
		path string
		code int
	}{{clean, 0}, {finding, 1}, {filepath.Join(t.TempDir(), "missing.md"), 2}} {
		if code, _, _ := executeBoth(t, "brief", "check", tc.path); code != tc.code {
			t.Fatalf("brief check %s exit code = %d, want %d", tc.path, code, tc.code)
		}
	}
	want := "brief check " + filepath.Base(clean)
	if len(marks) != 2 || marks[0] != want || marks[1] != "brief check "+filepath.Base(finding) {
		t.Errorf("marks = %q, want %q and the finding brief's, none for the missing file", marks, want)
	}
	if ended != 2 {
		t.Errorf("ended %d marks, want 2", ended)
	}
}
