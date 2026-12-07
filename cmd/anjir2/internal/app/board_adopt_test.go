package app

import (
	"bytes"
	"context"
	"fmt"
	"testing"
)

// adoptFake is boardFake with a pane list and a cwd per pane: the manager
// w8:pA and the other panes of its workspace. A pane in board runs the board
// command; pane get reports the pane's own cwd.
type adoptFake struct {
	boardFake
	cwd   map[string]string
	board map[string]bool
}

func (f *adoptFake) Run(ctx context.Context, args ...string) (string, error) {
	switch {
	case hasPrefix(args, "pane", "list"):
		f.calls = append(f.calls, append([]string(nil), args...))
		out := `{"result":{"panes":[{"pane_id":"w8:pA","workspace_id":"w8"}`
		for pane := range f.cwd {
			out += fmt.Sprintf(`,{"pane_id":%q,"workspace_id":"w8"}`, pane)
		}
		return out + `]}}`, nil
	case hasPrefix(args, "pane", "get") && f.cwd[args[2]] != "":
		f.calls = append(f.calls, append([]string(nil), args...))
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"tab_id":"w8:t1","cwd":%q}}}`, args[2], f.cwd[args[2]]), nil
	case hasPrefix(args, "pane", "process-info") && f.cwd[args[3]] != "":
		f.calls = append(f.calls, append([]string(nil), args...))
		if f.board[args[3]] {
			return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"anjir2 board"}]}}}`, nil
		}
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"zsh"}]}}}`, nil
	}
	return f.boardFake.Run(ctx, args...)
}

func TestEnsureBoardAdoptsAHandStartedBoard(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	repo, other := notifyRepo(t), notifyRepo(t)
	f := &adoptFake{
		boardFake: boardFake{repo: repo},
		cwd:       map[string]string{"w8:pO": other, "w8:pH": repo},
		board:     map[string]bool{"w8:pO": true, "w8:pH": true},
	}
	l := boardTestLedger(t)
	var stderr bytes.Buffer
	a := boardApp(f, &stderr, Opts{})
	c := a.herdrClient(repo)

	a.ensureBoard(context.Background(), c, l, repo, "/bin/anjir2")

	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0 when a board of this repo runs; calls = %v", f.splitCalls(), f.calls)
	}
	if pane, ok, err := l.Setting(boardPaneKey); err != nil || !ok || pane != "w8:pH" {
		t.Fatalf("board.pane = %q, %v, %v; want w8:pH, the hand-started board of this repo", pane, ok, err)
	}
	if c.TopPane != "w8:pH" || c.TopPaneMinRows != boardMinRows {
		t.Fatalf("TopPane = %q/%d, want w8:pH/%d", c.TopPane, c.TopPaneMinRows, boardMinRows)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want nothing", stderr.String())
	}
}

func TestEnsureBoardNamesTheOtherRepo(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	repo, other := notifyRepo(t), notifyRepo(t)
	f := &adoptFake{
		boardFake: boardFake{repo: repo, paneExists: true, layout: boardLayoutWithWorkerColumn},
		cwd:       map[string]string{"w8:pW": other},
		// w8:pW runs no board: a board of another repo is split under instead
		// (board_second_test.go).
		board: map[string]bool{},
	}
	l := boardTestLedger(t)
	var stderr bytes.Buffer
	a := boardApp(f, &stderr, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0 next to another repo's pane; calls = %v", f.splitCalls(), f.calls)
	}
	if pane, ok, _ := l.Setting(boardPaneKey); ok {
		t.Fatalf("board.pane = %q stored, want nothing", pane)
	}
	want := "anjir2: board: pane w8:pW belongs to " + resolved(t, other) + ", so no board opens for " + resolved(t, repo) +
		"; start anjir2 board in a pane of this workspace whose directory is in " + resolved(t, repo) + " and the next run adopts it\n"
	if !bytes.HasSuffix(stderr.Bytes(), []byte(want)) {
		t.Fatalf("stderr = %q, want it to end with %q", stderr.String(), want)
	}
}

// resolved is dir as mainWorktree reports it, the form the owner check names.
func resolved(t *testing.T, dir string) string {
	t.Helper()
	main, err := mainWorktree(dir)
	if err != nil {
		t.Fatalf("main worktree of %s: %v", dir, err)
	}
	return main
}
