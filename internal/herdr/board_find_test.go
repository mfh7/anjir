package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// findPane is one pane of the findRunner's pane list.
type findPane struct {
	id, workspace, cwd string
	cmd                string // its foreground command line; "" is a shell
	broken             bool   // its process-info reply fails
}

// findRunner answers pane list with its panes, pane get with a pane's cwd and
// pane process-info with the pane's command line. It records every call.
type findRunner struct {
	panes   []findPane
	list    string // overrides the pane list reply when set
	listErr error
	mu      sync.Mutex
	calls   [][]string
}

func (f *findRunner) pane(id string) (findPane, bool) {
	for _, p := range f.panes {
		if p.id == id {
			return p, true
		}
	}
	return findPane{}, false
}

func (f *findRunner) Run(ctx context.Context, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	switch {
	case len(args) >= 2 && args[0] == "pane" && args[1] == "list":
		if f.listErr != nil {
			return "", f.listErr
		}
		if f.list != "" {
			return f.list, nil
		}
		var rows []string
		for _, p := range f.panes {
			rows = append(rows, fmt.Sprintf(`{"pane_id":%q,"workspace_id":%q}`, p.id, p.workspace))
		}
		return `{"result":{"panes":[` + strings.Join(rows, ",") + `]}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		p, ok := f.pane(args[2])
		if !ok {
			return "", errors.New("pane not found")
		}
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q}}}`, p.id, p.cwd), nil
	case len(args) >= 4 && args[0] == "pane" && args[1] == "process-info":
		p, _ := f.pane(args[3])
		if p.broken {
			return "", errors.New("process-info failed")
		}
		cmd := p.cmd
		if cmd == "" {
			cmd = "zsh"
		}
		return fmt.Sprintf(`{"result":{"process_info":{"foreground_processes":[{"cmdline":%q}]}}}`, cmd), nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// onlyReads reports the first call that is not pane list, pane get or pane
// process-info, or nil: finding a board types nothing.
func (f *findRunner) onlyReads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if len(c) >= 2 && c[0] == "pane" && (c[1] == "list" || c[1] == "get" || c[1] == "process-info") {
			continue
		}
		return c
	}
	return nil
}

func TestFindBoardPaneAdoptsHandStartedBoard(t *testing.T) {
	repo, other := t.TempDir(), t.TempDir()
	sub := repo + "/sub"
	mains := map[string]string{repo: repo, sub: repo, other: other, "relative/dir": repo}
	f := &findRunner{panes: []findPane{
		{id: "w1:p1", workspace: "w1", cwd: repo},
		{id: "w1:p2", workspace: "w1", cwd: repo},
		{id: "w1:p3", workspace: "w1", cwd: other, cmd: "anjir2 board"},
		{id: "w1:p5", workspace: "w1", cwd: repo, cmd: "anjir2 board", broken: true},
		{id: "w1:p6", workspace: "w1", cwd: repo, cmd: "vim board.md"},
		{id: "w1:p7", workspace: "w1", cwd: repo, cmd: "anjir2 board --repo " + other},
		{id: "w1:p8", workspace: "w1", cwd: repo, cmd: "anjir2 board --repo relative/dir"},
		{id: "w2:p1", workspace: "w2", cwd: repo, cmd: "anjir2 board"},
		{id: "w1:p4", workspace: "w1", cwd: sub, cmd: "/usr/local/bin/anjir2 board --repo=" + repo},
	}}
	res := &resolverMap{mains: mains}
	o := NewOwned(New(f), repo, res.resolve, nil)
	pane, ok := o.FindBoardPane(context.Background(), "w1:p1")
	if !ok || pane != "w1:p4" {
		t.Fatalf("FindBoardPane = %q, %v; want w1:p4, true (the board of this repo in the anchor's workspace)", pane, ok)
	}
	if c := f.onlyReads(); c != nil {
		t.Fatalf("FindBoardPane sent %v, want reads only", c)
	}
}

