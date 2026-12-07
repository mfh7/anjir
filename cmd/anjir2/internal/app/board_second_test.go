package app

import (
	"bytes"
	"context"
	"testing"
)

// secondFake is adoptFake with one layout before the board split and another
// after it, so a run can open its board under the board of another repository.
type secondFake struct {
	adoptFake
	before, after string
}

func (f *secondFake) Run(ctx context.Context, args ...string) (string, error) {
	if hasPrefix(args, "pane", "layout") && f.split {
		return f.after, nil
	}
	if hasPrefix(args, "pane", "layout") {
		return f.before, nil
	}
	return f.adoptFake.Run(ctx, args...)
}

// TestEnsureBoardSecondBoard: when the top pane of the worker column is the
// board of another repository, a tall column gets this repository's board
// below it, in this repository's directory, remembered and taken as the top
// pane; a column too short for two boards of boardMinRows rows gets none and
// one line that says so.
func TestEnsureBoardSecondBoard(t *testing.T) {
	const tall = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":60}},{"pane_id":"w8:pW","rect":{"x":60,"y":0,"width":40,"height":60}}]}}}`
	const after = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":60}},{"pane_id":"w8:pW","rect":{"x":60,"y":0,"width":40,"height":30}},{"pane_id":"w8:pG","rect":{"x":60,"y":30,"width":40,"height":30}}]}}}`
	for _, tc := range []struct {
		name, before, pane, stderr string
	}{
		{"tall", tall, "w8:pG", ""},
		{"short", boardLayoutWithWorkerColumn, "", "anjir2: board pane: second board: the worker column has 30 rows and two boards need 46 (23 each, 5 for each other pane), so none opens under the board in pane w8:pW; make the tab taller and run again\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HERDR_PANE_ID", "w8:pA")
			repo, other := notifyRepo(t), notifyRepo(t)
			f := &secondFake{adoptFake: adoptFake{
				boardFake: boardFake{repo: repo},
				cwd:       map[string]string{"w8:pW": other, "w8:pG": repo},
				board:     map[string]bool{"w8:pW": true},
			}, before: tc.before, after: after}
			l := boardTestLedger(t)
			var stderr bytes.Buffer
			a := boardApp(f, &stderr, Opts{})
			c := a.herdrClient(repo)

			a.ensureBoard(context.Background(), c, l, repo, "/bin/anjir2")

			var splits [][]string
			for _, call := range f.calls {
				if hasPrefix(call, "pane", "split") {
					splits = append(splits, call)
				}
				if hasPrefix(call, "pane", "move") || (hasPrefix(call, "pane", "run") && call[2] != "w8:pG") {
					t.Fatalf("call %v, want no move and nothing run outside the new board", call)
				}
			}
			wantSplit := []string{"pane", "split", "--pane", "w8:pW", "--direction", "down", "--ratio", "0.5", "--cwd", repo, "--no-focus"}
			if (tc.pane != "" && (len(splits) != 1 || !equalArgs(splits[0], wantSplit))) || (tc.pane == "" && len(splits) != 0) {
				t.Fatalf("splits = %v, want %q split %v", splits, tc.pane, wantSplit)
			}
			if pane, _, _ := l.Setting(boardPaneKey); pane != tc.pane || (tc.pane != "" && c.TopPane != tc.pane) {
				t.Fatalf("board.pane = %q, TopPane = %q; want %q", pane, c.TopPane, tc.pane)
			}
			if stderr.String() != tc.stderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tc.stderr)
			}
		})
	}
}
