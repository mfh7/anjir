package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
)

type simPane struct {
	id                  string
	x, y, width, height int
}
type rebalanceRunner struct {
	panes       []simPane
	failResize  error
	stuck       bool
	resizeCalls int
	resized     []string
	splits      [][]string // every pane split call, in order
	nextID      int
	// instrumentation and fault knobs for the worker layout tests
	resizeDirections []string
	resizeAmounts    []float64
	shrinkRight      bool // a right resize shrinks the pane instead
	growUp           bool // an up resize grows the pane instead
	noChangedFlag    bool // resize replies carry no changed flag
}

func (f *rebalanceRunner) Run(_ context.Context, args ...string) (string, error) {
	if len(args) > 1 && args[0] == "pane" && args[1] == "layout" {
		return f.layoutJSON(), nil
	}
	if len(args) > 1 && args[0] == "pane" && args[1] == "split" {
		f.splits = append(f.splits, args)
		return f.split(args)
	}
	if len(args) > 1 && args[0] == "pane" && args[1] == "resize" {
		f.resizeCalls++
		for i := 2; i+1 < len(args); i++ {
			if args[i] == "--pane" {
				f.resized = append(f.resized, args[i+1])
			}
		}
		if f.failResize != nil {
			return "", f.failResize
		}
		if f.stuck {
			return `{"result":{"resize":{"changed":false}}}`, nil
		}
		id, dir, amount := "", "", 0.0
		for i := 2; i+1 < len(args); i++ {
			switch args[i] {
			case "--pane":
				id = args[i+1]
			case "--direction":
				dir = args[i+1]
			case "--amount":
				amount, _ = strconv.ParseFloat(args[i+1], 64)
			}
		}
		f.resizeDirections = append(f.resizeDirections, dir)
		f.resizeAmounts = append(f.resizeAmounts, amount)
		i := -1
		for j, p := range f.panes {
			if p.id == id {
				i = j
				break
			}
		}
		if i < 0 {
			return "", fmt.Errorf("unknown pane %s", id)
		}
		if f.noChangedFlag {
			if dir == "down" {
				if j := f.neighborBelow(i); j >= 0 && f.panes[j].height > 1 {
					f.panes[i].height++
					f.panes[j].height--
					f.panes[j].y++
				}
			} else if dir == "up" {
				if j := f.neighborBelow(i); j >= 0 {
					f.panes[i].height--
					f.panes[j].height++
					f.panes[j].y--
				}
			}
			return `{"result":{"resize":{}}}`, nil
		}
		if dir == "right" || dir == "left" {
			widthTotal := 0
			for _, p := range f.panes {
				if overlappingRows(p, f.panes[i]) {
					widthTotal += p.width
				}
			}
			delta := int(float64(widthTotal)*amount*0.3 + 0.5)
			if delta < 1 {
				delta = 1
			}
			changed := false
			if dir == "right" && f.shrinkRight {
				f.panes[i].width -= delta
				for j, p := range f.panes {
					if j != i && p.x >= f.panes[i].x+f.panes[i].width && overlappingRows(p, f.panes[i]) {
						f.panes[j].width += delta
					}
				}
				changed = true
				return fmt.Sprintf(`{"result":{"resize":{"changed":%t}}}`, changed), nil
			}
			if dir == "right" {
				moved := 0
				for j, p := range f.panes {
					if j != i && p.x >= f.panes[i].x+f.panes[i].width && overlappingRows(p, f.panes[i]) && p.width > delta {
						f.panes[j].width -= delta
						f.panes[j].x += delta
						moved++
					}
				}
				if moved > 0 {
					f.panes[i].width += delta
					changed = true
				}
			} else {
				if j := f.neighborLeft(i); j >= 0 && f.panes[j].width > delta {
					f.panes[i].width += delta
					f.panes[j].width -= delta
					changed = true
				}
			}
			return fmt.Sprintf(`{"result":{"resize":{"changed":%t}}}`, changed), nil
		}
		total := 0
		for _, p := range f.panes {
			if p.x == f.panes[i].x {
				total += p.height
			}
		}
		// Calibrated on the real herdr: amount 0.03 moves a boundary about one row in a 119-row column.
		delta := int(float64(total)*amount*0.3 + 0.5)
		if delta < 1 {
			delta = 1
		}
		changed := false
		if dir == "down" {
			if j := f.neighborBelow(i); j >= 0 && f.panes[j].height > 1 {
				d := min(delta, f.panes[j].height-1)
				if d > 0 {
					f.panes[i].height += d
					f.panes[j].height -= d
					f.panes[j].y += d
					changed = true
				}
			}
		}
		if dir == "up" && f.growUp {
			if j := f.neighborBelow(i); j >= 0 {
				f.panes[i].height += delta
				f.panes[j].height -= delta
				f.panes[j].y += delta
			}
			changed = true
			return fmt.Sprintf(`{"result":{"resize":{"changed":%t}}}`, changed), nil
		}
		if dir == "up" && f.panes[i].height > 1 {
			d := min(delta, f.panes[i].height-1)
			if d > 0 {
				if j := f.neighborAbove(i); j >= 0 {
					// i's top edge moves up into the pane above it.
					f.panes[j].height -= d
					f.panes[i].y -= d
					f.panes[i].height += d
				} else if j := f.neighborBelow(i); j >= 0 {
					// Top pane of the column: herdr moves the bottom
					// boundary up and the pane below grows.
					f.panes[i].height -= d
					f.panes[j].height += d
					f.panes[j].y -= d
				}
				changed = true
			}
		}
		return fmt.Sprintf(`{"result":{"resize":{"changed":%t}}}`, changed), nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// split simulates herdr pane split: a right split halves the width (the
// original pane keeps the left half), a down split halves the height (the
// original keeps the top half). The new pane takes the rest.
func (f *rebalanceRunner) split(args []string) (string, error) {
	target, direction := "", ""
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--current":
			target = "current"
		case "--pane":
			target = args[i+1]
		case "--direction":
			direction = args[i+1]
		}
	}
	i := -1
	for j, p := range f.panes {
		if p.id == target || (target == "current" && j == 0) {
			i = j
			break
		}
	}
	if i < 0 {
		return "", fmt.Errorf("unknown pane %s", target)
	}
	f.nextID++
	id := fmt.Sprintf("n%d", f.nextID)
	switch direction {
	case "right":
		orig := f.panes[i].width
		half := orig / 2
		f.panes[i].width = half
		f.panes = append(f.panes, simPane{id: id, x: f.panes[i].x + half, y: f.panes[i].y,
			width: orig - half, height: f.panes[i].height})
	case "down":
		half := f.panes[i].height / 2
		f.panes[i].height = half
		f.panes = append(f.panes, simPane{id: id, x: f.panes[i].x, y: f.panes[i].y + half,
			width: f.panes[i].width, height: f.panes[i].height})
	default:
		return "", fmt.Errorf("invalid split direction: %s", direction)
	}
	return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q}}}`, id), nil
}

// neighborRight returns the pane immediately to the right of i in the same
// row, or -1.
func (f *rebalanceRunner) neighborRight(i int) int {
	for j, p := range f.panes {
		if j != i && p.x == f.panes[i].x+f.panes[i].width && overlappingRows(p, f.panes[i]) {
			return j
		}
	}
	return -1
}

// neighborBelow returns the pane directly below i in the same column, or -1.
func (f *rebalanceRunner) neighborBelow(i int) int {
	for j, p := range f.panes {
		if j != i && p.x == f.panes[i].x && p.width == f.panes[i].width && p.y == f.panes[i].y+f.panes[i].height {
			return j
		}
	}
	return -1
}

// neighborAbove returns the pane directly above i in the same column, or -1.
func (f *rebalanceRunner) neighborAbove(i int) int {
	for j, p := range f.panes {
		if j != i && p.x == f.panes[i].x && p.width == f.panes[i].width && p.y+p.height == f.panes[i].y {
			return j
		}
	}
	return -1
}

// neighborLeft returns the pane immediately to the left of i in the same
// row, or -1.
func (f *rebalanceRunner) neighborLeft(i int) int {
	for j, p := range f.panes {
		if j != i && p.x+p.width == f.panes[i].x && overlappingRows(p, f.panes[i]) {
			return j
		}
	}
	return -1
}

// overlappingRows reports whether the two panes share any row.
func overlappingRows(a, b simPane) bool {
	return a.y < b.y+b.height && b.y < a.y+a.height
}
func (f *rebalanceRunner) layoutJSON() string {
	panes := make([]map[string]any, len(f.panes))
	splits := []map[string]any{}
	for i, p := range f.panes {
		panes[i] = map[string]any{"pane_id": p.id, "rect": map[string]int{"x": p.x, "y": p.y, "width": p.width, "height": p.height}}
		if i > 0 && p.x == f.panes[i-1].x {
			splits = append(splits, map[string]any{"id": fmt.Sprintf("split_%d", i), "direction": "down", "ratio": 0.5, "rect": map[string]int{"x": p.x, "y": p.y, "width": p.width, "height": p.height}})
		}
	}
	b, _ := json.Marshal(map[string]any{"result": map[string]any{"layout": map[string]any{"panes": panes, "splits": splits}}})
	return string(b)
}
func TestRebalanceSimulatedColumns(t *testing.T) {
	for _, initial := range [][]int{{12, 54, 27, 26}, {31, 15, 15, 61}} {
		t.Run(fmt.Sprint(initial), func(t *testing.T) {
			f := simColumn(initial)
			c := New(f)
			if err := c.Rebalance(context.Background(), "p0"); err != nil {
				t.Fatal(err)
			}
			for i := 1; i < len(f.panes); i++ {
				if abs(f.panes[i].height-f.panes[0].height) > 1 {
					t.Fatalf("heights = %v", heights(f.panes))
				}
			}
		})
	}
}
func simColumn(h []int) *rebalanceRunner {
	f := &rebalanceRunner{}
	y := 0
	for i, v := range h {
		f.panes = append(f.panes, simPane{id: fmt.Sprintf("p%d", i), x: 120, y: y, width: 100, height: v})
		y += v
	}
	return f
}
func heights(p []simPane) []int {
	h := make([]int, len(p))
	for i := range p {
		h[i] = p[i].height
	}
	return h
}
func TestRebalanceNoopAndErrors(t *testing.T) {
	t.Run("equal", func(t *testing.T) {
		f := simColumn([]int{30, 30, 30, 30})
		if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d", f.resizeCalls)
		}
	})
	t.Run("one pane", func(t *testing.T) {
		f := simColumn([]int{100})
		if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 0 {
			t.Fatalf("resize calls=%d", f.resizeCalls)
		}
	})
	t.Run("resize error", func(t *testing.T) {
		boom := errors.New("resize failed")
		f := simColumn([]int{20, 80})
		f.failResize = boom
		if err := New(f).Rebalance(context.Background(), "p0"); !errors.Is(err, boom) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("unchanged stops", func(t *testing.T) {
		f := simColumn([]int{20, 80})
		f.stuck = true
		if err := New(f).Rebalance(context.Background(), "p0"); err != nil {
			t.Fatal(err)
		}
		if f.resizeCalls != 2 {
			t.Fatalf("resize calls=%d, want 2", f.resizeCalls)
		}
	})
}
func TestRebalanceDoesNotResizeManagerColumn(t *testing.T) {
	f := simColumn([]int{20, 80})
	f.panes = append([]simPane{{id: "manager", x: 0, y: 0, width: 119, height: 100}}, f.panes...)
	c := New(f)
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	for _, id := range f.resized {
		if id == "manager" {
			t.Fatal("manager pane was resized")
		}
	}
	for _, p := range f.panes {
		if p.id == "manager" && (p.height != 100 || p.x != 0) {
			t.Fatalf("manager modified: %+v", p)
		}
	}
}

// abs is the test copy of the layout package's distance helper, for the tests
// that stay in herdr.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
