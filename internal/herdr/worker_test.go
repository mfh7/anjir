package herdr

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// workerWindow builds the reported live window: the manager pane focused on
// the left, no worker column yet.
func workerWindow(managerWidth int) *rebalanceRunner {
	f := &rebalanceRunner{}
	f.panes = []simPane{{id: "manager", x: 0, y: 0, width: managerWidth, height: 57}}
	return f
}

func newWorkerClient(f *rebalanceRunner) *Client {
	c := New(f)
	c.WorkerColumn = "manager"
	return c
}

// TestNewPaneWorkerColumnStacks covers the acceptance lines: three NewPane
// calls leave the manager at least 60 columns wide, the three new panes
// stacked in one column with equal heights within one row, the first being a
// right split of the anchor and the later ones down splits of the last pane
// of the column.
func TestNewPaneWorkerColumnStacks(t *testing.T) {
	f := workerWindow(95)
	c := newWorkerClient(f)
	ctx := context.Background()
	ids := map[string]bool{}
	var first, second, third string
	var err error
	if first, err = c.NewPane(ctx, "/tmp/w1"); err != nil {
		t.Fatal(err)
	}
	if second, err = c.NewPane(ctx, "/tmp/w2"); err != nil {
		t.Fatal(err)
	}
	if third, err = c.NewPane(ctx, "/tmp/w3"); err != nil {
		t.Fatal(err)
	}
	ids[first], ids[second], ids[third] = true, true, true

	// Split targets and directions: right on the anchor, then down on the
	// last pane of the column.
	want := []struct{ pane, dir string }{
		{"manager", "right"},
		{first, "down"},
		{second, "down"},
	}
	if len(f.splits) != 3 {
		t.Fatalf("split calls=%d, want 3", len(f.splits))
	}
	for i, w := range want {
		gotPane, gotDir := splitTargetOf(f.splits[i])
		if gotPane != w.pane || gotDir != w.dir {
			t.Fatalf("split %d target=(%s,%s), want (%s,%s)", i, gotPane, gotDir, w.pane, w.dir)
		}
	}

	manager := f.panes[0]
	if manager.id != "manager" || manager.width < 60 {
		t.Fatalf("manager width=%d, want at least 60", manager.width)
	}
	var column []simPane
	for _, p := range f.panes {
		if p.id != "manager" {
			column = append(column, p)
		}
	}
	if len(column) != 3 {
		t.Fatalf("worker panes=%d, want 3", len(column))
	}
	for _, p := range column {
		if p.x != column[0].x || p.width != column[0].width {
			t.Fatalf("pane %s not in one column: %+v vs %+v", p.id, p, column[0])
		}
		if !ids[p.id] {
			t.Fatalf("unexpected pane %s in the column", p.id)
		}
		if abs(p.height-column[0].height) > 1 {
			t.Fatalf("heights differ: %v", f.panes)
		}
	}
}

func splitTargetOf(args []string) (pane, dir string) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--pane":
			if i+1 < len(args) {
				pane = args[i+1]
			}
		case "--current":
			pane = "current"
		case "--direction":
			if i+1 < len(args) {
				dir = args[i+1]
			}
		}
	}
	return pane, dir
}

// TestNewPaneWidenManagerCovers the narrow window acceptance line: when the
// split would leave the manager under MinManagerCols, the width correction
// brings it back over the floor.
func TestNewPaneWidenManager(t *testing.T) {
	f := workerWindow(100) // a right split of 100 leaves the manager at 50
	c := newWorkerClient(f)
	if _, err := c.NewPane(context.Background(), "/tmp/w1"); err != nil {
		t.Fatal(err)
	}
	if f.panes[0].width < 60 {
		t.Fatalf("manager width=%d, want at least 60 after correction", f.panes[0].width)
	}
}

