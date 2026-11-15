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
	cp.FixUsed = fixRoundUsed(d.writerSeatOfTask(id), runs)
	sha, err := d.Git.Head(dir, branch)
	if err != nil {
		return fmt.Errorf("read the branch tip for the %s checkpoint: %w", cp.Stage, err)
	}
	cp.SHA = sha
	return d.appendCheckpoint(id, cp)
}

// appendCheckpoint records cp as it is, so a refresh can keep the SHA and
// report of the stage that finished.
func (d Deps) appendCheckpoint(id string, cp checkpoint) error {
	line, err := json.Marshal(cp)
	if err != nil {
		return fmt.Errorf("encode the %s checkpoint: %w", cp.Stage, err)
	}
	if err := d.Ledger.AddEvent(id, "checkpoint", string(line)); err != nil {
		return fmt.Errorf("record the %s checkpoint: %w", cp.Stage, err)
	}
	return nil
}

// fixRoundUsed reports whether runs holds a hand run of the writer seat or a
// later writer run: a fix, and also a relaunched writer, so no second fix.
func fixRoundUsed(writerRole string, runs []ledger.Run) bool {
	seen := false
	for _, run := range runs {
		if run.Origin == ledger.OriginHand {
			if run.Role == writerRole {
				return true
			}
			continue
		}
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

// refreshOnStop re-appends the last checkpoint as it was stored, with FixUsed
// on when the runs ledger holds a fix, so a stop inside a fix keeps the round
// visible without naming the unfinished fix's commit.
func (d Deps) refreshOnStop(id string, cause error) error {
	cp, ok, err := lastCheckpoint(d.Ledger, id)
	if err != nil || !ok {
		return errors.Join(cause, err)
	}
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return errors.Join(cause, outside(fmt.Errorf("read the runs for the %s checkpoint: %w", cp.Stage, err)))
	}
	if !fixRoundUsed(d.writerSeatOfTask(id), runs) {
		return cause
	}
	cp.FixUsed = true
	if err := d.appendCheckpoint(id, cp); err != nil {
		return errors.Join(cause, outside(err))
	}
	return cause
}

// writerSeatOfTask is the writer seat the stored request names, else the role.
func (d Deps) writerSeatOfTask(id string) string {
	encoded, _, ok, err := d.Ledger.TaskRequest(id)
	if err == nil && ok && encoded != "" {
		var r Request
		if json.Unmarshal([]byte(encoded), &r) == nil && r.Seat != "" {
			return r.Seat
		}
	}
	return d.roles().Writer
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
