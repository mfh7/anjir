package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// boardLayoutOnlyManager is the layout before the board exists: the manager
// pane alone, with no worker column yet.
const boardLayoutOnlyManager = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}}]}}}`

// boardLayoutWithBoard is the layout after the board split: the manager on the
// left and the board at the top of the worker column, already at the cap.
const boardLayoutWithBoard = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}},{"pane_id":"w8:pG","rect":{"x":60,"y":0,"width":40,"height":14}}]}}}`

// boardLayoutWithWorkerColumn is the layout before the board exists when the
// worker column already holds a pane: the manager on the left and one worker
// to its right, so the board splits that worker down and then moves it.
const boardLayoutWithWorkerColumn = `{"result":{"layout":{"panes":[{"pane_id":"w8:pA","rect":{"x":0,"y":0,"width":60,"height":30}},{"pane_id":"w8:pW","rect":{"x":60,"y":0,"width":40,"height":30}}]}}}`

// boardFake is a herdr.Runner for the board and notify tests. It records every
// call and answers the layout, split, run, pane get, process-info and agent
// prompt questions the client asks.
type boardFake struct {
	calls        [][]string
	split        bool
	splitErr     error
	layout       string // overrides the default layout when set
	tabID        string // tab_id in the pane get reply
	moveErr      error
	paneExists   bool
	boardRunning bool
	promptErr    error
	prompts      [][2]string // pane, text
	repo         string      // the cwd pane get reports: a pane of this repository
}

func (f *boardFake) Run(ctx context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, append([]string(nil), args...))
	switch {
	case hasPrefix(args, "pane", "layout"):
		if f.layout != "" {
			return f.layout, nil
		}
		if f.split {
			return boardLayoutWithBoard, nil
		}
		return boardLayoutOnlyManager, nil
	case hasPrefix(args, "pane", "split"):
		if f.splitErr != nil {
			return "", f.splitErr
		}
		f.split = true
		return `{"result":{"pane":{"pane_id":"w8:pG"}}}`, nil
	case hasPrefix(args, "pane", "run"):
		return "", nil
	case hasPrefix(args, "pane", "move"):
		return "", f.moveErr
	case hasPrefix(args, "pane", "get"):
		if !f.paneExists {
			return "", errors.New("pane not found")
		}
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","tab_id":"` + f.tabID + `","cwd":"` + f.repo + `"}}}`, nil
	case hasPrefix(args, "pane", "process-info"):
		if f.boardRunning {
			return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"/x/anjir2 board --repo /r"}]}}}`, nil
		}
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"vim /r"}]}}}`, nil
	case hasPrefix(args, "agent", "prompt"):
		// A real CLI runner cannot run with a cancelled context; model that so
		// the notification context is actually exercised.
		if err := ctx.Err(); err != nil {
			return "", err
		}
		f.prompts = append(f.prompts, [2]string{args[2], args[3]})
		return "", f.promptErr
	}
	return "", nil
}

// hasPrefix reports whether args starts with the given words.
func hasPrefix(args []string, words ...string) bool {
	if len(args) < len(words) {
		return false
	}
	for i, w := range words {
		if args[i] != w {
			return false
		}
	}
	return true
}

// splitCalls counts the pane split calls the fake saw.
func (f *boardFake) splitCalls() int {
	n := 0
	for _, c := range f.calls {
		if hasPrefix(c, "pane", "split") {
			n++
		}
	}
	return n
}

// boardTestLedger opens a ledger in a temporary directory.
func boardTestLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// boardApp returns an App wired to f, with notices going to stderr.
func boardApp(f herdr.Runner, stderr io.Writer, opts Opts) *App {
	opts.Herdr = f
	opts.Stderr = stderr
	return New(opts)
}

func TestEnsureBoardOpensTheBoardPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{}
	l := boardTestLedger(t)
	f.paneExists = true
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 1 {
		t.Fatalf("split calls = %d, want 1; calls = %v", f.splitCalls(), f.calls)
	}
	wantSplit := []string{"pane", "split", "--pane", "w8:pA", "--direction", "right", "--ratio", "0.5", "--no-focus"}
	var split []string
	for _, c := range f.calls {
		if hasPrefix(c, "pane", "split") {
			split = c
		}
	}
	if !equalArgs(split, wantSplit) {
		t.Errorf("split call = %v, want %v", split, wantSplit)
	}
	var ran string
	for _, c := range f.calls {
		if hasPrefix(c, "pane", "run") {
			ran = c[3]
		}
	}
	for _, want := range []string{"'/bin/anjir2'", "'board'", "'--repo'", "'" + repo + "'"} {
		if !strings.Contains(ran, want) {
			t.Errorf("board command %q lacks %s", ran, want)
		}
	}
	pane, ok, err := l.Setting(boardPaneKey)
	if err != nil || !ok || pane != "w8:pG" {
		t.Fatalf("board.pane = %q, %v, %v; want w8:pG", pane, ok, err)
	}
	if _, ok, _ := l.Setting(boardClaimKey); ok {
		t.Error("board.opening claim was not released")
	}
}

func TestEnsureBoardOffSkips(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{}
	l := boardTestLedger(t)
	if err := l.SetSetting(boardSettingKey, "off"); err != nil {
		t.Fatal(err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0; calls = %v", f.splitCalls(), f.calls)
	}
	if _, ok, _ := l.Setting(boardPaneKey); ok {
		t.Error("board.pane was stored while the board is off")
	}
}

func TestEnsureBoardNotInsideHerdrSkips(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	f := &boardFake{}
	l := boardTestLedger(t)
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none outside herdr", f.calls)
	}
}

func TestEnsureBoardNoBoardFlagSkips(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{}
	l := boardTestLedger(t)
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{NoBoard: true})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none with --no-board", f.calls)
	}
}

func TestEnsureBoardAdoptsAnOpenBoard(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{paneExists: true, boardRunning: true}
	l := boardTestLedger(t)
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})
	c := a.herdrClient(repo)

	a.ensureBoard(context.Background(), c, l, repo, "/bin/anjir2")

	if c.TopPane != "w8:pB" || c.TopPaneRows != boardPaneRows {
		t.Fatalf("TopPane = %q/%d, want w8:pB/%d for a running board", c.TopPane, c.TopPaneRows, boardPaneRows)
	}
	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0 for an open board", f.splitCalls())
	}
}

// sizingFake models a small herdr window so a later pane split can be checked:
// the manager on the left, the board at the top of the worker column and one
// worker under it. The board starts taller than the cap.
type sizingFake struct {
	panes        []sizingPane
	boardResized bool
	repo         string // the cwd pane get reports: a pane of this repository
}

type sizingPane struct {
	ID   string     `json:"pane_id"`
	Rect sizingRect `json:"rect"`
}

type sizingRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func newSizingFake() *sizingFake {
	return &sizingFake{panes: []sizingPane{
		{ID: "w8:pA", Rect: sizingRect{X: 0, Y: 0, Width: 60, Height: 60}},
		{ID: "w8:pB", Rect: sizingRect{X: 60, Y: 0, Width: 40, Height: 30}},
		{ID: "w8:pW", Rect: sizingRect{X: 60, Y: 30, Width: 40, Height: 30}},
	}}
}