// TestNewPaneWidenManagerStuck covers the stuck correction acceptance line:
// two resizes that change nothing end the loop instead of looping forever.
func TestNewPaneWidenManagerStuck(t *testing.T) {
	f := workerWindow(100)
	f.panes[0].width = 50 // the split already happened and left 50 columns
	f.stuck = true
	c := newWorkerClient(f)
	resizesBefore := 0
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	resizesBefore = f.resizeCalls
	if resizesBefore != 2 {
		t.Fatalf("resize calls=%d, want 2 (stop after changed:false twice)", resizesBefore)
	}
}

// TestNewPaneTopPaneRows covers the board acceptance line: when TopPane is
// the first pane of the worker column, it ends up with at most TopPaneRows
// rows and the worker pane shares the rest.
func TestNewPaneTopPaneRows(t *testing.T) {
	f := workerWindow(95)
	f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 40})
	c := newWorkerClient(f)
	c.TopPane = "board"
	c.TopPaneRows = 5
	id, err := c.NewPane(context.Background(), "/tmp/w1")
	if err != nil {
		t.Fatal(err)
	}
	board := f.paneByID("board")
	if board.height > 5 {
		t.Fatalf("top pane height=%d, want at most 5", board.height)
	}
	worker := f.paneByID(id)
	if worker.height < 1 || abs(worker.height+board.height-40) > 2 {
		t.Fatalf("heights board=%d worker=%d, want board<=5 sharing 40 rows", board.height, worker.height)
	}
}

// TestNewPaneNoAnchorUnchanged covers the no-anchor acceptance line: without
// a WorkerColumn the split still targets the focused pane (the --current
// behaviour the older tests pin down).
func TestNewPaneNoAnchorUnchanged(t *testing.T) {
	f := workerWindow(95)
	c := New(f) // no WorkerColumn
	if _, err := c.NewPane(context.Background(), "/tmp/w1"); err != nil {
		t.Fatal(err)
	}
	if len(f.splits) != 1 {
		t.Fatalf("split calls=%d, want 1", len(f.splits))
	}
	pane, dir := splitTargetOf(f.splits[0])
	if pane != "current" || dir != "right" {
		t.Fatalf("split target=(%s,%s), want (current,right)", pane, dir)
	}
}

func (f *rebalanceRunner) paneByID(id string) simPane {
	for _, p := range f.panes {
		if p.id == id {
			return p
		}
	}
	return simPane{}
}

// TestSplitTargetPicksLowestPaneOfColumn pins the column ordering: the
// split target is the pane with the largest y in the worker column, even
// when the layout reports the panes out of order.
func TestSplitTargetPicksLowestPaneOfColumn(t *testing.T) {
	f := &rebalanceRunner{}
	f.panes = []simPane{
		{id: "manager", x: 0, y: 0, width: 95, height: 57},
		{id: "n2", x: 95, y: 30, width: 100, height: 27},
		{id: "n1", x: 95, y: 0, width: 100, height: 30},
	}
	c := newWorkerClient(f)
	pane, dir := c.splitTarget(context.Background())
	if pane != "n2" || dir != "down" {
		t.Fatalf("splitTarget=(%s,%s), want (n2,down)", pane, dir)
	}
}

// TestWidenDisabledWithoutFloor pins that MinManagerCols zero disables the
// width correction entirely.
func TestWidenDisabledWithoutFloor(t *testing.T) {
	f := workerWindow(100)
	f.panes[0].width = 50
	c := newWorkerClient(f)
	c.MinManagerCols = 0
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.resizeCalls != 0 {
		t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
	}
}

// TestWidenExactFloor pins the boundary: a manager already exactly at the
// floor is not resized.
func TestWidenExactFloor(t *testing.T) {
	f := workerWindow(100)
	f.panes[0].width = 60
	c := newWorkerClient(f)
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.resizeCalls != 0 {
		t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
	}
}

