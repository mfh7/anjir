package herdr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const boardPaneGetReply = `{"result":{"pane":{"pane_id":"w8:pB"}}}`

// boardTabReply is the pane get reply for the topmost worker pane: it carries
// the tab id pane move needs.
const boardTabReply = `{"result":{"pane":{"pane_id":"w8:pW","tab_id":"w8:t1"}}}`

// assertVerbs checks the herdr subcommand of every call, in order.
func assertVerbs(t *testing.T, calls [][]string, want ...string) {
	t.Helper()
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %d calls", calls, len(want))
	}
	for i, c := range calls {
		if len(c) < 2 || c[1] != want[i] {
			t.Fatalf("call %d = %v, want %q", i, c, want[i])
		}
	}
}

func TestNewBoardPaneWithEmptyColumn(t *testing.T) {
	c, f := newFake(t,
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}}]}}}`},
		reply{out: splitReply},
		reply{out: ""}, // rename
		reply{out: ""},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}}]}}}`},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":15}},{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}}]}}}`},
	)
	c.WorkerColumn = "w8:pA"
	id, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board", "--repo", "/r"}, 20)
	if err != nil {
		t.Fatalf("NewBoardPane: %v", err)
	}
	if id != "w8:pG" {
		t.Fatalf("board pane = %q, want w8:pG", id)
	}
	wantSplit := []string{"pane", "split", "--pane", "w8:pA", "--direction", "right", "--ratio", "0.5", "--no-focus"}
	if len(f.calls) < 3 || !equalArgs(f.calls[1], wantSplit) {
		t.Fatalf("calls = %v, want split %v", f.calls, wantSplit)
	}
	if !equalArgs(f.calls[2], []string{"pane", "rename", "w8:pG", "board"}) {
		t.Fatalf("third call = %v, want the board pane labeled board", f.calls[2])
	}
	if len(f.calls[3]) != 4 || f.calls[3][0] != "pane" || f.calls[3][1] != "run" || f.calls[3][2] != "w8:pG" {
		t.Fatalf("fourth call = %v, want pane run in the board pane", f.calls[3])
	}
	for _, want := range []string{"'board'", "'--repo'", "'/r'"} {
		if !strings.Contains(f.calls[3][3], want) {
			t.Errorf("board command lacks %s: %s", want, f.calls[3][3])
		}
	}
	if c.TopPane != "w8:pG" || c.TopPaneMinRows != 20 {
		t.Errorf("TopPane = %q/%d, want w8:pG/20", c.TopPane, c.TopPaneMinRows)
	}
	// The whole sequence: read the layout, split the anchor right, label and
	// run the board, then read the layout for the rebalance and the manager
	// width. No resized cap follows.
	assertVerbs(t, f.calls, "layout", "split", "rename", "run", "layout", "layout")
}

