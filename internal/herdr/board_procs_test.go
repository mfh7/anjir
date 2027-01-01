package herdr

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// boardProcPane is one pane of boardProcRunner: its workspace, cwd and the
// reply to pane process-info (or the error it returns).
type boardProcPane struct {
	workspace string
	cwd       string
	info      string
	infoErr   error
}

// boardProcRunner answers the herdr reads of the Windows board tests: pane
// list, pane get, pane layout and pane process-info. It records every call.
type boardProcRunner struct {
	mu     sync.Mutex
	panes  map[string]boardProcPane
	order  []string
	layout string
	calls  [][]string
}

func (f *boardProcRunner) Run(_ context.Context, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	f.mu.Unlock()
	switch {
	case len(args) >= 2 && args[0] == "pane" && args[1] == "layout":
		if f.layout != "" {
			return f.layout, nil
		}
		return `{"result":{"layout":{"panes":[]}}}`, nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "list":
		ids := f.order
		if len(ids) == 0 {
			for id := range f.panes {
				ids = append(ids, id)
			}
			sort.Strings(ids)
		}
		var rows []string
		for _, id := range ids {
			p := f.panes[id]
			ws := p.workspace
			if ws == "" {
				ws = "w1"
			}
			rows = append(rows, fmt.Sprintf(`{"pane_id":%q,"workspace_id":%q}`, id, ws))
		}
		return `{"result":{"panes":[` + strings.Join(rows, ",") + `]}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		p, ok := f.panes[args[2]]
		if !ok {
			return "", errors.New("pane_not_found")
		}
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q}}}`, args[2], p.cwd), nil
	case len(args) >= 4 && args[0] == "pane" && args[1] == "process-info":
		p, ok := f.panes[args[3]]
		if !ok {
			return "", errors.New("pane_not_found")
		}
		if p.infoErr != nil {
			return "", p.infoErr
		}
		if p.info == "" {
			return "", errors.New("no process-info reply in the test runner")
		}
		return p.info, nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// processInfoCalls counts the pane process-info calls the runner saw.
func (f *boardProcRunner) processInfoCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if len(c) >= 2 && c[0] == "pane" && c[1] == "process-info" {
			n++
		}
	}
	return n
}

// shellInfo is a process-info reply for a plain shell: shell_pid and its own
// shell pid in foreground_processes, as herdr sends it.
func shellInfo(shellPID int) string {
	return fmt.Sprintf(`{"result":{"process_info":{"shell_pid":%d,"foreground_processes":[{"pid":%d,"cmdline":"powershell.exe"}]}}}`, shellPID, shellPID)
}

// agentInfo is a process-info reply for a pane whose foreground is an agent
// with another pid than the pane's shell.
func agentInfo(shellPID, agentPID int) string {
	return fmt.Sprintf(`{"result":{"process_info":{"shell_pid":%d,"foreground_processes":[{"pid":%d,"cmdline":"claude --model sonnet"}]}}}`, shellPID, agentPID)
}

// noShellPIDInfo is a process-info reply with a foreground process but no
// shell_pid.
func noShellPIDInfo(fgPID int) string {
	return fmt.Sprintf(`{"result":{"process_info":{"foreground_processes":[{"pid":%d,"cmdline":"powershell.exe"}]}}}`, fgPID)
}

// boardProcsLayout is a tall worker column with a top pane and the pane under
// it, enough for roomForSecondBoard to pass its row check.
const boardProcsLayout = `{"result":{"layout":{"panes":[` +
	`{"pane_id":"w1:pT","rect":{"x":60,"y":0,"width":40,"height":30}},` +
	`{"pane_id":"w1:pB","rect":{"x":60,"y":30,"width":40,"height":30}}]}}}`

// boardCommandLine builds a Windows command line for the board of repoArg.
func boardCommandLine(repoArg string) string {
	line := `"C:\Program Files\anjir2\anjir2.exe" board`
	if repoArg != "" {
		line += ` --repo "` + repoArg + `"`
	}
	return line
}