// TestWidenManagerOnTheRight pins the direction: an anchor sitting on the
// right half is widened towards the left.
func TestWidenManagerOnTheRight(t *testing.T) {
	f := &rebalanceRunner{}
	f.panes = []simPane{
		{id: "left", x: 0, y: 0, width: 100, height: 57},
		{id: "manager", x: 100, y: 0, width: 50, height: 57},
	}
	c := New(f)
	c.WorkerColumn = "manager"
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.resized) == 0 {
		t.Fatal("no resize happened")
	}
	dirs := f.resizeDirections
	if len(dirs) == 0 || dirs[0] != "left" {
		t.Fatalf("first resize direction=%v, want left", dirs)
	}
}

// TestWidenReversalHalvesAmount pins the feedback loop: when herdr moves the
// split the wrong way the direction reverses and the step halves.
func TestWidenReversalHalvesAmount(t *testing.T) {
	f := workerWindow(100)
	f.panes[0].width = 50
	f.panes = append(f.panes, simPane{id: "n1", x: 50, y: 0, width: 50, height: 57})
	f.shrinkRight = true // every right resize shrinks the manager instead
	c := newWorkerClient(f)
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.resizeDirections) < 3 || f.resizeDirections[2] != "left" {
		t.Fatalf("directions=%v, want right, right, then left", f.resizeDirections)
	}
	if f.resizeAmounts[0] != 0.03 {
		t.Fatalf("first amount=%v, want the full 0.03 step", f.resizeAmounts[0])
	}
	if f.resizeAmounts[2] >= f.resizeAmounts[1] {
		t.Fatalf("amounts=%v, want the third halved", f.resizeAmounts)
	}
}

// TestCapTopPaneDisabledAndOrder pins the cap guards: TopPaneRows zero and a
// TopPane that is not the first pane of the column both leave the layout
// alone, and a top pane already at the cap is not resized.
func TestCapTopPaneDisabledAndOrder(t *testing.T) {
	t.Run("rows zero", func(t *testing.T) {
		f := workerWindow(95)
		f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 40})
		c := newWorkerClient(f)
		c.TopPane = "board"
		if err := c.capTopPane(context.Background()); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
		}
	})
	t.Run("not first pane", func(t *testing.T) {
		f := workerWindow(95)
		f.panes = append(f.panes, simPane{id: "worker", x: 95, y: 0, width: 100, height: 30},
			simPane{id: "board", x: 95, y: 30, width: 100, height: 10})
		c := newWorkerClient(f)
		c.TopPane = "board"
		c.TopPaneRows = 5
		if err := c.capTopPane(context.Background()); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
		}
	})
	t.Run("already at cap", func(t *testing.T) {
		f := workerWindow(95)
		f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 5})
		c := newWorkerClient(f)
		c.TopPane = "board"
		c.TopPaneRows = 5
		if err := c.capTopPane(context.Background()); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
		}
	})
}

// TestCapReversalHalvesAmount pins the cap feedback: a wrong-way resize
// halves the step.
func TestCapReversalHalvesAmount(t *testing.T) {
	f := workerWindow(95)
	f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 20},
		simPane{id: "n1", x: 95, y: 20, width: 100, height: 20})
	f.growUp = true // an up resize grows the top pane instead
	c := newWorkerClient(f)
	c.TopPane = "board"
	c.TopPaneRows = 5
	if err := c.capTopPane(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.resizeAmounts) < 3 || f.resizeAmounts[2] >= f.resizeAmounts[1] {
		t.Fatalf("amounts=%v, want the third halved", f.resizeAmounts)
	}
	if f.resizeAmounts[0] != 0.03 {
		t.Fatalf("first amount=%v, want the full 0.03 step", f.resizeAmounts[0])
	}
}

