package flow

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// checkpoint is the payload of a checkpoint event: one finished stage of a
// task, so a later continue can pick up after it. ReportID is the ledger id of
// the report or verdict event of the stage, 0 when the stage has none.
type checkpoint struct {
	Stage    string `json:"stage"`
	SHA      string `json:"sha"`
	ReportID int64  `json:"report_id,omitempty"`
	Harness  string `json:"harness,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	FixUsed  bool   `json:"fix_used"`
}

// writeCheckpoint records cp as the task's next checkpoint, with the branch
// tip and FixUsed from the runs ledger; a writer run after the first is a fix.
func (d Deps) writeCheckpoint(id, dir, branch string, cp checkpoint) error {
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return fmt.Errorf("read the runs for the %s checkpoint: %w", cp.Stage, err)
	}
	cp.FixUsed = fixRoundUsed(d.roles().Writer, runs)
	sha, err := d.Git.Head(dir, branch)
	if err != nil {
		return fmt.Errorf("read the branch tip for the %s checkpoint: %w", cp.Stage, err)
	}
	cp.SHA = sha
	line, err := json.Marshal(cp)
	if err != nil {
		return fmt.Errorf("encode the %s checkpoint: %w", cp.Stage, err)
	}
	if err := d.Ledger.AddEvent(id, "checkpoint", string(line)); err != nil {
		return fmt.Errorf("record the %s checkpoint: %w", cp.Stage, err)
	}
	return nil
}

// fixRoundUsed reports whether runs holds a writer run after the first one: a
// fix, and also a relaunched writer, which errs toward granting no second fix.
func fixRoundUsed(writerRole string, runs []ledger.Run) bool {
	seen := false
	for _, run := range runs {
		if run.Role != writerRole {
			continue
		}
		if seen {
			return true
		}
		seen = true
	}
	return false
}

// refreshOnStop appends the last checkpoint again with FixUsed from the runs
// ledger, so a stop after or inside a fix keeps the used round visible.
func (d Deps) refreshOnStop(id, dir, branch string, cause error) error {
	cp, ok, err := lastCheckpoint(d.Ledger, id)
	if err != nil || !ok {
		return errors.Join(cause, err)
	}
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return errors.Join(cause, outside(fmt.Errorf("read the runs for the %s checkpoint: %w", cp.Stage, err)))
	}
	if !fixRoundUsed(d.roles().Writer, runs) {
		return cause
	}
	if err := d.writeCheckpoint(id, dir, branch, cp); err != nil {
		return errors.Join(cause, outside(err))
	}
	return cause
}

// lastCheckpoint returns the last checkpoint of a task, if it has one.
func lastCheckpoint(l *ledger.Ledger, id string) (checkpoint, bool, error) {
	events, err := l.Events(id)
	if err != nil {
		return checkpoint{}, false, err
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if err := json.Unmarshal([]byte(events[i].Line), &cp); err != nil {
			return checkpoint{}, false, fmt.Errorf("read checkpoint %d of %s: %w", events[i].ID, id, err)
		}
		return cp, true, nil
	}
	return checkpoint{}, false, nil
}
