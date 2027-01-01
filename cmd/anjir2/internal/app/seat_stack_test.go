package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// seatStackRunner is the herdr of the seat-stack tests: it answers pane get
// with a tab id and the repository's cwd, serves a layout of the manager and an
// optional board pane, and returns canned pane move replies in order. A split
// that carries a working directory fails, as a headless herdr does, so the flow
// falls back to a tab; every other call goes to the embedded archHerdr. The
// calls are recorded. No test in this file runs a real herdr.
type seatStackRunner struct {
	*archHerdr
	repo      string
	tabs      map[string]string // pane id -> tab id; an unlisted pane reads w8:t1
	moveReply []string          // canned pane move replies, in order; the last repeats
	moveFail  error             // every pane move fails with it
	boardPane string            // the board pane id, once a board split answered

	mu    sync.Mutex
	calls [][]string
}

func (f *seatStackRunner) Run(ctx context.Context, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	f.mu.Unlock()
	switch {
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		tab := "w8:t1"
		if f.tabs != nil {
			if t, ok := f.tabs[args[2]]; ok {
				tab = t
			}
		}
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","tab_id":"` + tab + `","cwd":` + testenv.Quote(f.repo) + `}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "layout":
		return f.layoutJSON(), nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "split":
		if contains(args, "--cwd") {
			return "", errors.New("no workspace to split")
		}
		f.mu.Lock()
		f.boardPane = "w8:pG"
		f.mu.Unlock()
		return `{"result":{"pane":{"pane_id":"w8:pG"}}}`, nil
	case len(args) >= 4 && args[0] == "pane" && args[1] == "run" && strings.Contains(ExpandPromptFiles(args[3]), "'board'"):
		// The board's own command line; the flow's launch command carries the
		// report instruction the worker fake looks for.
		return "", nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "move":
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.moveFail != nil {
			return "", f.moveFail
		}
		if len(f.moveReply) == 0 {
			return "", errors.New("fake runner has no move reply")
		}
		out := f.moveReply[0]
		if len(f.moveReply) > 1 {
			f.moveReply = f.moveReply[1:]
		}
		return out, nil
	}
	if f.archHerdr == nil {
		return "", nil
	}
	return f.archHerdr.Run(ctx, args...)
}

// layoutJSON renders the layout the client reads: the manager pane, and the
// board pane to the right of it once a split made one, so the rebalance finds
// one column of one pane and changes nothing.
func (f *seatStackRunner) layoutJSON() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	panes := []string{`{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":66,"height":57}}`}
	if f.boardPane != "" {
		panes = append(panes, `{"pane_id":"`+f.boardPane+`","rect":{"x":66,"y":0,"width":66,"height":57}}`)
	}
	return `{"result":{"layout":{"panes":[` + strings.Join(panes, ",") + `]}}}`
}

// recorded returns the calls the runner saw.
func (f *seatStackRunner) recorded() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.calls...)
}

// moves returns the pane move calls, in order.
func (f *seatStackRunner) moves() [][]string {
	var moves [][]string
	for _, c := range f.recorded() {
		if hasPrefix(c, "pane", "move") {
			moves = append(moves, c)
		}
	}
	return moves
}

// movedPanes returns the pane each pane move named, in order.
func (f *seatStackRunner) movedPanes() []string {
	var panes []string
	for _, c := range f.moves() {
		if len(c) >= 3 {
			panes = append(panes, c[2])
		}
	}
	return panes
}

// firstCall returns the index of the first recorded call with the given prefix,
// or -1.
func (f *seatStackRunner) firstCall(words ...string) int {
	for i, c := range f.recorded() {
		if hasPrefix(c, words...) {
			return i
		}
	}
	return -1
}

// contains reports whether args holds word.
func contains(args []string, word string) bool {
	for _, a := range args {
		if a == word {
			return true
		}
	}
	return false
}

// seatStackMovedReply is a pane move reply that says the pane moved and names
// the id and the tab it has now.
func seatStackMovedReply(pane, tab string) string {
	return `{"result":{"move_result":{"changed":true,"pane":{"pane_id":"` + pane + `","tab_id":"` + tab + `"}}}}`
}