// TestRebalanceColumnOrderFromLayout pins that Rebalance sorts the column by
// y before fixing boundaries, even when the layout reports panes out of
// order.
func TestRebalanceColumnOrderFromLayout(t *testing.T) {
	f := &rebalanceRunner{}
	y := 0
	for i, h := range []int{12, 54, 27, 26} {
		f.panes = append(f.panes, simPane{id: fmt.Sprintf("p%d", i), x: 120, y: y, width: 100, height: h})
		y += h
	}
	// Report p2 before p1, as a herdr that walks the split tree could.
	f.panes[1], f.panes[2] = f.panes[2], f.panes[1]
	if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 4; i++ {
		if abs(f.panes[i].height-f.panes[0].height) > 1 {
			t.Fatalf("heights=%v, want equal within one row", heights(f.panes))
		}
	}
}

// TestRebalanceGoldenSequence pins the exact repair sequence for a known
// starting layout: the worst boundary first, the step halved on every
// reversal down to the floor of 0.005, until the column is level.
func TestRebalanceGoldenSequence(t *testing.T) {
	f := simColumn([]int{12, 54, 27, 26})
	if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	wantPanes := []string{
		"p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0",
		"p2", "p0", "p2", "p0", "p2", "p3", "p0", "p2", "p3", "p0", "p2", "p3", "p0", "p2",
	}
	wantDirs := []string{
		"down", "down", "down", "down", "down", "down", "down", "down", "down", "down",
		"down", "down", "down", "up", "down", "up", "down", "up", "up", "down", "up",
		"up", "down", "up", "up", "down", "up",
	}
	wantAmounts := []float64{
		0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03, 0.03,
		0.015, 0.0075, 0.005, 0.005, 0.005, 0.005, 0.005, 0.005, 0.005, 0.005, 0.005,
		0.005, 0.005, 0.005,
	}
	if !equalStrings(f.resized, wantPanes) || !equalStrings(f.resizeDirections, wantDirs) {
		t.Fatalf("sequence panes=%v dirs=%v", f.resized, f.resizeDirections)
	}
	for i, a := range f.resizeAmounts {
		if a != wantAmounts[i] {
			t.Fatalf("amounts[%d]=%v, want %v", i, a, wantAmounts[i])
		}
	}
	for i := 1; i < 4; i++ {
		if abs(f.panes[i].height-f.panes[0].height) > 1 {
			t.Fatalf("heights=%v, want equal within one row", heights(f.panes))
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestRebalanceTolerance pins the height tolerance: a column already level
// within one row is left alone, two rows of difference are repaired.
func TestRebalanceTolerance(t *testing.T) {
	t.Run("one row off is accepted", func(t *testing.T) {
		f := simColumn([]int{30, 31})
		if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
		}
	})
	t.Run("two rows off is repaired", func(t *testing.T) {
		f := simColumn([]int{30, 32})
		if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls == 0 {
			t.Fatal("no resize for a two-row difference")
		}
	})
}

// TestRebalanceTwoColumnGolden pins the two-pane repair: the boundary moves
// by whole rows with the calibrated step until the column is level.
func TestRebalanceTwoColumnGolden(t *testing.T) {
	f := simColumn([]int{40, 60})
	if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if !equalStrings(f.resized, []string{"p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0", "p0"}) ||
		!equalStrings(f.resizeDirections, []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "down"}) {
		t.Fatalf("panes=%v dirs=%v", f.resized, f.resizeDirections)
	}
	if abs(f.panes[1].height-f.panes[0].height) > 1 {
		t.Fatalf("heights=%v", heights(f.panes))
	}
}

// TestRebalanceFiveColumnGolden pins the boundary choice and the rounding
// on an odd pane count: ties go to the first boundary and the target keeps
// the column level.
func TestRebalanceFiveColumnGolden(t *testing.T) {
	f := simColumn([]int{27, 23, 25, 24, 21})
	if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if len(f.resized) == 0 || f.resized[0] != "p1" || f.resizeDirections[0] != "up" {
		t.Fatalf("first repair=%v/%v, want p1 up (boundary 0 via the pane above)", f.resized, f.resizeDirections)
	}
	for i := 1; i < 5; i++ {
		if abs(f.panes[i].height-f.panes[0].height) > 1 {
			t.Fatalf("heights=%v", heights(f.panes))
		}
	}
}

// TestRebalanceColumnOrderSorts pins the sort direction: the first repair
// touches the topmost pane of the column even when herdr reports the panes
// bottom-up.
func TestRebalanceColumnOrderSorts(t *testing.T) {
	f := &rebalanceRunner{}
	y := 0
	for i, h := range []int{12, 54, 27, 26} {
		f.panes = append(f.panes, simPane{id: fmt.Sprintf("p%d", i), x: 120, y: y, width: 100, height: h})
		y += h
	}
	f.panes[0], f.panes[3] = f.panes[3], f.panes[0] // report bottom-up
	if err := New(f).Rebalance(context.Background(), "p3"); err != nil {
		t.Fatal(err)
	}
	if len(f.resized) == 0 || f.resized[0] != "p0" {
		t.Fatalf("first repair pane=%v, want p0 (the top of the column)", f.resized)
	}
}

// TestWidenDirectionAndExactCount pins that the manager on the left is
// widened rightwards, and that the loop stops as soon as the floor is
// reached with no extra resize.
func TestWidenDirectionAndExactCount(t *testing.T) {
	f := workerWindow(100)
	f.panes[0].width = 50
	f.panes = append(f.panes, simPane{id: "n1", x: 50, y: 0, width: 50, height: 57})
	c := newWorkerClient(f)
	if err := c.widenManager(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.resizeDirections) == 0 || f.resizeDirections[0] != "right" {
		t.Fatalf("directions=%v, want right first", f.resizeDirections)
	}
	if f.panes[0].width != 60 || f.resizeCalls != 10 {
		t.Fatalf("width=%d calls=%d, want exactly 60 after 10 resizes", f.panes[0].width, f.resizeCalls)
	}
}

// TestCapTopPaneStuck pins the cap stop condition: two resizes that change
// nothing end the loop.
func TestCapTopPaneStuck(t *testing.T) {
	f := workerWindow(95)
	f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 40})
	f.stuck = true
	c := newWorkerClient(f)
	c.TopPane = "board"
	c.TopPaneRows = 5
	if err := c.capTopPane(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.resizeCalls != 2 {
		t.Fatalf("resize calls=%d, want 2", f.resizeCalls)
	}
}

