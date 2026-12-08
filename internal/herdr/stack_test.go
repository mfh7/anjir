package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// stackRunner is the fake herdr of the stack tests: the layout and split
// simulation of rebalanceRunner, plus pane get answers that carry a tab id and
// canned pane move replies. Every call is recorded in order. No test in this
// file runs a real herdr.
type stackRunner struct {
	*rebalanceRunner
	tabs      map[string]string // pane id -> tab id
	moveReply []string          // canned pane move replies, in order; the last repeats
	blockMove bool              // a pane move waits for its context
	calls     [][]string
}

func (r *stackRunner) Run(ctx context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	switch {
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		tab, ok := r.tabs[args[2]]
		if !ok {
			return "", errors.New("herdr: pane_not_found")
		}
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","tab_id":"` + tab + `"}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "layout":
		return r.layoutOfPanes(), nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "move":
		if r.blockMove {
			<-ctx.Done()
			return "", ctx.Err()
		}
		if len(r.moveReply) == 0 {
			return "", errors.New("fake runner has no move reply")
		}
		out := r.moveReply[0]
		if len(r.moveReply) > 1 {
			r.moveReply = r.moveReply[1:]
		}
		return out, nil
	}
	return r.rebalanceRunner.Run(ctx, args...)
}

// layoutOfPanes renders the simulated panes as a pane layout reply.
func (r *stackRunner) layoutOfPanes() string {
	panes := make([]map[string]any, len(r.panes))
	for i, p := range r.panes {
		panes[i] = map[string]any{
			"pane_id": p.id,
			"rect":    map[string]int{"x": p.x, "y": p.y, "width": p.width, "height": p.height},
		}
	}
	out, _ := json.Marshal(map[string]any{"result": map[string]any{"layout": map[string]any{"panes": panes}}})
	return string(out)
}

// moveCalls returns the pane move calls, in order.
func (r *stackRunner) moveCalls() [][]string {
	var moves [][]string
	for _, c := range r.calls {
		if len(c) >= 2 && c[0] == "pane" && c[1] == "move" {
			moves = append(moves, c)
		}
	}
	return moves
}

// movedPanes returns the panes the pane move calls named.
func (r *stackRunner) movedPanes() []string {
	var panes []string
	for _, c := range r.moveCalls() {
		if len(c) >= 3 {
			panes = append(panes, c[2])
		}
	}
	return panes
}

// movedReply is a pane move reply that says the pane moved and names the id it
// has now.
func movedReply(pane, tab string) string {
	return `{"result":{"move_result":{"changed":true,"pane":{"pane_id":"` + pane + `","tab_id":"` + tab + `"}}}}`
}

// unmovedReply is a pane move reply that says herdr moved nothing, with the
// reason it gave.
func unmovedReply(reason string) string {
	return `{"result":{"move_result":{"changed":false,"reason":"` + reason + `"}}}`
}

// wantMove fails the test unless got is exactly the given pane move call.
func wantMove(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !equalArgs(got, want) {
		t.Fatalf("move = %v, want %v", got, want)
	}
}

// TestStackBelowMovesUnderManager pins the two-step move of a pane that sits
// beside the manager in its own tab: out to a new tab, then back into the
// manager's tab with a down split on the manager.
func TestStackBelowMovesUnderManager(t *testing.T) {
	f := &stackRunner{
		rebalanceRunner: &rebalanceRunner{},
		tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t1"},
		moveReply: []string{
			movedReply("arch", "w4:t2"),
			movedReply("arch", "w4:t1"),
		},
	}
	f.panes = []simPane{
		{id: "manager", x: 0, y: 0, width: 66, height: 41},
		{id: "arch", x: 66, y: 0, width: 66, height: 41},
	}
	id, err := New(f).StackBelow(context.Background(), "manager", "arch")
	if err != nil {
		t.Fatalf("StackBelow: %v", err)
	}
	if id != "arch" {
		t.Fatalf("pane id = %q, want arch", id)
	}
	moves := f.moveCalls()
	if len(moves) != 2 {
		t.Fatalf("pane move calls = %v, want exactly 2", moves)
	}
	wantMove(t, moves[0], "pane", "move", "arch", "--new-tab", "--no-focus")
	wantMove(t, moves[1], "pane", "move", "arch", "--tab", "w4:t1", "--split", "down",
		"--target-pane", "manager", "--ratio", "0.5", "--no-focus")
}

