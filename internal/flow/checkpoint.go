package flow

import (
	"encoding/json"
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
// tip read from dir as its sha.
func (d Deps) writeCheckpoint(id, dir, branch string, cp checkpoint) error {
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
