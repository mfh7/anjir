package board

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// StageState represents the state of a stage.
type StageState string

const (
	StateDone    StageState = "done"
	StateActive  StageState = "active"
	StateFailed  StageState = "failed"
	StateWaiting StageState = "waiting"
)

// NoteReady is the land stage's note of a task that waits as ready to apply:
// its change passed verification and waits for a clean checkout.
const NoteReady = "ready"

// NoteHeld is the land stage's note of a held task that waits for continue: its
// change passed verification and lands as a squash commit when continued.
const NoteHeld = "held"

// Stage represents a stage in the ticket workflow.
type Stage struct {
	Name  string
	State StageState
	Note  string
	// Start and End are the event times of the last run of this stage, zero
	// when the ledger gives none. A running stage has Start and no End; the
	// drawer computes the running time, the board stores no now.
	Start, End time.Time
}

// isRealEscalate reports whether an escalate event is real (not a dry-run).
// An escalate whose line, after strings.TrimSpace, ends with "[dry-run]" is ignored.
func isRealEscalate(ev ledger.Event) bool {
	if ev.Kind != "escalate" {
		return false
	}
	return !strings.HasSuffix(strings.TrimSpace(ev.Line), "[dry-run]")
}

// Stages derives the stage list for a ticket from its tier, status, and events.
// Events should be in ID order (oldest first).
func Stages(tier, status string, events []ledger.Event) []Stage {
	var stages []Stage

	// Build stage list based on tier
	switch tier {
	case "one-shot":
		stages = []Stage{
			{Name: "write", State: StateWaiting},
			{Name: "test", State: StateWaiting},
			{Name: "land", State: StateWaiting},
		}
	case "reviewed":
		stages = []Stage{
			{Name: "write", State: StateWaiting},
			{Name: "test", State: StateWaiting},
			{Name: "review", State: StateWaiting},
			{Name: "land", State: StateWaiting},
		}
	case "spec":
		stages = []Stage{
			{Name: "plan", State: StateWaiting},
			{Name: "children", State: StateWaiting},
			{Name: "land", State: StateWaiting},
		}
	default:
		// Unknown tier: return empty stages
		return []Stage{}
	}

	// Find last REAL escalate event index (ignore dry-run)
	escalateIndex := -1
	for i, ev := range events {
		if isRealEscalate(ev) {
			escalateIndex = i
		}
	}

	// Track state while processing events
	var writeDone, testDecided bool
	var fixTestActive, fixTestDone bool
	var fixReviewActive, fixReviewDone bool
	var childrenStarted, childrenFinished int
	var childrenFailed bool

	// Determine if we should stop at escalate based on status
	stopAtEscalate := status == "stopped" || status == "closed"

	for i, ev := range events {
		// Check if we're past the last real escalate and should stop
		if stopAtEscalate && escalateIndex >= 0 && i > escalateIndex {
			continue
		}
		at := parseTime(ev.Time)

		switch ev.Kind {
		case "dispatch":
			// Write stage: worker or resume keeps write active
			if strings.HasPrefix(ev.Line, "worker ") || strings.HasPrefix(ev.Line, "resume: ") {
				if !writeDone {
					setStageState(stages, "write", StateActive)
					startStage(stages, "write", at)
				}
			}
			// Review stage
			if strings.HasPrefix(ev.Line, "reviewer ") {
				setStageState(stages, "review", StateActive)
				startStage(stages, "review", at)
			}
			// Land stage: an apply onto the main checkout is running. The
			// "apply: writing onto " line and the lines that send a task back to
			// ready do not start it.
			if strings.HasPrefix(ev.Line, "apply: onto ") {
				setStageState(stages, "land", StateActive)
				startStage(stages, "land", at)
			}
			// Fix after test
			if strings.HasPrefix(ev.Line, "fix: re-prompted the worker with the failing test output") {
				fixTestActive = true
				fixTestDone = false
				if !hasStage(stages, "fix") {
					stages = insertStageAfter(stages, "test", Stage{Name: "fix", State: StateActive})
				} else {
					setStageState(stages, "fix", StateActive)
				}
				startStage(stages, "fix", at)
			}
			// Fix after review
			if strings.HasPrefix(ev.Line, "fix: re-prompted the worker with the review findings") {
				fixReviewActive = true
				fixReviewDone = false
				if !hasStage(stages, "fix") {
					stages = insertStageAfter(stages, "review", Stage{Name: "fix", State: StateActive})
				} else {
					setStageState(stages, "fix", StateActive)
				}
				startStage(stages, "fix", at)
			}
			// Verify stage
			if strings.HasPrefix(ev.Line, "verification reviewer ") {
				if !hasStage(stages, "verify") {
					// Insert after fix if exists, else after review
					if hasStage(stages, "fix") {
						stages = insertStageAfter(stages, "fix", Stage{Name: "verify", State: StateActive})
					} else {
						stages = insertStageAfter(stages, "review", Stage{Name: "verify", State: StateActive})
					}
				} else {
					setStageState(stages, "verify", StateActive)
				}
				startStage(stages, "verify", at)
			}
			// Plan stage (spec tier)
			if strings.HasPrefix(ev.Line, "plan: ") {
				setStageState(stages, "plan", StateDone)
				setStageNote(stages, "plan", strings.TrimPrefix(ev.Line, "plan: "))
			}
			// Children tracking (spec tier)
			if strings.HasPrefix(ev.Line, "child ") {
				childrenStarted++
				setStageState(stages, "children", StateActive)
			}
			// Not run (spec tier - marks children as failed)
			if strings.HasPrefix(ev.Line, "not run: ") {
				childrenFailed = true
			}

		case "report":
			// Write done (first report after worker dispatch), and the test
			// starts on it.
			if !writeDone {
				writeDone = true
				setStageState(stages, "write", StateDone)
				endStage(stages, "write", at)
				startStage(stages, "test", at)
			}
			// Fix done (after fix dispatch), and the test runs again on it.
			if fixTestActive && !fixTestDone {
				fixTestDone = true
				setStageState(stages, "fix", StateDone)
				endStage(stages, "fix", at)
				startStage(stages, "test", at)
			}
			if fixReviewActive && !fixReviewDone {
				fixReviewDone = true
				setStageState(stages, "fix", StateDone)
				endStage(stages, "fix", at)
				startStage(stages, "test", at)
			}
			// Children done (spec tier)
			if strings.HasPrefix(ev.Line, "child ") && strings.HasSuffix(ev.Line, " done") {
				childrenFinished++
				note := fmt.Sprintf("%d/%d", childrenFinished, childrenStarted)
				setStageNote(stages, "children", note)
				if childrenFinished == childrenStarted && childrenStarted > 0 && !childrenFailed {
					setStageState(stages, "children", StateDone)
				}
			}
			// Children stopped (spec tier)
			if strings.HasPrefix(ev.Line, "child ") && strings.Contains(ev.Line, " stopped") {
				childrenFailed = true
				setStageState(stages, "children", StateFailed)
			}

		case "test":
			testDecided = true
			if strings.HasPrefix(ev.Line, "pass:") {
				setStageState(stages, "test", StateDone)
				endStage(stages, "test", at)
			} else if strings.HasPrefix(ev.Line, "fail:") || strings.HasPrefix(ev.Line, "scope: fail:") {
				setStageState(stages, "test", StateFailed)
				endStage(stages, "test", at)
			}

		case "verdict":
			// Review done
			if strings.HasPrefix(ev.Line, "VERDICT: OK") {
				setStageState(stages, "review", StateDone)
				setStageNote(stages, "review", "ok")
				endStage(stages, "review", at)
			} else if strings.HasPrefix(ev.Line, "VERDICT: blocking") {
				setStageState(stages, "review", StateDone)
				setStageNote(stages, "review", "blocking")
				endStage(stages, "review", at)
			}
			// Verify done
			if strings.HasPrefix(ev.Line, "verify: VERDICT: OK") {
				setStageState(stages, "verify", StateDone)
				endStage(stages, "verify", at)
			} else if strings.HasPrefix(ev.Line, "verify: VERDICT: blocking") {
				setStageState(stages, "verify", StateFailed)
				endStage(stages, "verify", at)
			}

		case "merge":
			if strings.HasPrefix(ev.Line, "landed ") {
				setStageState(stages, "land", StateDone)
				endStage(stages, "land", at)
			}
			// An applied task's land ends here too; its state comes from the
			// status, as before.
			if strings.HasPrefix(ev.Line, "applied ") {
				endStage(stages, "land", at)
			}
		}
	}

	// Handle status done: all stages done
	if status == "done" {
		for j := range stages {
			stages[j].State = StateDone
		}
	}

	// Handle status ready: the land stage waits, ready to apply or held,
	// whatever an earlier apply line gave it, and holds no time. The newest
	// ready line decides the note.
	if status == "ready" {
		note := NoteReady
		if strings.HasPrefix(newestReadyLine(events), heldReadyPrefix) {
			note = NoteHeld
		}
		setStageState(stages, "land", StateWaiting)
		setStageNote(stages, "land", note)
		for j := range stages {
			if stages[j].Name == "land" {
				stages[j].Start, stages[j].End = time.Time{}, time.Time{}
				break
			}
		}
	}

	// Set test to active if write is done and test not decided
	if writeDone && !testDecided {
		for j := range stages {
			if stages[j].Name == "test" && stages[j].State == StateWaiting {
				stages[j].State = StateActive
				break
			}
		}
	}

	// Handle escalate: when status is stopped or closed, first active stage becomes failed
	if escalateIndex >= 0 && stopAtEscalate {
		for j := range stages {
			if stages[j].State == StateActive {
				stages[j].State = StateFailed
				break
			}
		}
	}

	// Handle close event: first active stage becomes failed (existing behavior)
	for _, ev := range events {
		if ev.Kind == "close" {
			for j := range stages {
				if stages[j].State == StateActive {
					stages[j].State = StateFailed
					break
				}
			}
			break
		}
	}

	// Handle status stopped without escalate or close: first active stage becomes failed
	if status == "stopped" && escalateIndex < 0 {
		hasClose := false
		for _, ev := range events {
			if ev.Kind == "close" {
				hasClose = true
				break
			}
		}
		if !hasClose {
			for j := range stages {
				if stages[j].State == StateActive {
					stages[j].State = StateFailed
					break
				}
			}
		}
	}

	// Set children note for spec tier
	if tier == "spec" {
		for j := range stages {
			if stages[j].Name == "children" && stages[j].State == StateActive {
				stages[j].Note = fmt.Sprintf("%d/%d", childrenFinished, childrenStarted)
				break
			}
		}
	}

	return stages
}

