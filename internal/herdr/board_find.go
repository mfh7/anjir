package herdr

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// boardScanBudget bounds the whole scan of FindBoardPane, herdr calls and git
// lookups alike; a variable so a test can shorten it.
var boardScanBudget = 2 * time.Second

// boardScanMaxPanes is how many panes of the anchor's workspace, after the
// anchor, FindBoardPane looks at; a board further down pane list is not found.
const boardScanMaxPanes = 16

// FindBoardPane returns a pane in the workspace of anchor that runs the board
// of this repository, such as a board started by hand that the ledger does not
// remember. A candidate's foreground process must be anjir2 (by base name)
// with "board" as its first argument in the POSIX form; in the Windows form a
// foreground process found that way counts too, and when the foreground is the
// pane's own shell, a process below shell_pid counts by the same strict rule.
// The pane's directory must belong to the repository (Owns), and a --repo
// argument found in the foreground or below the shell, when there is one, must
// be an absolute path of this repository. The first match in pane list order
// wins.
//
// Adopting a board is optional, so the scan never holds the caller up: it
// stops after boardScanBudget, and an expired budget, an empty anchor, a
// failed or unreadable pane list or an unlisted anchor return "", false. A
// candidate whose own reply fails or is unreadable is skipped. It only reads.
func (o *Owned) FindBoardPane(ctx context.Context, anchor string) (string, bool) {
	if anchor == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, boardScanBudget)
	defer cancel()
	type result struct {
		pane string
		ok   bool
	}
	// The scan runs apart so the budget also bounds the git lookups of the
	// owner check, which take no context; the buffered channel lets a late scan
	// finish without a reader.
	done := make(chan result, 1)
	go func() {
		pane, ok := o.scanBoardPane(ctx, anchor)
		done <- result{pane, ok}
	}()
	select {
	case r := <-done:
		return r.pane, r.ok
	case <-ctx.Done():
		return "", false
	}
}

// scanBoardPane is FindBoardPane without the budget.
func (o *Owned) scanBoardPane(ctx context.Context, anchor string) (string, bool) {
	out, err := o.Client.r.Run(ctx, "pane", "list")
	if err != nil {
		return "", false
	}
	var got struct {
		Result struct {
			Panes []struct {
				PaneID      string `json:"pane_id"`
				WorkspaceID string `json:"workspace_id"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return "", false
	}
	workspace := ""
	for _, p := range got.Result.Panes {
		if p.PaneID == anchor {
			workspace = p.WorkspaceID
			break
		}
	}
	if workspace == "" {
		return "", false
	}
	procs := &processList{client: o.Client}
	seen := 0
	for _, p := range got.Result.Panes {
		if p.PaneID == "" || p.PaneID == anchor || p.WorkspaceID != workspace {
			continue
		}
		if seen == boardScanMaxPanes || ctx.Err() != nil {
			return "", false
		}
		seen++
		if o.runsThisBoard(ctx, p.PaneID, procs) {
			return p.PaneID, true
		}
	}
	return "", false
}

// processList lists the machine's processes at most once for one scan of
// FindBoardPane, keeping the first result, error included.
type processList struct {
	client *Client
	done   bool
	procs  []proc.Proc
	err    error
}

// list returns the process list, asking the client's lister only the first
// time; a failed list is not tried again.
func (p *processList) list(ctx context.Context) ([]proc.Proc, error) {
	if !p.done {
		p.done = true
		p.procs, p.err = p.client.listProcs(ctx)
	}
	return p.procs, p.err
}

// runsThisBoard reports whether the pane's foreground process is the board of
// this repository in the POSIX form; in the Windows form a board below the
// pane's own shell counts too. Any failed or unreadable reply is false.
func (o *Owned) runsThisBoard(ctx context.Context, pane string, procs *processList) bool {
	out, err := o.Client.r.Run(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		return false
	}
	info, ok := parseBoardInfo(out)
	if !ok {
		return false
	}
	repoArg, found := foregroundBoard(info.Foreground, cmdline.System())
	if !found {
		if o.Client.form != runFormWindows {
			return false
		}
		if info.ShellPID <= 0 || !info.foregroundIsShell() {
			return false
		}
		all, err := procs.list(ctx)
		if err != nil {
			return false
		}
		repoArg, found = boardBelowShell(all, info.ShellPID)
	}
	if !found || o.Owns(ctx, pane) != nil {
		return false
	}
	if repoArg == "" {
		return true
	}
	if !filepath.IsAbs(repoArg) {
		return false
	}
	want, err := o.resolve(o.repo)
	if err != nil {
		return false
	}
	got, err := o.resolve(repoArg)
	if err != nil {
		return false
	}
	same, err := sameDir(got, want)
	return err == nil && same
}

// boardProcessReading reads a pane process-info reply and reports whether a
// foreground process is the board command under reading: argv, or the command
// line split with reading when herdr gives no argv, whose first word has the
// base name anjir2 and whose second word is "board". repoArg is its --repo
// value ("--repo X" or "--repo=X"), or "".
func boardProcessReading(out string, reading cmdline.Reading) (repoArg string, ok bool) {
	info, ok := parseBoardInfo(out)
	if !ok {
		return "", false
	}
	return foregroundBoard(info.Foreground, reading)
}

// foregroundBoard applies the strict board rule to the pane's foreground
// processes: the first one that is the board command gives its --repo value.
func foregroundBoard(procs []processRef, reading cmdline.Reading) (repoArg string, ok bool) {
	for _, p := range procs {
		argv := p.Argv
		if len(argv) == 0 {
			words, err := cmdline.Words(reading, p.Cmdline)
			if err != nil {
				continue
			}
			argv = words
		}
		if repo, isBoard := boardStrictArgv(argv, reading); isBoard {
			return repo, true
		}
	}
	return "", false
}

// boardStrictArgv applies the strict board rule to one command's words under
// reading: the program name is anjir2 and "board" is its first argument.
// repoArg is the first --repo value ("--repo X" or "--repo=X"), or "".
func boardStrictArgv(argv []string, reading cmdline.Reading) (repoArg string, ok bool) {
	if len(argv) < 2 || cmdline.ProgramName(reading, argv[0]) != "anjir2" || argv[1] != "board" {
		return "", false
	}
	for i, a := range argv[2:] {
		if v, cut := strings.CutPrefix(a, "--repo="); cut {
			return v, true
		}
		if a == "--repo" && i+3 < len(argv) {
			return argv[i+3], true
		}
	}
	return "", true
}
