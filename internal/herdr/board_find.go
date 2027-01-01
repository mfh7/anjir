package herdr

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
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
// with "board" as its first argument, its directory must belong to the
// repository (Owns), and a --repo argument, when there is one, must be an
// absolute path of this repository. The first match in pane list order wins.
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
	seen := 0
	for _, p := range got.Result.Panes {
		if p.PaneID == "" || p.PaneID == anchor || p.WorkspaceID != workspace {
			continue
		}
		if seen == boardScanMaxPanes || ctx.Err() != nil {
			return "", false
		}
		seen++
		if o.runsThisBoard(ctx, p.PaneID) {
			return p.PaneID, true
		}
	}
	return "", false
}

// runsThisBoard reports whether the pane's foreground process is the board of
// this repository; any failed or unreadable reply is false.
func (o *Owned) runsThisBoard(ctx context.Context, pane string) bool {
	out, err := o.Client.r.Run(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		return false
	}
	repoArg, ok := boardProcess(out)
	if !ok || o.Owns(ctx, pane) != nil {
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

// boardProcess reads a pane process-info reply and reports whether a
// foreground process is the board command: argv, or the command line split
// with the system's rules when herdr gives no argv, whose first word has the
// base name anjir2 and whose second word is "board". repoArg is its --repo
// value ("--repo X" or "--repo=X"), or "".
func boardProcess(out string) (repoArg string, ok bool) {
	return boardProcessReading(out, cmdline.System())
}

// boardProcessReading is boardProcess with an explicit command-line reading,
// so tests can pass the Windows reading anywhere.
func boardProcessReading(out string, reading cmdline.Reading) (repoArg string, ok bool) {
	var reply struct {
		Result struct {
			ProcessInfo struct {
				Foreground []processRef `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return "", false
	}
	for _, p := range reply.Result.ProcessInfo.Foreground {
		argv := p.Argv
		if len(argv) == 0 {
			words, err := cmdline.Words(reading, p.Cmdline)
			if err != nil {
				continue
			}
			argv = words
		}
		if len(argv) < 2 || cmdline.ProgramName(reading, argv[0]) != "anjir2" || argv[1] != "board" {
			continue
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
	return "", false
}