func TestNewBoardPaneSplitsTopWorkerDown(t *testing.T) {
	c, f := newFake(t,
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}},{"pane_id":"w8:pW","rect":{"x":60,"y":0,"width":40,"height":30}},{"pane_id":"w8:pX","rect":{"x":60,"y":15,"width":40,"height":15}}]}}}`},
		reply{out: splitReply},
		reply{out: ""}, // rename
		reply{out: ""},
		reply{out: boardTabReply},
		reply{out: ""},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}},{"pane_id":"w8:pW","rect":{"x":60,"y":15,"width":40,"height":15}}]}}}`},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}},{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}}]}}}`},
	)
	c.WorkerColumn = "w8:pA"
	if _, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 15); err != nil {
		t.Fatalf("NewBoardPane: %v", err)
	}
	wantSplit := []string{"pane", "split", "--pane", "w8:pW", "--direction", "down", "--ratio", "0.5", "--no-focus"}
	if len(f.calls) < 2 || !equalArgs(f.calls[1], wantSplit) {
		t.Fatalf("calls = %v, want split %v", f.calls, wantSplit)
	}
	// The board is split below the topmost worker pane, then that pane moves
	// below the board so the board ends up on top. The move needs the tab id
	// read from pane get.
	wantMove := []string{"pane", "move", "w8:pW", "--tab", "w8:t1", "--split", "down", "--target-pane", "w8:pG", "--no-focus"}
	if len(f.calls) < 6 || !equalArgs(f.calls[5], wantMove) {
		t.Fatalf("calls = %v, want move %v", f.calls, wantMove)
	}
	wantGet := []string{"pane", "get", "w8:pW"}
	if !equalArgs(f.calls[4], wantGet) {
		t.Fatalf("call before the move = %v, want %v", f.calls[4], wantGet)
	}
	// The rebalance asks whether w8:pW, under the board, runs a board.
	assertVerbs(t, f.calls, "layout", "split", "rename", "run", "get", "move", "layout", "process-info", "layout")
}

// TestNewBoardPaneUnreadableTabID checks that a pane get that fails or carries
// no tab_id stops the move with a clear error, while the board pane id is still
// returned so the caller can remember it.
func TestNewBoardPaneUnreadableTabID(t *testing.T) {
	for _, tc := range []struct {
		name string
		get  reply
	}{
		{"pane get fails", reply{err: errors.New("pane not found")}},
		{"no tab id", reply{out: `{"result":{"pane":{"pane_id":"w8:pW"}}}`}},
		{"unparsable reply", reply{out: "junk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFake(t,
				reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}},{"pane_id":"w8:pW","rect":{"x":60,"y":0,"width":40,"height":30}}]}}}`},
				reply{out: splitReply},
				reply{out: ""}, // rename
				reply{out: ""},
				tc.get,
			)
			c.WorkerColumn = "w8:pA"
			id, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20)
			if err == nil || !strings.Contains(err.Error(), "board pane move") || !strings.Contains(err.Error(), "pane get") {
				t.Fatalf("err = %v, want a board pane move error naming pane get", err)
			}
			if id != "w8:pG" {
				t.Fatalf("board pane = %q, want w8:pG returned with the error", id)
			}
			for _, call := range f.calls {
				if len(call) > 1 && call[0] == "pane" && call[1] == "move" {
					t.Fatalf("a move ran without a tab id: %v", call)
				}
			}
		})
	}
}

// TestFakeRunnerRejectsMoveWithoutTab pins the fake to herdr's pane move usage:
// a move without --tab fails with herdr's usage error, so a move that would
// fail live cannot pass the tests.
func TestFakeRunnerRejectsMoveWithoutTab(t *testing.T) {
	c, _ := newFake(t, reply{out: ""})
	_, err := c.r.Run(context.Background(), "pane", "move", "w8:pW", "--target-pane", "w8:pG", "--split", "down")
	if err == nil || !strings.Contains(err.Error(), "--tab") {
		t.Fatalf("move without --tab error = %v, want herdr's usage error", err)
	}
}

// TestFakeRunnerRejectsMoveWithBadSplit pins the fake to herdr's move split
// directions.
func TestFakeRunnerRejectsMoveWithBadSplit(t *testing.T) {
	c, _ := newFake(t, reply{out: ""})
	_, err := c.r.Run(context.Background(), "pane", "move", "w8:pW", "--tab", "w8:t1", "--split", "up", "--target-pane", "w8:pG")
	if err == nil || !strings.Contains(err.Error(), "--split") {
		t.Fatalf("move with split up error = %v, want herdr's usage error", err)
	}
}

// TestFakeRunnerRejectsUpSplit pins the fake to herdr's split directions: a
// split with "up" fails with herdr's own error text, so a wrong direction in
// the client cannot pass the tests.
func TestFakeRunnerRejectsUpSplit(t *testing.T) {
	c, _ := newFake(t, reply{out: splitReply})
	_, err := c.r.Run(context.Background(), "pane", "split", "--pane", "w8:pW", "--direction", "up", "--ratio", "0.5", "--no-focus")
	if err == nil || !strings.Contains(err.Error(), "invalid split direction: up") {
		t.Fatalf("split up error = %v, want invalid split direction: up", err)
	}
}