// windowsBoardClient returns a client in the Windows form whose lister calls
// count and returns procs and listErr.
func windowsBoardClient(f Runner, count *int, procs []proc.Proc, listErr error) *Client {
	c := New(f)
	c.form = runFormWindows
	c.lister = func(context.Context) ([]proc.Proc, error) {
		*count++
		return procs, listErr
	}
	return c
}

func boardProcsOwned(c *Client, repo string, mains map[string]string) *Owned {
	res := &resolverMap{mains: mains}
	return NewOwned(c, repo, res.resolve, nil)
}

// TestBoardBelowShellIsFound: in the Windows form a board directly below the
// pane's shell and one behind the PowerShell launcher are found by
// BoardPaneOpen and by FindBoardPane, also when it names this repository with
// --repo; a board naming another repository is not adopted.
func TestBoardBelowShellIsFound(t *testing.T) {
	repo, other := t.TempDir(), t.TempDir()
	mains := map[string]string{repo: repo, other: other}
	const shellPID = 100
	cases := []struct {
		name  string
		procs []proc.Proc
		repo  string
		adopt bool
	}{
		{
			"direct child",
			[]proc.Proc{
				{PID: 200, PPID: shellPID, Command: boardCommandLine(repo)},
			},
			repo, true,
		},
		{
			"behind powershell",
			[]proc.Proc{
				{PID: 150, PPID: shellPID, Command: `powershell.exe -NoProfile -File C:\Temp\anjir2-launch.ps1`},
				{PID: 200, PPID: 150, Command: boardCommandLine(repo)},
			},
			repo, true,
		},
		{
			"another repository",
			[]proc.Proc{
				{PID: 200, PPID: shellPID, Command: boardCommandLine(other)},
			},
			other, false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &boardProcRunner{
				panes: map[string]boardProcPane{
					"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
					"w1:pB": {workspace: "w1", cwd: repo, info: shellInfo(shellPID)},
				},
				order: []string{"w1:pA", "w1:pB"},
			}
			var lists int
			c := windowsBoardClient(f, &lists, tc.procs, nil)
			if !c.BoardPaneOpen(context.Background(), "w1:pB") {
				t.Fatalf("BoardPaneOpen = false, want true for a board below the shell")
			}
			o := boardProcsOwned(c, repo, mains)
			pane, ok := o.FindBoardPane(context.Background(), "w1:pA")
			if ok != tc.adopt || pane != map[bool]string{true: "w1:pB", false: ""}[tc.adopt] {
				t.Fatalf("FindBoardPane = %q, %v; want %q, %v", pane, ok, map[bool]string{true: "w1:pB", false: ""}[tc.adopt], tc.adopt)
			}
		})
	}
}

