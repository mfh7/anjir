package flow

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
// tip and FixUsed from the runs and events ledgers: a writer run that answers
// a failing gate or a blocking verdict used its fix round.
func (d Deps) writeCheckpoint(id, dir, branch string, cp checkpoint) error {
	runs, events, err := d.runsAndEvents(id)
	if err != nil {
		return fmt.Errorf("read the runs and events for the %s checkpoint: %w", cp.Stage, err)
	}
	seat := d.writerSeatOfTask(id)
	cp.FixUsed = gateFixUsed(seat, runs, events) || reviewFixUsed(seat, runs, events)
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

// gateFixUsed reports whether a run of the writer seat, flow or hand, started
// at or after a failing test event: the run answers that failure with the
// gate's one fix round. A run started before every failure (the first writer,
// a continue after an outside stop, a lane switch) uses no round.
func gateFixUsed(writerRole string, runs []ledger.Run, events []ledger.Event) bool {
	_, ok := gateFixRun(writerRole, runs, events)
	return ok
}

// reviewFixUsed reports whether a run of the writer seat, flow or hand,
// started at or after a blocking verdict: the run answers that review with the
// review's one fix round, or with the verification of the fix it made.
func reviewFixUsed(writerRole string, runs []ledger.Run, events []ledger.Event) bool {
	_, ok := reviewFixRun(writerRole, runs, events)
	return ok
}

// gateFixRun returns the newest run of the writer seat that started at or
// after a failing test event.
func gateFixRun(writerRole string, runs []ledger.Run, events []ledger.Event) (ledger.Run, bool) {
	return fixRun(writerRole, runs, events, gateFail)
}

// reviewFixRun returns the newest run of the writer seat that started at or
// after a blocking verdict, brief-round verdicts excepted.
func reviewFixRun(writerRole string, runs []ledger.Run, events []ledger.Event) (ledger.Run, bool) {
	return fixRun(writerRole, runs, events, reviewBlock)
}

// fixRun returns the run of the writer seat with the latest start that is at
// or after a failure event isFailure accepts. A run's start is cut to the
// second it began in for the compare with the failure, so a run that started
// in the same second as its failure counts as its fix: the fix of a fast stop
// begins in that second. Among runs that qualify, the one that began latest
// wins, so two runs in the same second pick the newer one. A time that cannot
// be read on either side skips that pair, so it does not count.
func fixRun(writerRole string, runs []ledger.Run, events []ledger.Event, isFailure func(ledger.Event) bool) (ledger.Run, bool) {
	var found ledger.Run
	var foundStart time.Time
	ok := false
	for _, run := range runs {
		if run.Role != writerRole {
			continue
		}
		start, err := time.Parse(time.RFC3339Nano, run.StartedAt)
		if err != nil {
			continue
		}
		for _, event := range events {
			if !isFailure(event) {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, event.Time)
			if err != nil {
				continue
			}
			if start.Truncate(time.Second).Before(at.Truncate(time.Second)) {
				continue
			}
			if !ok || start.After(foundStart) {
				found, foundStart, ok = run, start, true
			}
			break
		}
	}
	return found, ok
}

// gateFail reports whether event is a failing test of the gate: a plain test
// failure or a scope-only failure, which writes only "scope: fail: <paths>"
// and opens the same gate fix round.
func gateFail(event ledger.Event) bool {
	if event.Kind != "test" {
		return false
	}
	return strings.HasPrefix(event.Line, "fail: ") || strings.HasPrefix(event.Line, "scope: fail: ")
}

// reviewBlock reports whether event is a blocking verdict of the review or of
// the verification of a fix; a brief-round verdict never is.
func reviewBlock(event ledger.Event) bool {
	if event.Kind != "verdict" || strings.HasPrefix(event.Line, "brief:") {
		return false
	}
	return strings.HasPrefix(event.Line, "VERDICT: blocking") || strings.HasPrefix(event.Line, "verify: VERDICT: blocking")
}

// runsAndEvents reads the runs and events of a task, the two records a fix
// round is counted from.
func (d Deps) runsAndEvents(id string) ([]ledger.Run, []ledger.Event, error) {
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return nil, nil, err
	}
	events, err := d.Ledger.Events(id)
	if err != nil {
		return nil, nil, err
	}
	return runs, events, nil
}

// refreshOnStop re-appends the last checkpoint with FixUsed set to the rounds
// the runs and events compute, so a stop inside a fix keeps the round visible
// without naming the unfinished fix's commit, and a stored true that no
// failure backs (a legacy checkpoint of an older build) is cleared.
func (d Deps) refreshOnStop(id string, cause error) error {
	cp, ok, err := lastCheckpoint(d.Ledger, id)
	if err != nil || !ok {
		return errors.Join(cause, err)
	}
	runs, events, err := d.runsAndEvents(id)
	if err != nil {
		return errors.Join(cause, outside(fmt.Errorf("read the runs and events for the %s checkpoint: %w", cp.Stage, err)))
	}
	seat := d.writerSeatOfTask(id)
	used := gateFixUsed(seat, runs, events) || reviewFixUsed(seat, runs, events)
	if used == cp.FixUsed {
		return cause
	}
	cp.FixUsed = used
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
