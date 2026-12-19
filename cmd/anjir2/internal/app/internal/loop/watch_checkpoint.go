package loop

import (
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/report"
)

// defaultCheckpoint is the checkpoint interval when Checkpoint is unset.
const defaultCheckpoint = 30 * time.Minute

// checkpointState is the loop's memory of one run between checkpoints: when it
// last checked and the LastOutput it saw then.
type checkpointState struct {
	at     time.Time
	output time.Time
}

// checkpointUpdate is one run's checkpoint verdict. It is committed only after
// the executor succeeded, so a failed tick does not advance the timer and lose
// the escalation for another interval.
type checkpointUpdate struct {
	runID  int64
	at     time.Time
	output time.Time
	task   string
	row    string // empty when the run only starts its timer
}

// checkpointInterval returns the effective checkpoint interval.
func (l *Loop) checkpointInterval() time.Duration {
	if l.Checkpoint > 0 {
		return l.Checkpoint
	}
	return defaultCheckpoint
}

// checkpoint applies the checkpoint rule to every running run and returns the
// escalate actions it adds to this tick plus the verdicts to commit once the
// executor succeeded. It writes no row itself: commitCheckpoint does, after
// the executor, so a failed tick leaves no half-applied verdict.
//
// The checkpoint is separate from the stall rule: it asks whether a run made
// any progress since the last checkpoint, not whether it was quiet for the
// stall bound. A run seen for the first time starts its timer now, so it never
// stalls immediately. A run whose history or source is unknown, that is
// waiting for its review, or whose pane waits on a provider error (GitHub #60)
// gets no checkpoint verdict.
func (l *Loop) checkpoint(now time.Time, runs []watchdog.Run) ([]watchdog.Action, []checkpointUpdate, error) {
	var actions []watchdog.Action
	var updates []checkpointUpdate
	live := make(map[int64]bool, len(runs))
	for _, run := range runs {
		live[run.RunID] = true
		if run.HistoryUnavailable || run.SourceError || run.ProviderError != "" {
			continue
		}
		if report.WaitingForReview(run.ReportFiled, run.ReviewerActive) {
			continue
		}
		// An unknown LastOutput cannot prove progress or its absence.
		if run.LastOutput.IsZero() {
			continue
		}
		st := l.checkpoints[run.RunID]
		if st == nil {
			updates = append(updates, checkpointUpdate{runID: run.RunID, at: now, output: run.LastOutput})
			continue
		}
		if now.Sub(st.at) < l.checkpointInterval() {
			continue
		}
		upd := checkpointUpdate{runID: run.RunID, at: now, output: run.LastOutput, task: run.Task}
		// The row carries the run marker, so the escalate dedupe can tell the
		// progress of this run from the progress of a run that reuses the pane.
		if run.LastOutput.After(st.output) {
			upd.row = withMarkers(fmt.Sprintf("checkpoint %s: progressed", run.Pane), run.RunID, false)
		} else {
			d := now.Sub(st.output)
			upd.row = withMarkers(fmt.Sprintf("checkpoint %s: no progress for %s", run.Pane, formatDuration(d)), run.RunID, false)
			actions = append(actions, watchdog.Action{
				Kind:   "escalate",
				Task:   run.Task,
				Pane:   run.Pane,
				RunID:  run.RunID,
				Reason: "no progress for 30 minutes (checkpoint)",
			})
		}
		updates = append(updates, upd)
	}
	// Forget runs that are no longer running, so the map cannot grow forever.
	for id := range l.checkpoints {
		if !live[id] {
			delete(l.checkpoints, id)
		}
	}
	return actions, updates, nil
}

// commitCheckpoint writes the checkpoint rows and advances the timers. It runs
// only after the executor succeeded, so a failed tick keeps the pending
// verdict and the next tick retries it.
func (l *Loop) commitCheckpoint(updates []checkpointUpdate) error {
	for _, upd := range updates {
		if upd.row != "" {
			if err := l.record(upd.task, "watchdog", upd.row); err != nil {
				return err
			}
		}
		l.checkpoints[upd.runID] = &checkpointState{at: upd.at, output: upd.output}
	}
	return nil
}

// record writes one ledger row when a recorder is wired in.
func (l *Loop) record(task, kind, line string) error {
	if l.Recorder == nil {
		return nil
	}
	return l.Recorder.AddEvent(task, kind, line)
}
