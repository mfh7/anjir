package app

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// sizingFake models a small herdr window so a later pane split can be checked:
// the manager on the left, the board at the top of the worker column and one
// worker under it. It moves boundaries like herdr, one row per resize.
type sizingFake struct {
	panes []sizingPane
	repo  string // the cwd pane get reports: a pane of this repository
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
		// A split halves the target pane's height; the new pane takes the
		// lower half.
		target := argAfter(args, "--pane")
		for i := range f.panes {
			if f.panes[i].ID != target {
				continue
			}
			half := f.panes[i].Rect.Height / 2
			rest := f.panes[i].Rect.Height - half
			f.panes[i].Rect.Height = half
			f.panes = append(f.panes, sizingPane{ID: "w8:pW1", Rect: sizingRect{
				X: f.panes[i].Rect.X, Y: f.panes[i].Rect.Y + half,
				Width: f.panes[i].Rect.Width, Height: rest,
			}})
			break
		}
		return `{"result":{"pane":{"pane_id":"w8:pW1"}}}`, nil
	case hasPrefix(args, "pane", "resize"):
		f.resize(argAfter(args, "--pane"), argAfter(args, "--direction"))
		return `{"result":{"resize":{"changed":true}}}`, nil
	case hasPrefix(args, "pane", "run"):
		return "", nil
	case hasPrefix(args, "pane", "get"):
		return `{"result":{"pane":{"pane_id":"w8:pB","cwd":` + testenv.Quote(f.repo) + `}}}`, nil
	case hasPrefix(args, "pane", "process-info"):
		return `{"result":{"process_info":{"foreground_processes":[{"cmdline":"/x/anjir2 board --repo /r"}]}}}`, nil
	}
	return "", nil
}

// argAfter returns the value that follows flag in args, or "".
func argAfter(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// paneHeight is the reported height of a pane, or -1.
func (f *sizingFake) paneHeight(id string) int {
	for _, p := range f.panes {
		if p.ID == id {
			return p.Rect.Height
		}
	}
	return -1
}

// resize moves one boundary by a row, so a test can watch the column settle.
func (f *sizingFake) resize(id, dir string) {
	i := -1
	for j, p := range f.panes {
		if p.ID == id {
			i = j
		}
	}
	if i < 0 {
		return
	}
	above, below := -1, -1
	for j, p := range f.panes {
		if j == i || p.Rect.X != f.panes[i].Rect.X || p.Rect.Width != f.panes[i].Rect.Width {
			continue
		}
		if p.Rect.Y+p.Rect.Height == f.panes[i].Rect.Y {
			above = j
		}
		if f.panes[i].Rect.Y+f.panes[i].Rect.Height == p.Rect.Y {
			below = j
		}
	}
	switch {
	case dir == "up" && above >= 0 && f.panes[above].Rect.Height > 1:
		f.panes[above].Rect.Height--
		f.panes[i].Rect.Y--
		f.panes[i].Rect.Height++
	case dir == "up" && above < 0 && below >= 0 && f.panes[i].Rect.Height > 1:
		f.panes[i].Rect.Height--
		f.panes[below].Rect.Y--
		f.panes[below].Rect.Height++
	case dir == "down" && below >= 0 && f.panes[below].Rect.Height > 1:
		f.panes[i].Rect.Height++
		f.panes[below].Rect.Y++
		f.panes[below].Rect.Height--
	}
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

// TestSubsequentRunKeepsTheBoardAtItsFloor: an adopted board keeps its floor
// when a later split rebalances the column, instead of taking the equal share.
func TestSubsequentRunKeepsTheBoardAtItsFloor(t *testing.T) {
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
	if c.TopPane != "w8:pB" || c.TopPaneMinRows != boardMinRows {
		t.Fatalf("TopPane = %q/%d, want the board adopted with its floor", c.TopPane, c.TopPaneMinRows)
	}

	if _, err := c.NewPane(context.Background(), "/wt"); err != nil {
		t.Fatalf("NewPane: %v", err)
	}
	if got := f.paneHeight("w8:pB"); got < boardMinRows-1 || got > boardMinRows+1 {
		t.Fatalf("board height=%d after a later split, want its floor of %d", got, boardMinRows)
	}
}

// boardRepoWithLedger returns a temp repository whose ledger holds the given
// board pane, or a corrupt ledger file when pane is "corrupt".
func boardRepoWithLedger(t *testing.T, pane string) string {
	t.Helper()
	repo := notifyRepo(t)
	path := filepath.Join(repo, ledgerPath)
	if pane == "corrupt" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("not a database"), 0o644); err != nil {
			t.Fatal(err)
		}
		return repo
	}
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	if err := l.SetSetting(boardPaneKey, pane); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestHerdrClientTakesTheRememberedBoard: every herdr client reads the board
// pane from the ledger and gives it its floor, so a pane closed by any anjir2
// process rebalances with the floor.
func TestHerdrClientTakesTheRememberedBoard(t *testing.T) {
	repo := boardRepoWithLedger(t, "w8:pB")
	a := boardApp(&boardFake{}, io.Discard, Opts{})
	c := a.herdrClient(repo)
	if c.TopPane != "w8:pB" || c.TopPaneMinRows != boardMinRows {
		t.Fatalf("TopPane = %q/%d, want w8:pB/%d", c.TopPane, c.TopPaneMinRows, boardMinRows)
	}
}

// TestHerdrClientWithoutBoardHasNoFloor: a ledger without the setting, and one
// that cannot be read, leave the client without a top pane and so without a
// floor; neither is an error.
func TestHerdrClientWithoutBoardHasNoFloor(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo string
	}{
		{"no setting", notifyRepo(t)},
		{"no ledger", t.TempDir()},
		{"unreadable ledger", boardRepoWithLedger(t, "corrupt")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := boardApp(&boardFake{}, io.Discard, Opts{})
			c := a.herdrClient(tc.repo)
			if c.TopPane != "" || c.TopPaneMinRows != 0 {
				t.Fatalf("TopPane = %q/%d, want no top pane and no floor", c.TopPane, c.TopPaneMinRows)
			}
		})
	}
}
