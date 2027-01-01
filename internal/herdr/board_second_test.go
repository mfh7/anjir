package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// secondPane is a pane of the worker column (x 60, width 40).
type secondPane struct {
	id        string
	y, height int
	cwd       string
	board     bool
	info      string // a process-info reply in place of the usual one; "err" fails the call
}

// secondBoardRunner models the manager w8:pA (in /a) and the worker column. A
// split puts w8:pG under the target, in the --cwd directory unless ignoreCwd.
// A resize changes nothing, so any wanted move shows as a resize call.
type secondBoardRunner struct {
	panes       []secondPane
	ignoreCwd   bool
	anchorBoard bool // the manager pane's command line names a board
	calls       [][]string
}

func (f *secondBoardRunner) Run(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	p, known := f.pane(args)
	switch {
	case args[1] == "layout":
		out := `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":60}}`
		for _, p := range f.panes {
			out += fmt.Sprintf(`,{"pane_id":%q,"rect":{"x":60,"y":%d,"width":40,"height":%d}}`, p.id, p.y, p.height)
		}
		return out + `]}}}`, nil
	case args[1] == "split":
		cwd := p.cwd
		if n := len(args); !f.ignoreCwd && args[n-3] == "--cwd" {
			cwd = args[n-2]
		}
		f.panes = append(f.panes, secondPane{id: "w8:pG", y: p.y + p.height, height: p.height, cwd: cwd})
		return `{"result":{"pane":{"pane_id":"w8:pG"}}}`, nil
	case args[1] == "get" && known:
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"tab_id":"w8:t1","cwd":%q}}}`, p.id, p.cwd), nil
	case args[1] == "process-info" && p.info == "err":
		return "", errors.New("pane busy")
	case args[1] == "process-info" && p.info != "":
		return p.info, nil
	case args[1] == "process-info" && p.board:
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"/x/anjir2 board --repo /a"}]}}}`, nil
	case args[1] == "process-info":
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"zsh"}]}}}`, nil
	case args[1] == "resize":
		return `{"result":{"resize":{"changed":false}}}`, nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// pane returns the pane a call names: the split target, else the last word.
func (f *secondBoardRunner) pane(args []string) (secondPane, bool) {
	id := args[len(args)-1]
	if args[1] == "split" {
		id = args[3]
	}
	for _, p := range append([]secondPane{{id: "w8:pA", height: 60, cwd: "/a", board: f.anchorBoard}}, f.panes...) {
		if p.id == id {
			return p, true
		}
	}
	return secondPane{}, false
}

// verbCalls returns the calls of one verb.
func (f *secondBoardRunner) verbCalls(verb string) [][]string {
	var out [][]string
	for _, c := range f.calls {
		if c[1] == verb {
			out = append(out, c)
		}
	}
	return out
}

// secondBoardFixture returns the Owned client of /b, run from the manager pane
// w8:pA of /a, and its warnings; /a and /b resolve to two temporary directories.
func secondBoardFixture(t *testing.T, column ...secondPane) (*Owned, *secondBoardRunner, *[]string) {
	t.Helper()
	a, b := t.TempDir(), t.TempDir()
	f := &secondBoardRunner{panes: column}
	res := &resolverMap{mains: map[string]string{"/a": a, "/b": b}}
	var warnings []string
	c := New(f)
	c.form = runFormPOSIX
	o := NewOwned(c, "/b", res.resolve, func(msg string) { warnings = append(warnings, msg) })
	o.WorkerColumn = "w8:pA"
	return o, f, &warnings
}

var (
	boardOfA  = secondPane{id: "w8:pT", height: 30, cwd: "/a", board: true}
	workerOfA = secondPane{id: "w8:pW", y: 30, height: 30, cwd: "/a"}
	boardArgv = []string{"/bin/anjir2", "board", "--repo", "/b"}
)

// TestNewBoardPaneSecondBoardBelowAnotherRepoBoard: the top pane of the worker
// column is the board of another repository, so the board is split below it in
// this repository's directory, stays below it, and becomes the top pane with
// the floor. Nothing is typed into the other repository's board.
func TestNewBoardPaneSecondBoardBelowAnotherRepoBoard(t *testing.T) {
	o, f, warnings := secondBoardFixture(t, boardOfA, workerOfA)
	id, err := o.NewBoardPane(context.Background(), boardArgv, 23)
	if err != nil || id != "w8:pG" {
		t.Fatalf("NewBoardPane = %q, %v; want w8:pG and no error", id, err)
	}
	wantSplit := []string{"pane", "split", "--pane", "w8:pT", "--direction", "down", "--ratio", "0.5", "--cwd", "/b", "--no-focus"}
	if splits := f.verbCalls("split"); len(splits) != 1 || !equalArgs(splits[0], wantSplit) {
		t.Fatalf("splits = %v, want %v", splits, wantSplit)
	}
	if runs := f.verbCalls("run"); len(f.verbCalls("move")) != 0 || len(runs) != 1 || runs[0][2] != "w8:pG" || !strings.Contains(runs[0][3], "'/b'") {
		t.Fatalf("calls = %v, want no move and the board command of /b in w8:pG only", f.calls)
	}
	if o.TopPane != "w8:pG" || o.TopPaneMinRows != 23 || len(*warnings) != 0 {
		t.Fatalf("TopPane = %q/%d, warnings %q; want w8:pG/23 and none", o.TopPane, o.TopPaneMinRows, *warnings)
	}
}

// TestNewBoardPaneSecondBoardRefusals: each case splits nothing and returns
// its refusal: a top pane of another repository that runs no board, an anchor
// of another repository (empty column) even when it names a board, a column too
// short for two boards at the floor and five rows for the worker, and a board
// already under the other repository's board.
func TestNewBoardPaneSecondBoardRefusals(t *testing.T) {
	notBoard, short, third, failed, odd := boardOfA, workerOfA, workerOfA, workerOfA, workerOfA
	notBoard.board, short.height, third.board, failed.info, odd.info = false, 20, true, "err", `{"result":{}}`
	for _, tc := range []struct {
		name   string
		column []secondPane
		want   string
		warns  int
	}{
		{"other repo pane runs no board", []secondPane{notBoard, workerOfA}, "pane owner: pane w8:pT is in ", 1},
		{"other repo anchor", nil, "pane owner: pane w8:pA is in ", 1},
		{"short column", []secondPane{boardOfA, short}, "second board: the worker column has 50 rows and two boards need 51 (23 each, 5 for each other pane), so none opens under the board in pane w8:pT; make the tab taller and run again", 0},
		{"third board", []secondPane{boardOfA, third}, "second board: pane w8:pW under the board in pane w8:pT already runs a board, so no third board opens", 0},
		{"process-info fails", []secondPane{boardOfA, failed}, "second board: cannot tell whether pane w8:pW under the board in pane w8:pT runs a board, so none opens: pane busy", 0},
		{"process-info odd", []secondPane{boardOfA, odd}, "second board: cannot tell whether pane w8:pW under the board in pane w8:pT runs a board, so none opens: pane process-info w8:pW: no process_info", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, f, warnings := secondBoardFixture(t, tc.column...)
			f.anchorBoard = true // never admits the anchor
			id, err := o.NewBoardPane(context.Background(), boardArgv, 23)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) || id != "" {
				t.Fatalf("NewBoardPane = %q, %v; want %q", id, err, tc.want)
			}
			var other *OtherRepoError
			if errors.As(err, &other) != (tc.warns == 1) || len(*warnings) != tc.warns {
				t.Fatalf("err %T, warnings %q; want %d warning(s)", err, *warnings, tc.warns)
			}
			if splits := f.verbCalls("split"); len(splits) != 0 {
				t.Fatalf("splits = %v, want none", splits)
			}
		})
	}
}

// TestNewBoardPaneSecondBoardNewPaneStaysStrict: a new pane that is not in
// this repository (herdr ignored --cwd) fails the strict gate: it is closed and
// nothing is typed into it.
func TestNewBoardPaneSecondBoardNewPaneStaysStrict(t *testing.T) {
	o, f, _ := secondBoardFixture(t, boardOfA, workerOfA)
	f.ignoreCwd = true
	id, err := o.NewBoardPane(context.Background(), boardArgv, 23)
	var other *OtherRepoError
	if !errors.As(err, &other) || other.Pane != "w8:pG" || id != "" {
		t.Fatalf("NewBoardPane = %q, %v; want the owner refusal of the new pane", id, err)
	}
	if runs := f.verbCalls("run"); len(runs) != 0 || !hasCall(f.calls, "close", "w8:pG") {
		t.Fatalf("runs = %v, calls %v; want nothing typed and w8:pG closed", runs, f.calls)
	}
}

// TestRebalanceKeepsTwoBoardsAtTheFloor runs the real Rebalance with either
// board as TopPane: a column of only the two boards is shared equally; with a
// worker both boards keep 23 rows when the column has room (60 rows: [23 23
// 14]); 69 rows settle only at [23 23 23]. A resize call means "not settled".
func TestRebalanceKeepsTwoBoardsAtTheFloor(t *testing.T) {
	for _, tc := range []struct {
		name    string
		heights []int // board of A, board of B, then a worker
		resize  bool
	}{
		{"two boards equal", []int{20, 20}, false},
		{"two boards not equal", []int{23, 17}, true},
		{"floor kept", []int{23, 23, 14}, false},
		{"equal share instead", []int{20, 20, 20}, true},
		{"69 rows settled", []int{23, 23, 23}, false},
		{"69 rows under the floor", []int{22, 23, 24}, true},
	} {
		for _, top := range []string{"w8:pT", "w8:pG"} {
			t.Run(tc.name+"/"+top, func(t *testing.T) {
				var column []secondPane
				y := 0
				for i, h := range tc.heights {
					p := secondPane{id: []string{"w8:pT", "w8:pG", "w8:pW"}[i], y: y, height: h, board: i < 2}
					column, y = append(column, p), y+h
				}
				o, f, _ := secondBoardFixture(t, column...)
				o.TopPane, o.TopPaneMinRows = top, 23
				if err := o.Rebalance(context.Background(), "w8:pG"); err != nil {
					t.Fatalf("Rebalance: %v", err)
				}
				if got := len(f.verbCalls("resize")) > 0; got != tc.resize {
					t.Fatalf("resized = %v, want %v for %v", got, tc.resize, tc.heights)
				}
			})
		}
	}
}