func (f *sizingFake) Run(_ context.Context, args ...string) (string, error) {
	switch {
	case hasPrefix(args, "pane", "layout"):
		return layoutJSON(f.panes), nil
	case hasPrefix(args, "pane", "split"):
		// A worker split adds one pane at the bottom of the column.
		f.panes = append(f.panes, sizingPane{ID: "w8:pW1", Rect: sizingRect{X: 60, Y: 60, Width: 40, Height: 10}})
		return `{"result":{"pane":{"pane_id":"w8:pW1"}}}`, nil
	case hasPrefix(args, "pane", "resize"):
		if len(args) >= 6 && args[3] == "w8:pB" && args[5] == "up" {
			f.boardResized = true
		}
		return `{"result":{"resize":{"changed":false}}}`, nil
	case hasPrefix(args, "pane", "run"):
		return "", nil
	case hasPrefix(args, "pane", "get"):
		return `{"result":{"pane":{"pane_id":"w8:pB","cwd":"` + f.repo + `"}}}`, nil
	case hasPrefix(args, "pane", "process-info"):
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"/x/anjir2 board --repo /r"}]}}}`, nil
	}
	return "", nil
}

func layoutJSON(panes []sizingPane) string {
	reply := struct {
		Result struct {
			Layout struct {
				Panes []sizingPane `json:"panes"`
			} `json:"layout"`
		} `json:"result"`
	}{}
	reply.Result.Layout.Panes = panes
	b, _ := json.Marshal(reply)
	return string(b)
}

func TestSubsequentRunKeepsTheAdoptedBoardCapped(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := newSizingFake()
	l := boardTestLedger(t)
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})
	c := a.herdrClient(repo)
	a.ensureBoard(context.Background(), c, l, repo, "/bin/anjir2")
	if c.TopPane != "w8:pB" || c.TopPaneRows != boardPaneRows {
		t.Fatalf("TopPane = %q/%d, want the board adopted", c.TopPane, c.TopPaneRows)
	}

	if _, err := c.NewPane(context.Background(), "/wt"); err != nil {
		t.Fatalf("NewPane: %v", err)
	}
	if !f.boardResized {
		t.Fatal("a later run's pane split did not cap the board; the 14-row cap was not applied")
	}
}

func TestEnsureBoardLeavesAnOpenBoardAlone(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{paneExists: true, boardRunning: true}
	l := boardTestLedger(t)
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0 for an open board; calls = %v", f.splitCalls(), f.calls)
	}
}

func TestEnsureBoardReopensWhenThePaneRunsSomethingElse(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{paneExists: true, boardRunning: false}
	l := boardTestLedger(t)
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 1 {
		t.Fatalf("split calls = %d, want 1 when the remembered pane is not the board; calls = %v", f.splitCalls(), f.calls)
	}
}

func TestEnsureBoardSkipsWhenAnotherRunHoldsTheClaim(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{}
	l := boardTestLedger(t)
	// Another run claimed the opening a moment ago and is still inside its ttl.
	if won, err := l.Claim(boardClaimKey, "w8:pZ", boardClaimTTL); err != nil || !won {
		t.Fatalf("seed claim = %v, %v", won, err)
	}
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if f.splitCalls() != 0 {
		t.Fatalf("split calls = %d, want 0 while another run holds the claim; calls = %v", f.splitCalls(), f.calls)
	}
	if _, ok, _ := l.Setting(boardPaneKey); ok {
		t.Error("board.pane was stored by the run that lost the claim")
	}
}

func TestEnsureBoardFailurePrintsOneLineAndKeepsGoing(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{splitErr: errors.New("no workspace to split")}
	l := boardTestLedger(t)
	var stderr bytes.Buffer
	f.paneExists = true
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, &stderr, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "anjir2: board pane: ") {
		t.Fatalf("stderr = %q, want one board pane line", stderr.String())
	}
	if _, ok, _ := l.Setting(boardPaneKey); ok {
		t.Error("board.pane was stored after a failed split")
	}
}

func TestEnsureBoardStoresThePaneWhenTheMoveFails(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{
		layout:     boardLayoutWithWorkerColumn,
		tabID:      "w8:t1",
		paneExists: true,
		moveErr:    errors.New("move boom"),
	}
	l := boardTestLedger(t)
	var stderr bytes.Buffer
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, &stderr, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	// The board pane exists and runs, so its id is remembered even though the
	// move failed: the next run finds the board instead of opening a second one.
	pane, ok, err := l.Setting(boardPaneKey)
	if err != nil || !ok || pane != "w8:pG" {
		t.Fatalf("board.pane = %q, %v, %v; want w8:pG stored after a failed move", pane, ok, err)
	}
	lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "anjir2: board pane: ") || !strings.Contains(lines[0], "move boom") {
		t.Fatalf("stderr = %q, want one board pane line naming the move failure", stderr.String())
	}
}

func TestEnsureBoardDoesNotStoreAnEmptyPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	f := &boardFake{splitErr: errors.New("no workspace to split")}
	l := boardTestLedger(t)
	repo := notifyRepo(t)
	f.repo = repo
	a := boardApp(f, io.Discard, Opts{})

	a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

	if pane, ok, _ := l.Setting(boardPaneKey); ok {
		t.Fatalf("board.pane = %q stored, want nothing when no pane was created", pane)
	}
}

// equalArgs reports whether two argument lists are equal.
func equalArgs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