// TestBoardBelowShellNotABoard: processes below the shell that mention board
// but are not the board command are no board, a board below another pane's
// shell is no board for this pane, and an agent pane is no board even when it
// runs `anjir2.exe board --once` below its shell: no list is made and
// roomForSecondBoard does not refuse.
func TestBoardBelowShellNotABoard(t *testing.T) {
	repo := t.TempDir()
	mains := map[string]string{repo: repo}
	const shellPID = 100
	cases := []struct {
		name  string
		procs []proc.Proc
	}{
		{
			"empty shell",
			[]proc.Proc{
				{PID: shellPID, PPID: 1, Command: "powershell.exe"},
			},
		},
		{
			"board in a commit message",
			[]proc.Proc{
				{PID: 200, PPID: shellPID, Command: `git commit -m "fix board"`},
			},
		},
		{
			"board as a later word",
			[]proc.Proc{
				{PID: 200, PPID: shellPID, Command: `anjir2.exe run board`},
			},
		},
		{
			"board below another shell",
			[]proc.Proc{
				{PID: 900, PPID: 1, Command: "powershell.exe"},
				{PID: 200, PPID: 900, Command: `anjir2.exe board`},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &boardProcRunner{
				panes: map[string]boardProcPane{
					"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
					"w1:pB": {workspace: "w1", cwd: repo, info: shellInfo(shellPID)},
				},
				order: []string{"w1:pA", "w1:pB"},
			}
			var lists int
			c := windowsBoardClient(f, &lists, tc.procs, nil)
			if c.BoardPaneOpen(context.Background(), "w1:pB") {
				t.Fatalf("BoardPaneOpen = true, want false")
			}
			o := boardProcsOwned(c, repo, mains)
			if pane, ok := o.FindBoardPane(context.Background(), "w1:pA"); ok || pane != "" {
				t.Fatalf("FindBoardPane = %q, %v; want no board", pane, ok)
			}
			if lists == 0 {
				t.Errorf("the lister was not called for a plain shell")
			}
		})
	}

	t.Run("agent foreground", func(t *testing.T) {
		const agentPID = 4242
		procs := []proc.Proc{
			{PID: shellPID, PPID: 1, Command: "powershell.exe"},
			{PID: agentPID, PPID: shellPID, Command: `C:\Program Files\claude\claude.exe`},
			{PID: 200, PPID: agentPID, Command: `anjir2.exe board --once`},
		}
		f := &boardProcRunner{
			panes: map[string]boardProcPane{
				"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
				"w1:pB": {workspace: "w1", cwd: repo, info: agentInfo(shellPID, agentPID)},
			},
			order:  []string{"w1:pA", "w1:pB"},
			layout: boardProcsLayout,
		}
		var lists int
		c := windowsBoardClient(f, &lists, procs, nil)
		if c.BoardPaneOpen(context.Background(), "w1:pB") {
			t.Fatalf("BoardPaneOpen = true, want false for an agent pane")
		}
		o := boardProcsOwned(c, repo, mains)
		if pane, ok := o.FindBoardPane(context.Background(), "w1:pA"); ok || pane != "" {
			t.Fatalf("FindBoardPane = %q, %v; want no board for an agent pane", pane, ok)
		}
		if err := c.roomForSecondBoard(context.Background(), "w1:pT", 10); err != nil {
			t.Fatalf("roomForSecondBoard = %v, want no refusal for an agent pane", err)
		}
		if lists != 0 {
			t.Fatalf("the lister was called %d times for an agent pane, want 0", lists)
		}
	})
}

// TestBoardBelowShellNoList: a failed process list or a reply without
// shell_pid makes BoardPaneOpen and FindBoardPane answer no and
// roomForSecondBoard refuse; without shell_pid no list is made.
func TestBoardBelowShellNoList(t *testing.T) {
	repo := t.TempDir()
	mains := map[string]string{repo: repo}
	const shellPID = 100
	for _, tc := range []struct {
		name     string
		info     string
		listErr  error
		wantList int
	}{
		{"failed list", shellInfo(shellPID), errors.New("process snapshot failed"), 3},
		{"no shell_pid", noShellPIDInfo(shellPID), nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &boardProcRunner{
				panes: map[string]boardProcPane{
					"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
					"w1:pB": {workspace: "w1", cwd: repo, info: tc.info},
				},
				order:  []string{"w1:pA", "w1:pB"},
				layout: boardProcsLayout,
			}
			var lists int
			procs := []proc.Proc{{PID: 200, PPID: shellPID, Command: `anjir2.exe board`}}
			c := windowsBoardClient(f, &lists, procs, tc.listErr)
			if c.BoardPaneOpen(context.Background(), "w1:pB") {
				t.Fatalf("BoardPaneOpen = true, want false")
			}
			o := boardProcsOwned(c, repo, mains)
			if pane, ok := o.FindBoardPane(context.Background(), "w1:pA"); ok || pane != "" {
				t.Fatalf("FindBoardPane = %q, %v; want no board", pane, ok)
			}
			if err := c.roomForSecondBoard(context.Background(), "w1:pT", 10); err == nil {
				t.Fatalf("roomForSecondBoard = nil, want a refusal")
			}
			if lists != tc.wantList {
				t.Fatalf("lister calls = %d, want %d", lists, tc.wantList)
			}
		})
	}
}

