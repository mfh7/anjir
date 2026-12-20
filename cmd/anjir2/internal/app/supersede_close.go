package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// supersededCause is the cause a landing records on each stopped task it
// replaces. It is not one of closeCauses: only a landing sets it.
const supersededCause = "superseded"

// closeSuperseded closes the stopped tasks a landed task replaces (GitHub #12).
// It follows the supersedes links back from task and closes each linked task
// that is still stopped as a close with a cause does, with the cause
// superseded. The walk ends at a task with no link or not stopped; a closed
// task ends it too, so a loop of links ends. A read or close error is one
// warning and ends the walk; it never fails the landing.
func (a *App) closeSuperseded(l *ledger.Ledger, repo, task string) {
	t, err := l.Task(task)
	if err != nil {
		a.warnSuperseded(task, err)
		return
	}
	if t.Status != "done" {
		return
	}
	for cur := task; ; {
		line, ok, err := l.LastEvent(cur, "supersedes")
		if err != nil {
			a.warnSuperseded(cur, err)
			return
		}
		prev := strings.TrimSpace(line)
		if !ok || prev == "" {
			return
		}
		p, err := l.Task(prev)
		if err != nil {
			a.warnSuperseded(prev, err)
			return
		}
		if p.Status != "stopped" {
			return
		}
		if _, err := a.endHandRuns(l, repo, prev); err != nil {
			a.warnSuperseded(prev, err)
			return
		}
		if err := l.CloseStoppedWithCause(prev, supersededCause, fmt.Sprintf("superseded: %s landed", task)); err != nil {
			a.warnSuperseded(prev, err)
			return
		}
		a.closeHandPanes(l, repo, prev)
		_ = a.closeScratch(l, repo, prev)
		a.removeTicketWork(l, repo, prev)
		fmt.Fprintf(a.stderr(), "anjir2: closed %s: superseded, %s landed\n", prev, task)
		cur = prev
	}
}

// warnSuperseded prints the one warning that ends a superseded walk at id.
func (a *App) warnSuperseded(id string, err error) {
	fmt.Fprintf(a.stderr(), "anjir2: warning: superseded close stopped at %s: %v\n", id, err)
}