func hasStage(stages []Stage, name string) bool {
	for _, s := range stages {
		if s.Name == name {
			return true
		}
	}
	return false
}

// startStage starts a stage at at. A stage that already runs keeps its first
// start; one that had ended runs again from at, so a cell shows the last run
// of the stage and never a span over the stages between.
func startStage(stages []Stage, name string, at time.Time) {
	for j := range stages {
		if stages[j].Name != name {
			continue
		}
		if stages[j].Start.IsZero() || !stages[j].End.IsZero() {
			stages[j].Start = at
		}
		stages[j].End = time.Time{}
		return
	}
}

// endStage ends a stage at at.
func endStage(stages []Stage, name string, at time.Time) {
	for j := range stages {
		if stages[j].Name == name {
			stages[j].End = at
			return
		}
	}
}

func setStageState(stages []Stage, name string, state StageState) {
	for j := range stages {
		if stages[j].Name == name {
			stages[j].State = state
			break
		}
	}
}

func setStageNote(stages []Stage, name string, note string) {
	for j := range stages {
		if stages[j].Name == name {
			stages[j].Note = note
			break
		}
	}
}

func insertStageAfter(stages []Stage, afterName string, newStage Stage) []Stage {
	result := make([]Stage, 0, len(stages)+1)
	for j := range stages {
		result = append(result, stages[j])
		if stages[j].Name == afterName {
			result = append(result, newStage)
		}
	}
	return result
}

// CurrentStage returns the stage a ticket is at: the first active stage, else
// the first failed one, else the first waiting one, else the last stage. It
// reports false when the ticket has no stages.
func CurrentStage(stages []Stage) (Stage, bool) {
	if len(stages) == 0 {
		return Stage{}, false
	}
	for _, state := range []StageState{StateActive, StateFailed, StateWaiting} {
		for _, s := range stages {
			if s.State == state {
				return s, true
			}
		}
	}
	return stages[len(stages)-1], true
}

// ActiveStage returns the name of the first active or failed stage, and false if none.
func ActiveStage(stages []Stage) (string, bool) {
	for _, s := range stages {
		if s.State == StateActive || s.State == StateFailed {
			return s.Name, true
		}
	}
	return "", false
}
