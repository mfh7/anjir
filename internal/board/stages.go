package board

import (
	"fmt"
	"strings"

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

// Stage represents a stage in the ticket workflow.
type Stage struct {
	Name  string
	State StageState
	Note  string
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

		switch ev.Kind {
		case "dispatch":
			// Write stage: worker or resume keeps write active
			if strings.HasPrefix(ev.Line, "worker ") || strings.HasPrefix(ev.Line, "resume: ") {
				if !writeDone {
					setStageState(stages, "write", StateActive)
				}
			}
			// Review stage
			if strings.HasPrefix(ev.Line, "reviewer ") {
				setStageState(stages, "review", StateActive)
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
			// Write done (first report after worker dispatch)
			if !writeDone {
				writeDone = true
				setStageState(stages, "write", StateDone)
			}
			// Fix done (after fix dispatch)
			if fixTestActive && !fixTestDone {
				fixTestDone = true
				setStageState(stages, "fix", StateDone)
			}
			if fixReviewActive && !fixReviewDone {
				fixReviewDone = true
				setStageState(stages, "fix", StateDone)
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
			} else if strings.HasPrefix(ev.Line, "fail:") || strings.HasPrefix(ev.Line, "scope: fail:") {
				setStageState(stages, "test", StateFailed)
			}

		case "verdict":
			// Review done
			if strings.HasPrefix(ev.Line, "VERDICT: OK") {
				setStageState(stages, "review", StateDone)
				setStageNote(stages, "review", "ok")
			} else if strings.HasPrefix(ev.Line, "VERDICT: blocking") {
				setStageState(stages, "review", StateDone)
				setStageNote(stages, "review", "blocking")
			}
			// Verify done
			if strings.HasPrefix(ev.Line, "verify: VERDICT: OK") {
				setStageState(stages, "verify", StateDone)
			} else if strings.HasPrefix(ev.Line, "verify: VERDICT: blocking") {
				setStageState(stages, "verify", StateFailed)
			}

		case "merge":
			if strings.HasPrefix(ev.Line, "landed ") {
				setStageState(stages, "land", StateDone)
			}
		}
	}

	// Handle status done: all stages done
	if status == "done" {
		for j := range stages {
			stages[j].State = StateDone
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
