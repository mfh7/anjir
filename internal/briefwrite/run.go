package briefwrite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
)

// role is the run role of a brief-writing call, and the name of the seat that
// fills it. The step that starts the run gives it this role.
const role = "brief-writer"

// Lane is where the brief-writer seat runs: its harness, model, effort and the
// actor name the ledger records.
type Lane struct {
	Harness string
	Model   string
	Effort  string
	Actor   string
}

// PromptSeat is the brief-writer seat as the prompt builder needs it. The
// caller fills it, because it cannot name the prompt package's own seat type.
type PromptSeat struct {
	Position string
	Duties   string
	Profile  string
	TextRule string
}

// Result is the outcome of one brief-writing call: the task id, and, once the
// later steps fill them, the output path, its sha256 and its size in bytes.
type Result struct {
	ID    string
	Out   string
	SHA   string
	Bytes int
}

// Run runs one brief-writing call after the caller parsed the arguments, read
// and refused the input, and passed its own CheckOut.
//
// It takes the output lock before anything else, so a second call on one output
// refuses even when both calls already passed CheckOut. Under the lock it checks
// the output again, and in fix mode it checks that the brief still holds the
// bytes the caller read, so a second fix on one brief cannot overwrite the first
// from stale input. Then it creates the task row, records the task id on the
// lock and sets the task to working.
//
// This part ends at that row: the steps from the branch to the dispatch, the
// report wait and the stops come later. Run records no OK, opens no decision
// and launches no run.
func Run(ctx context.Context, d Deps, repo string, lane Lane, seat PromptSeat, rules string, req Request, in Inputs) (res Result, err error) {
	held, err := lock.Take(req.Out)
	if err != nil {
		return Result{}, err
	}
	defer func() {
		if releaseErr := held.Release(); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()

	// The caller's CheckOut can be stale: another call may have moved its
	// output between that check and the lock. This one wins the lock and sees
	// the output, so a refusal here leaves the output as it was.
	if err := CheckOut(req); err != nil {
		return Result{}, err
	}

	if req.Mode == ModeFix {
		sha, err := FileSHA256(req.Brief)
		if err != nil {
			return Result{}, err
		}
		if sha != sum([]byte(in.Brief)) {
			return Result{}, fmt.Errorf("brief write: the brief %s changed after it was read; call brief write again", req.Brief)
		}
	}

	id, err := d.Ledger.NewTask("brief write: "+filepath.Base(inputPath(req)), "one-shot", "")
	if err != nil {
		return Result{}, err
	}
	if err := held.SetTask(id); err != nil {
		return Result{ID: id}, err
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return Result{ID: id}, err
	}
	return Result{ID: id}, nil
}

// inputPath is the file a call reads: the design note of new mode, the brief of
// fix mode. It names the task, and the prompt quotes it.
func inputPath(req Request) string {
	if req.Mode == ModeFix {
		return req.Brief
	}
	return req.From
}