func TestBoardPaneOpen(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replies []reply
		want    bool
	}{
		{
			name: "running the board",
			replies: []reply{
				{out: boardPaneGetReply},
				{out: `{"result":{"process_info":{"foreground_processes":[{"cmdline":"/x/anjir2 board --repo /r"}]}}}`},
			},
			want: true,
		},
		{
			name: "argv without cmdline",
			replies: []reply{
				{out: boardPaneGetReply},
				{out: `{"result":{"process_info":{"foreground_processes":[{"argv":["/x/anjir2","board","--repo","/r"]}]}}}`},
			},
			want: true,
		},
		{
			name: "another process",
			replies: []reply{
				{out: boardPaneGetReply},
				{out: `{"result":{"process_info":{"foreground_processes":[{"cmdline":"vim /r"}]}}}`},
			},
			want: false,
		},
		{
			name:    "pane missing",
			replies: []reply{{err: errors.New("pane not found")}},
			want:    false,
		},
		{
			name: "no foreground process",
			replies: []reply{
				{out: boardPaneGetReply},
				{out: `{"result":{"process_info":{"foreground_processes":[]}}}`},
			},
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newFake(t, tc.replies...)
			if got := c.BoardPaneOpen(context.Background(), "w8:pB"); got != tc.want {
				t.Fatalf("BoardPaneOpen = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNotifyPromptsThePane(t *testing.T) {
	c, f := newFake(t, reply{out: ""})
	if err := c.Notify(context.Background(), "w8:pA", "anjir2: T-1 done"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	want := []string{"agent", "prompt", "w8:pA", "anjir2: T-1 done"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

// TestNewBoardPaneRenameFailureKeepsBoard checks that a failed label does not
// stop the board: its command still runs, it becomes the top pane, and the
// rename error comes back with the pane id so the caller reports it once.
func TestNewBoardPaneRenameFailureKeepsBoard(t *testing.T) {
	renameErr := errors.New("pane not found")
	c, f := newFake(t,
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}}]}}}`},
		reply{out: splitReply},
		reply{err: renameErr},
		reply{out: ""},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}}]}}}`},
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":15}},{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":15}}]}}}`},
	)
	c.WorkerColumn = "w8:pA"
	id, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20)
	if err == nil || !errors.Is(err, renameErr) || !strings.Contains(err.Error(), "board pane label") {
		t.Fatalf("err = %v, want the rename error wrapped as board pane label", err)
	}
	if id != "w8:pG" {
		t.Fatalf("board pane = %q, want w8:pG returned with the error", id)
	}
	if c.TopPane != "w8:pG" || c.TopPaneMinRows != 20 {
		t.Errorf("TopPane = %q/%d, want w8:pG/20", c.TopPane, c.TopPaneMinRows)
	}
	ran := false
	for _, call := range f.calls {
		if len(call) > 2 && call[0] == "pane" && call[1] == "run" && call[2] == "w8:pG" {
			ran = true
		}
	}
	if !ran {
		t.Fatalf("the board command did not run after the failed label: %v", f.calls)
	}
	assertVerbs(t, f.calls, "layout", "split", "rename", "run", "layout", "layout")
}

// errBoardGate is the refusal a gate test returns.
var errBoardGate = errors.New("gate refused the pane")

// gateSecondRefuses returns a gate that passes the first call (the split
// target) and refuses every later one (the new pane), and counts its calls.
func gateSecondRefuses(calls *int) func(context.Context, string) error {
	return func(context.Context, string) error {
		*calls++
		if *calls == 1 {
			return nil
		}
		return errBoardGate
	}
}

// fromGate is gate as the split-from gate: it keeps the split's directory.
func fromGate(gate func(context.Context, string) error) func(context.Context, string, bool) (string, error) {
	return func(ctx context.Context, pane string, _ bool) (string, error) {
		return "", gate(ctx, pane)
	}
}

// boardLayoutOneWorker is the layout reply of a column with one worker pane.
const boardLayoutOneWorker = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}}]}}}`

// hasCall reports whether one of the calls has the given herdr verb and pane.
func hasCall(calls [][]string, verb, pane string) bool {
	for _, c := range calls {
		if len(c) >= 3 && c[1] == verb && c[2] == pane {
			return true
		}
	}
	return false
}