// TestCapContinuesWhenReplyLacksFlag pins that a resize reply without a
// changed flag counts as changed, so the loop keeps going.
func TestCapContinuesWhenReplyLacksFlag(t *testing.T) {
	f := workerWindow(95)
	f.panes = append(f.panes, simPane{id: "board", x: 95, y: 0, width: 100, height: 20},
		simPane{id: "n1", x: 95, y: 20, width: 100, height: 20})
	f.noChangedFlag = true
	c := newWorkerClient(f)
	c.TopPane = "board"
	c.TopPaneRows = 5
	if err := c.capTopPane(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.resizeCalls != 15 {
		t.Fatalf("resize calls=%d, want exactly 15 (one row per resize, stop at the cap)", f.resizeCalls)
	}
	if f.resizeAmounts[0] != 0.03 {
		t.Fatalf("first amount=%v, want the full 0.03 step", f.resizeAmounts[0])
	}
	if f.panes[1].height != 5 {
		t.Fatalf("top pane height=%d, want exactly 5", f.panes[1].height)
	}
}

// TestWaitPollsWhenTimeoutZero pins that a zero timeout still waits for the
// agent: herdr answers agent_not_found at once and the client asks again.
func TestWaitPollsWhenTimeoutZero(t *testing.T) {
	notFound := &fakeRunner{replies: []reply{
		{err: errors.New("herdr: agent_not_found")},
		{out: waitReply},
	}}
	c := New(notFound)
	c.agentPoll = time.Millisecond
	state, err := c.Wait(context.Background(), "w8:pG", nil, 0)
	if err != nil || state != "idle" {
		t.Fatalf("Wait=(%s,%v), want idle,nil", state, err)
	}
}