func TestFindBoardPaneNothingMatches(t *testing.T) {
	repo, other := t.TempDir(), t.TempDir()
	mains := map[string]string{repo: repo, other: other}
	panes := []findPane{
		{id: "w1:p1", workspace: "w1", cwd: repo, cmd: "anjir2 board"},
		{id: "w1:p2", workspace: "w1", cwd: other, cmd: "anjir2 board"},
		{id: "w1:p3", workspace: "w1", cwd: repo},
		{id: "w1:p4", workspace: "w1", cwd: repo, cmd: "less anjir2 board"},
		{id: "w2:p1", workspace: "w2", cwd: repo, cmd: "anjir2 board"},
	}
	crowded := []findPane{{id: "w1:p1", workspace: "w1", cwd: repo}}
	for i := 0; i < boardScanMaxPanes; i++ {
		crowded = append(crowded, findPane{id: fmt.Sprintf("w1:s%d", i), workspace: "w1", cwd: repo})
	}
	crowded = append(crowded, findPane{id: "w1:late", workspace: "w1", cwd: repo, cmd: "anjir2 board"})
	for _, tt := range []struct {
		name    string
		anchor  string
		panes   []findPane
		list    string
		listErr error
	}{
		{"empty anchor", "", panes, "", nil},
		{"pane list fails", "w1:p1", panes, "", errors.New("herdr down")},
		{"reply not JSON", "w1:p1", panes, "not json", nil},
		{"anchor not listed", "w9:p1", panes, "", nil},
		{"only the anchor, another repo's board, a shell and a lookalike", "w1:p1", panes, "", nil},
		{"the board comes after the pane cap", "w1:p1", crowded, "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &findRunner{panes: tt.panes, list: tt.list, listErr: tt.listErr}
			res := &resolverMap{mains: mains}
			o := NewOwned(New(f), repo, res.resolve, nil)
			if pane, ok := o.FindBoardPane(context.Background(), tt.anchor); ok || pane != "" {
				t.Fatalf("FindBoardPane = %q, %v; want \"\", false", pane, ok)
			}
			if c := f.onlyReads(); c != nil {
				t.Fatalf("FindBoardPane sent %v, want reads only", c)
			}
		})
	}
}

// TestFindBoardPaneGivesUpAtTheBudget: a git lookup that hangs (it takes no
// context) does not hold the caller past the scan budget.
func TestFindBoardPaneGivesUpAtTheBudget(t *testing.T) {
	saved := boardScanBudget
	boardScanBudget = 50 * time.Millisecond
	t.Cleanup(func() { boardScanBudget = saved })
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	f := &findRunner{panes: []findPane{
		{id: "w1:p1", workspace: "w1", cwd: "/repo"},
		{id: "w1:p2", workspace: "w1", cwd: "/repo", cmd: "anjir2 board"},
	}}
	hang := func(dir string) (string, error) {
		<-release
		return dir, nil
	}
	o := NewOwned(New(f), "/repo", hang, nil)
	start := time.Now()
	pane, ok := o.FindBoardPane(context.Background(), "w1:p1")
	if ok || pane != "" {
		t.Fatalf("FindBoardPane = %q, %v; want \"\", false when the budget runs out", pane, ok)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("FindBoardPane took %v, want it to stop at the 50ms budget", d)
	}
}

func TestOwnsOtherRepoIsTyped(t *testing.T) {
	repo, other0 := t.TempDir(), t.TempDir()
	o, _, _, _ := ownedFixture(t, repo, other0, map[string]string{repo: repo, other0: other0})
	err := o.Owns(context.Background(), "p9")
	var other *OtherRepoError
	if !errors.As(err, &other) {
		t.Fatalf("Owns of another repo's pane = %v, want an *OtherRepoError", err)
	}
	if other.Pane != "p9" || other.Got != other0 || other.Want != repo {
		t.Fatalf("OtherRepoError = %+v, want pane p9, got %s, want %s", *other, other0, repo)
	}
	if want := "pane owner: pane p9 is in " + other0 + ", not in repo " + repo; err.Error() != want {
		t.Fatalf("Owns error = %q, want %q", err.Error(), want)
	}
	if err := o.Owns(context.Background(), ""); errors.As(err, &other) {
		t.Fatalf("Owns of an empty pane = %v, want an error that is not *OtherRepoError", err)
	}
}
