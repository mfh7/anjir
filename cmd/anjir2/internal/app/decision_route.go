package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// RouteEventKind is the event a decision with --task records on the stopped
// task it routes; the board moves a stopped task whose newest event is one
// out of NEEDS YOU.
const RouteEventKind = "route"

// AddDecisionForTask records an answered decision and links it to the stopped
// task it routes: one route event on the task, "D-<id>: <answer on one line>".
// The task must exist and be stopped before anything is written; a refused
// task records no decision. The event is written after the decision; a failed
// write leaves the decision unlinked, and the error says so.
func (a *App) AddDecisionForTask(repo, question, answer, by, why, task string) (int64, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	t, err := l.Task(task)
	if err != nil {
		if errors.Is(err, ledger.ErrTaskNotFound) {
			return 0, fmt.Errorf("--task %s: unknown task", task)
		}
		return 0, err
	}
	if t.Status != "stopped" {
		return 0, fmt.Errorf("--task %s: the task is %s, not stopped", task, t.Status)
	}
	id, err := l.AddDecision(question, answer, by, why)
	if err != nil {
		return 0, err
	}
	if err := l.AddEvent(task, RouteEventKind, routeLine(id, answer)); err != nil {
		return 0, fmt.Errorf("D-%d is recorded but not linked to %s: %w", id, task, err)
	}
	return id, nil
}

// routeLine is the route event's line.
func routeLine(id int64, answer string) string {
	return fmt.Sprintf("D-%d: %s", id, strings.Join(strings.Fields(answer), " "))
}