// seatStackApp is an App whose herdr is f and whose HerdrBin never runs.
func seatStackApp(t *testing.T, f *seatStackRunner) (*App, *bytes.Buffer) {
	t.Helper()
	var stderr bytes.Buffer
	return New(Opts{Herdr: f, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr}), &stderr
}

// TestSetArchitectPaneStacks pins the stack that follows the store of a seat
// pane: with a stored manager pane the architect moves under it, without one
// nothing is asked of herdr, and a refused move leaves the setting in place
// with one line on stderr.
func TestSetArchitectPaneStacks(t *testing.T) {
	t.Run("manager pane stored", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatStackRunner{
			repo:      repo,
			tabs:      map[string]string{"w8:pM": "w8:t1", "w4:p2": "w4:t2"},
			moveReply: []string{seatStackMovedReply("w4:p2", "w8:t1")},
		}
		a, stderr := seatStackApp(t, f)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		defer l.Close()
		if err := l.SetSetting(managerPaneKey, "w8:pM"); err != nil {
			t.Fatal(err)
		}

		if err := a.Set(repo, architectPaneKey, "w4:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		moves := f.moves()
		if len(moves) != 1 {
			t.Fatalf("pane move calls = %v, want exactly one stack", moves)
		}
		want := []string{"pane", "move", "w4:p2", "--tab", "w8:t1", "--split", "down",
			"--target-pane", "w8:pM", "--ratio", "0.5", "--no-focus"}
		if !equalArgs(moves[0], want) {
			t.Fatalf("pane move = %v, want %v", moves[0], want)
		}
		if v, _, err := a.Get(repo, architectPaneKey); err != nil || v != "w4:p2" {
			t.Fatalf("architect.pane = %q, %v; want w4:p2 kept", v, err)
		}
		if lines := seatLabelLines(stderr.String()); len(lines) != 0 {
			t.Fatalf("stderr = %q, want nothing", stderr.String())
		}
	})

	t.Run("manager pane not stored", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatStackRunner{repo: repo}
		a, _ := seatStackApp(t, f)

		if err := a.Set(repo, architectPaneKey, "w4:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if len(f.moves()) != 0 {
			t.Fatalf("pane move calls = %v, want none without a manager pane", f.moves())
		}
		if i := f.firstCall("pane", "layout"); i >= 0 {
			t.Fatalf("herdr calls = %v, want no pane layout without a manager pane", f.recorded())
		}
	})

	t.Run("move fails", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatStackRunner{
			repo:     repo,
			tabs:     map[string]string{"w8:pM": "w8:t1", "w4:p2": "w4:t2"},
			moveFail: errors.New("herdr: pane_move_failed"),
		}
		a, stderr := seatStackApp(t, f)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		defer l.Close()
		if err := l.SetSetting(managerPaneKey, "w8:pM"); err != nil {
			t.Fatal(err)
		}

		if err := a.Set(repo, architectPaneKey, "w4:p2"); err != nil {
			t.Fatalf("Set: %v, want no error for a failed stack", err)
		}
		if v, _, err := a.Get(repo, architectPaneKey); err != nil || v != "w4:p2" {
			t.Fatalf("architect.pane = %q, %v; want w4:p2 kept", v, err)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "architect pane not stacked") {
			t.Fatalf("stderr = %q, want one line saying the architect pane was not stacked", stderr.String())
		}
	})
}