// TestFindBoardPaneListsOnce: a scan over several panes calls the process
// lister once, and keeps the failure of a failed list so it is not called
// again for the next pane.
func TestFindBoardPaneListsOnce(t *testing.T) {
	repo := t.TempDir()
	mains := map[string]string{repo: repo}
	f := &boardProcRunner{
		panes: map[string]boardProcPane{
			"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
			"w1:pB": {workspace: "w1", cwd: repo, info: shellInfo(101)},
			"w1:pC": {workspace: "w1", cwd: repo, info: shellInfo(102)},
			"w1:pD": {workspace: "w1", cwd: repo, info: shellInfo(103)},
		},
		order: []string{"w1:pA", "w1:pB", "w1:pC", "w1:pD"},
	}
	procs := []proc.Proc{
		{PID: 300, PPID: 103, Command: `anjir2.exe board`},
	}
	var lists int
	c := windowsBoardClient(f, &lists, procs, nil)
	o := boardProcsOwned(c, repo, mains)
	pane, ok := o.FindBoardPane(context.Background(), "w1:pA")
	if !ok || pane != "w1:pD" {
		t.Fatalf("FindBoardPane = %q, %v; want w1:pD, true", pane, ok)
	}
	if lists != 1 {
		t.Fatalf("lister calls = %d, want 1 for the whole scan", lists)
	}
	if calls := f.processInfoCalls(); calls != 3 {
		t.Fatalf("process-info calls = %d, want 3 panes checked", calls)
	}

	failed := &boardProcRunner{
		panes: f.panes,
		order: f.order,
	}
	var failedLists int
	c2 := windowsBoardClient(failed, &failedLists, nil, errors.New("process snapshot failed"))
	o2 := boardProcsOwned(c2, repo, mains)
	if pane, ok := o2.FindBoardPane(context.Background(), "w1:pA"); ok || pane != "" {
		t.Fatalf("FindBoardPane with failed list = %q, %v; want no board", pane, ok)
	}
	if failedLists != 1 {
		t.Fatalf("lister calls with failed list = %d, want 1 for the whole scan", failedLists)
	}
	if calls := failed.processInfoCalls(); calls != 3 {
		t.Fatalf("process-info calls with failed list = %d, want 3 panes checked", calls)
	}
}

// TestBoardPOSIXFormMakesNoList: the POSIX form never calls the process
// lister, and New sets a lister on the client.
func TestBoardPOSIXFormMakesNoList(t *testing.T) {
	repo := t.TempDir()
	mains := map[string]string{repo: repo}
	f := &boardProcRunner{
		panes: map[string]boardProcPane{
			"w1:pA": {workspace: "w1", cwd: repo, info: shellInfo(999)},
			"w1:pB": {workspace: "w1", cwd: repo, info: shellInfo(100)},
		},
		order:  []string{"w1:pA", "w1:pB"},
		layout: boardProcsLayout,
	}
	c := New(f)
	if c.lister == nil {
		t.Fatalf("New left the process lister nil")
	}
	var lists int
	c.lister = func(context.Context) ([]proc.Proc, error) {
		lists++
		return nil, errors.New("the POSIX form must not list processes")
	}
	c.form = runFormPOSIX
	if c.BoardPaneOpen(context.Background(), "w1:pB") {
		t.Fatalf("BoardPaneOpen = true, want false for a plain shell")
	}
	o := boardProcsOwned(c, repo, mains)
	if pane, ok := o.FindBoardPane(context.Background(), "w1:pA"); ok || pane != "" {
		t.Fatalf("FindBoardPane = %q, %v; want no board", pane, ok)
	}
	if err := c.roomForSecondBoard(context.Background(), "w1:pT", 10); err != nil {
		t.Fatalf("roomForSecondBoard = %v, want no refusal", err)
	}
	if lists != 0 {
		t.Fatalf("lister calls = %d in the POSIX form, want 0", lists)
	}
}
