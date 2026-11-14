package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestBoardDetailIsShowText: the detail text of the board is exactly what
// App.Show writes for the task, the text anjir2 show T-n prints, and a task
// that does not exist is an error, not text.
func TestBoardDetailIsShowText(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "go test ./...", filepath.Join(t.TempDir(), "worktrees"))
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("add the board detail", "one-shot", "t/1-board-detail")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	var want bytes.Buffer
	if err := app.New(app.Opts{}).Show(repo, id, &want); err != nil {
		t.Fatalf("Show: %v", err)
	}
	got, err := boardDetail(repo)(id)
	if err != nil {
		t.Fatalf("board detail: %v", err)
	}
	if got != want.String() {
		t.Errorf("board detail differs from anjir2 show:\n got:\n%s\nwant:\n%s", got, want.String())
	}
	if !strings.Contains(got, "add the board detail") {
		t.Errorf("detail lacks the task title:\n%s", got)
	}

	if text, err := boardDetail(repo)("T-99"); err == nil || text != "" {
		t.Errorf("unknown task: text %q, error %v; want an error and no text", text, err)
	}
}