// TestStackBelowNewIDStored pins the new id a move can give a pane: it is
// stored and named once, the run keeps using it for the board split, and a
// value that changed meanwhile is not overwritten.
func TestStackBelowNewIDStored(t *testing.T) {
	t.Run("set stores the new id", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatStackRunner{
			repo:      repo,
			tabs:      map[string]string{"w8:pM": "w8:t1", "w4:p2": "w4:t2"},
			moveReply: []string{seatStackMovedReply("w8:p3", "w8:t1")},
		}
		a, stderr := seatStackApp(t, f)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		defer l.Close()
		if err := l.SetSetting(managerPaneKey, "w8:pM"); err != nil {
			t.Fatal(err)
		}

		if err := a.Set(repo, architectPaneKey, "w4:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if v, _, err := a.Get(repo, architectPaneKey); err != nil || v != "w8:p3" {
			t.Fatalf("architect.pane = %q, %v; want the moved pane's new id w8:p3", v, err)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "architect pane is now w8:p3") {
			t.Fatalf("stderr = %q, want one line naming the new id", stderr.String())
		}
	})

	t.Run("run keeps the new id before the board split", func(t *testing.T) {
		repo, f, stderr := seatStackRun(t)

		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		defer l.Close()
		if v, _, err := l.Setting(architectPaneKey); err != nil || v != "w8:p3" {
			t.Fatalf("architect.pane = %q, %v; want the moved pane's new id w8:p3", v, err)
		}
		if got := strings.Count(stderr.String(), "architect pane is now w8:p3"); got != 1 {
			t.Fatalf("new-id lines = %d, want 1; stderr = %q", got, stderr.String())
		}
		if got := strings.Count(stderr.String(), "architect pane not stacked"); got != 0 {
			t.Fatalf("failed-stack lines = %d, want none; stderr = %q", got, stderr.String())
		}

		// The run's stack moves the stored id; the column stack after the
		// board split moves the id that move gave it. So the client held the
		// new id before the board split.
		panes := f.movedPanes()
		if len(panes) != 4 {
			t.Fatalf("moved panes = %v, want two steps of the run's stack and two of the column stack", panes)
		}
		for i, want := range []string{"w4:p2", "w4:p2", "w8:p3", "w8:p3"} {
			if panes[i] != want {
				t.Fatalf("moved panes = %v, want %v", panes, []string{"w4:p2", "w4:p2", "w8:p3", "w8:p3"})
			}
		}
		split := f.firstCall("pane", "split", "--pane", "w8:pA", "--direction", "right")
		last := f.firstCall("pane", "move", "w4:p2", "--tab")
		first := f.firstCall("pane", "move", "w8:p3")
		if split < 0 || last < 0 || first < 0 || last > split || first < split {
			t.Fatalf("run stack step b at %d, board split at %d, column stack at %d; want the run's stack before the split and the column stack after it",
				last, split, first)
		}
	})

	t.Run("race keeps the newer value", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatStackRunner{repo: repo}
		a, stderr := seatStackApp(t, f)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		defer l.Close()
		if err := l.SetSetting(architectPaneKey, "w9:p7"); err != nil {
			t.Fatal(err)
		}

		a.architectPaneMoved(repo)("w4:p2", "w8:p3")

		if v, _, err := l.Setting(architectPaneKey); err != nil || v != "w9:p7" {
			t.Fatalf("architect.pane = %q, %v; want the newer value w9:p7 kept", v, err)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "w9:p7") || !strings.Contains(lines[0], "w4:p2") {
			t.Fatalf("stderr = %q, want one line naming the stored and the moved id", stderr.String())
		}
	})
}

// seatStackRun drives one task through App.Run with a herdr that opens the
// board, so the run's stack and the column stack both happen: the architect
// pane sits beside the manager in the manager's tab, and the move gives it a
// new id.
func seatStackRun(t *testing.T) (string, *seatStackRunner, *bytes.Buffer) {
	t.Helper()
	repo := archRepo(t)
	f := &seatStackRunner{
		archHerdr: &archHerdr{repo: repo},
		repo:      repo,
		tabs:      map[string]string{"w8:pA": "w8:t1", "w4:p2": "w8:t1"},
		moveReply: []string{
			seatStackMovedReply("w4:p2", "w4:t9"),
			seatStackMovedReply("w8:p3", "w8:t3"),
			seatStackMovedReply("w8:p3", "w8:t4"),
			seatStackMovedReply("w8:p3", "w8:t1"),
		},
	}
	var stderr bytes.Buffer
	o := Opts{Herdr: f, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr, NoWatchdog: true}
	a := New(o)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	if err := a.Set(repo, architectPaneKey, "w4:p2"); err != nil {
		t.Fatalf("Set architect.pane: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("architect.summary.after", "0"); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()

	f.onRun = archWorker(t, a, repo, nil)
	if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return repo, f, &stderr
}
