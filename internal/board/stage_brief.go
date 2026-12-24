package board

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// NoteReused is the brief stage's note of a task that took the answered gaps of
// an earlier task's brief instead of a new round.
const NoteReused = "reused"

// briefStageName is the name of the brief stage. It is no stage of Stages: the
// grid shows the brief round in its own column.
const briefStageName = "brief"

// BriefStage builds a task's brief round from its events: the "brief-reviewer "
// dispatches, the "brief-writer " dispatch of a correction, and the "brief: "
// verdicts. It reports false, with the zero Stage, when the task has no brief
// event. Events are in ID order and the last brief event decides the state, so
// a later dispatch after a verdict runs the stage again. Times follow the last
// run of the stage, as every other stage's do.
func BriefStage(status string, events []ledger.Event) (Stage, bool) {
	stages := []Stage{{Name: briefStageName, State: StateWaiting}}
	seen := false

	for _, ev := range events {
		at := parseTime(ev.Time)
		switch ev.Kind {
		case "dispatch":
			// The brief reviewer's dispatch starts the round, and the brief-writer
			// dispatch of a correction starts it again after a blocking verdict.
			// A second dispatch while it runs keeps the first start. The
			// "seat brief-writer " dispatch of a brief-writing task is no brief
			// round.
			if strings.HasPrefix(ev.Line, "brief-reviewer ") || strings.HasPrefix(ev.Line, "brief-writer ") {
				seen = true
				setStageState(stages, briefStageName, StateActive)
				setStageNote(stages, briefStageName, "")
				startStage(stages, briefStageName, at)
			}

		case "verdict":
			switch {
			case ev.Line == "brief: OK":
				seen = true
				setStageState(stages, briefStageName, StateDone)
				setStageNote(stages, briefStageName, "")
				endStage(stages, briefStageName, at)
			case strings.HasPrefix(ev.Line, "brief: blocking: "):
				seen = true
				setStageState(stages, briefStageName, StateFailed)
				setStageNote(stages, briefStageName, "blocking")
				endStage(stages, briefStageName, at)
			case strings.HasPrefix(ev.Line, "brief: skipped"):
				// No reviewer on another model: no round ran, so the stage
				// starts and ends at the verdict.
				seen = true
				stages[0].State = StateDone
				stages[0].Note = "skipped"
				stages[0].Start, stages[0].End = at, at
			case strings.HasPrefix(ev.Line, "brief: gaps of ") && strings.HasSuffix(ev.Line, " answered"):
				// The task reused an earlier brief's answers; no round ran.
				seen = true
				stages[0].State = StateDone
				stages[0].Note = NoteReused
				stages[0].Start, stages[0].End = at, at
			}
		}
	}

	if !seen {
		return Stage{}, false
	}
	// A task stopped or closed during its brief round failed that round. The
	// state changes only: the stage keeps its start and has no end.
	if status == "stopped" || status == "closed" {
		if stages[0].State == StateActive {
			stages[0].State = StateFailed
		}
	}
	return stages[0], true
}