// TestNewBoardPaneClosesTheNewPaneWhenItsGateRefuses: the second gate refuses
// the new pane, so the pane is closed, the id returned is empty and the error
// is the gate's, and the board command is never typed into it.
func TestNewBoardPaneClosesTheNewPaneWhenItsGateRefuses(t *testing.T) {
	c, f := newFake(t,
		reply{out: boardLayoutOneWorker},
		reply{out: splitReply},
		reply{out: ""},                      // rename
		reply{err: errors.New("no layout")}, // ClosePane reads the layout first
		reply{out: ""},                      // pane close
	)
	c.WorkerColumn = "w8:pA"
	calls := 0
	gate := gateSecondRefuses(&calls)
	id, err := c.newBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20, fromGate(gate), gate)
	if !errors.Is(err, errBoardGate) {
		t.Fatalf("err = %v, want the gate's error", err)
	}
	if strings.Contains(err.Error(), "closing the new pane") {
		t.Fatalf("err = %v, want no close error when the close worked", err)
	}
	if id != "" {
		t.Fatalf("board pane = %q, want an empty id for a closed pane", id)
	}
	if !hasCall(f.calls, "close", "w8:pG") {
		t.Fatalf("the refused new pane was not closed: %v", f.calls)
	}
	for _, call := range f.calls {
		if len(call) > 2 && call[1] == "run" {
			t.Fatalf("the board command was typed after the refusal: %v", call)
		}
	}
}

// TestNewBoardPaneAddsACloseFailureToTheGateError: a failing close is named in
// the error next to the gate's error.
func TestNewBoardPaneAddsACloseFailureToTheGateError(t *testing.T) {
	closeErr := errors.New("pane busy")
	c, _ := newFake(t,
		reply{out: boardLayoutOneWorker},
		reply{out: splitReply},
		reply{out: ""},
		reply{err: errors.New("no layout")},
		reply{err: closeErr},
	)
	c.WorkerColumn = "w8:pA"
	calls := 0
	gate := gateSecondRefuses(&calls)
	id, err := c.newBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20, fromGate(gate), gate)
	if !errors.Is(err, errBoardGate) {
		t.Fatalf("err = %v, want the gate's error", err)
	}
	if !strings.Contains(err.Error(), "; closing the new pane: ") || !strings.Contains(err.Error(), closeErr.Error()) {
		t.Fatalf("err = %q, want the close failure added", err)
	}
	if id != "" {
		t.Fatalf("board pane = %q, want an empty id", id)
	}
}

// TestNewBoardPaneFirstGateRefusalClosesNothing: the split target refuses, so
// nothing is split and nothing is closed.
func TestNewBoardPaneFirstGateRefusalClosesNothing(t *testing.T) {
	c, f := newFake(t, reply{out: boardLayoutOneWorker})
	c.WorkerColumn = "w8:pA"
	calls := 0
	refuseFirst := func(context.Context, string) error {
		calls++
		return errBoardGate
	}
	id, err := c.newBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20, fromGate(refuseFirst), refuseFirst)
	if !errors.Is(err, errBoardGate) || id != "" {
		t.Fatalf("id = %q, err = %v, want the gate error and no id", id, err)
	}
	for _, call := range f.calls {
		if len(call) > 1 && (call[1] == "split" || call[1] == "close") {
			t.Fatalf("a refused first gate split or closed: %v", call)
		}
	}
}

// TestNewBoardPaneTakesMinRows: the new board pane becomes the client's top
// pane with minRows as its floor. The final layout already settles the column
// at that floor (23, 19, 18 of 60 rows), so any resize call means the floor was
// not used and the column was equalized instead.
func TestNewBoardPaneTakesMinRows(t *testing.T) {
	c, f := newFake(t,
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":60}}]}}}`},
		reply{out: splitReply},
		reply{out: ""}, // rename
		reply{out: ""}, // run
		reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":23}},{"pane_id":"w8:pW","rect":{"x":60,"y":23,"width":40,"height":19}},{"pane_id":"w8:pX","rect":{"x":60,"y":42,"width":40,"height":18}}]}}}`},
	)
	c.WorkerColumn = "w8:pA"
	if _, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 23); err != nil {
		t.Fatalf("NewBoardPane: %v", err)
	}
	if c.TopPane != "w8:pG" || c.TopPaneMinRows != 23 {
		t.Errorf("TopPane = %q/%d, want w8:pG/23", c.TopPane, c.TopPaneMinRows)
	}
	// The rebalance asks once whether the pane under the board runs a board
	// (it does not), settles on this layout, and the manager width needs no
	// correction: two layout reads, no resize.
	assertVerbs(t, f.calls, "layout", "split", "rename", "run", "layout", "process-info", "layout")
}