// TestStackBelowAlreadyStackedNoMove pins the idempotent case: a pane already
// under the manager in the manager's row is not moved, and the pane that is the
// manager itself is refused before any herdr call.
func TestStackBelowAlreadyStackedNoMove(t *testing.T) {
	t.Run("already stacked", func(t *testing.T) {
		f := &stackRunner{
			rebalanceRunner: &rebalanceRunner{},
			tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t1"},
		}
		f.panes = []simPane{
			{id: "manager", x: 0, y: 0, width: 66, height: 20},
			{id: "arch", x: 0, y: 20, width: 66, height: 21},
		}
		id, err := New(f).StackBelow(context.Background(), "manager", "arch")
		if err != nil {
			t.Fatalf("StackBelow: %v", err)
		}
		if id != "arch" {
			t.Fatalf("pane id = %q, want arch", id)
		}
		if moves := f.moveCalls(); len(moves) != 0 {
			t.Fatalf("pane move calls = %v, want none", moves)
		}
	})

	t.Run("manager pane is the architect pane", func(t *testing.T) {
		f := &stackRunner{rebalanceRunner: &rebalanceRunner{}, tabs: map[string]string{"manager": "w4:t1"}}
		_, err := New(f).StackBelow(context.Background(), "manager", "manager")
		if err == nil || !strings.Contains(err.Error(), "is the manager pane") {
			t.Fatalf("err = %v, want the manager-pane error", err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("herdr calls = %v, want none", f.calls)
		}
	})
}

// TestStackBelowOtherTabMovesOnce pins the one-step move of a pane in another
// tab: no new tab is opened on the way.
func TestStackBelowOtherTabMovesOnce(t *testing.T) {
	f := &stackRunner{
		rebalanceRunner: &rebalanceRunner{},
		tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t2"},
		moveReply:       []string{movedReply("arch", "w4:t1")},
	}
	f.panes = []simPane{{id: "manager", x: 0, y: 0, width: 132, height: 41}}
	id, err := New(f).StackBelow(context.Background(), "manager", "arch")
	if err != nil {
		t.Fatalf("StackBelow: %v", err)
	}
	if id != "arch" {
		t.Fatalf("pane id = %q, want arch", id)
	}
	moves := f.moveCalls()
	if len(moves) != 1 {
		t.Fatalf("pane move calls = %v, want exactly 1", moves)
	}
	wantMove(t, moves[0], "pane", "move", "arch", "--tab", "w4:t1", "--split", "down",
		"--target-pane", "manager", "--ratio", "0.5", "--no-focus")
}

// TestStackBelowUnchangedIsFailure pins that a step herdr did not make stops
// the stack: no second step, and the reason is named.
func TestStackBelowUnchangedIsFailure(t *testing.T) {
	f := &stackRunner{
		rebalanceRunner: &rebalanceRunner{},
		tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t1"},
		moveReply:       []string{unmovedReply("same_tab"), movedReply("arch", "w4:t1")},
	}
	f.panes = []simPane{
		{id: "manager", x: 0, y: 0, width: 66, height: 41},
		{id: "arch", x: 66, y: 0, width: 66, height: 41},
	}
	_, err := New(f).StackBelow(context.Background(), "manager", "arch")
	if err == nil || !strings.Contains(err.Error(), "same_tab") {
		t.Fatalf("err = %v, want herdr's reason named", err)
	}
	if moves := f.moveCalls(); len(moves) != 1 {
		t.Fatalf("pane move calls = %v, want only the failed first step", moves)
	}
}

// columnStackRunner is the fake of the column tests: the manager pane with no
// worker column, an architect in another tab, and canned move replies.
func columnStackRunner() *stackRunner {
	f := &stackRunner{
		rebalanceRunner: &rebalanceRunner{},
		tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t2"},
		moveReply:       []string{movedReply("arch", "w4:t1")},
	}
	f.panes = []simPane{{id: "manager", x: 0, y: 0, width: 95, height: 57}}
	return f
}

// TestColumnOpenRestacks pins the stack after the split that opens the worker
// column, for both callers, and its skip cases: a column that was already open,
// a check that refuses the moved pane or the anchor (such as a manager pane
// another repository shares), and no check at all leave the pane alone. A move that
// returns a new id is kept on the client and told to StackMoved once.
func TestColumnOpenRestacks(t *testing.T) {
	t.Run("new pane", func(t *testing.T) {
		f := columnStackRunner()
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(context.Context, string) error { return nil }
		if _, err := c.NewPane(context.Background(), "/tmp/w1"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		moves := f.moveCalls()
		if len(moves) != 1 {
			t.Fatalf("pane move calls = %v, want one stack", moves)
		}
		wantMove(t, moves[0], "pane", "move", "arch", "--tab", "w4:t1", "--split", "down",
			"--target-pane", "manager", "--ratio", "0.5", "--no-focus")
	})

	t.Run("board pane", func(t *testing.T) {
		f := columnStackRunner()
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(context.Context, string) error { return nil }
		if _, err := c.NewBoardPane(context.Background(), []string{"/bin/anjir2", "board"}, 20); err != nil {
			t.Fatalf("NewBoardPane: %v", err)
		}
		if panes := f.movedPanes(); len(panes) != 1 || panes[0] != "arch" {
			t.Fatalf("moved panes = %v, want exactly [arch]", panes)
		}
	})

	t.Run("column already open", func(t *testing.T) {
		f := columnStackRunner()
		f.panes = append(f.panes, simPane{id: "w1", x: 95, y: 0, width: 57, height: 57})
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(context.Context, string) error { return nil }
		if _, err := c.NewPane(context.Background(), "/tmp/w2"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		for _, pane := range f.movedPanes() {
			if pane == "arch" {
				t.Fatalf("the architect was stacked although the column was open: %v", f.moveCalls())
			}
		}
	})

	t.Run("check refuses", func(t *testing.T) {
		f := columnStackRunner()
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(context.Context, string) error { return errors.New("another repository") }
		if _, err := c.NewPane(context.Background(), "/tmp/w3"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if moves := f.moveCalls(); len(moves) != 0 {
			t.Fatalf("pane move calls = %v, want none", moves)
		}
	})

	t.Run("anchor of another repository", func(t *testing.T) {
		f := columnStackRunner()
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(_ context.Context, pane string) error {
			if pane == "manager" {
				return errors.New("another repository")
			}
			return nil
		}
		if _, err := c.NewPane(context.Background(), "/tmp/w3b"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if moves := f.moveCalls(); len(moves) != 0 {
			t.Fatalf("pane move calls = %v, want none", moves)
		}
	})

	t.Run("no check", func(t *testing.T) {
		f := columnStackRunner()
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		if _, err := c.NewPane(context.Background(), "/tmp/w4"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if moves := f.moveCalls(); len(moves) != 0 {
			t.Fatalf("pane move calls = %v, want none", moves)
		}
	})

	t.Run("new id", func(t *testing.T) {
		f := columnStackRunner()
		f.moveReply = []string{movedReply("w6:p2", "w4:t1")}
		c := New(f)
		c.WorkerColumn = "manager"
		c.StackPane = "arch"
		c.StackCheck = func(context.Context, string) error { return nil }
		var got [][2]string
		c.StackMoved = func(movedID, newID string) { got = append(got, [2]string{movedID, newID}) }
		if _, err := c.NewPane(context.Background(), "/tmp/w5"); err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if c.StackPane != "w6:p2" {
			t.Fatalf("StackPane = %q, want the moved pane's new id w6:p2", c.StackPane)
		}
		if len(got) != 1 || got[0] != [2]string{"arch", "w6:p2"} {
			t.Fatalf("StackMoved calls = %v, want one call with arch and w6:p2", got)
		}
	})
}

// TestStackBoundExpires pins the time bound of a stack: a pane move that never
// returns gives up at the bound with context.DeadlineExceeded, and the caller
// that opened the column goes on without the stack.
func TestStackBoundExpires(t *testing.T) {
	f := &stackRunner{
		rebalanceRunner: &rebalanceRunner{},
		tabs:            map[string]string{"manager": "w4:t1", "arch": "w4:t2"},
		blockMove:       true,
	}
	c := New(f)
	c.StackTimeout = 25 * time.Millisecond
	// StackBelow runs under the caller's bound; a caller that gives none lets
	// it wait as long as a pane move takes.
	ctx, cancel := context.WithTimeout(context.Background(), c.StackBound())
	defer cancel()
	if _, err := c.StackBelow(ctx, "manager", "arch"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}

	f2 := columnStackRunner()
	f2.blockMove = true
	c2 := New(f2)
	c2.WorkerColumn = "manager"
	c2.StackPane = "arch"
	c2.StackCheck = func(context.Context, string) error { return nil }
	c2.StackTimeout = 25 * time.Millisecond
	id, err := c2.NewPane(context.Background(), "/tmp/w1")
	if err != nil {
		t.Fatalf("NewPane with an expired stack: %v", err)
	}
	if id == "" {
		t.Fatal("NewPane returned no pane id after the stack gave up")
	}
}
