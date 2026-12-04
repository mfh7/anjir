package ledger

import (
	"fmt"
	"time"
)

// AddEvent adds an event to a task.
// The kind must be one of: tier, required, dispatch, report, test, verdict, review-part, watchdog, escalate, merge, close, api-block, api-clear, lane, checkpoint, cause, stop, route, supersedes.
// The line is truncated to 1000 runes.
func (l *Ledger) AddEvent(task, kind, line string) error {
	validKinds := map[string]bool{
		"tier":     true,
		"required": true,
		"dispatch": true,
		"report":   true,
		"test":     true,
		"verdict":  true,
		"watchdog": true,
		"escalate": true,
		"merge":    true,
		"close":    true,
		// review-part records the VERDICT of one part of a split review; it is
		// not a verdict.
		"review-part": true,
		// api-block and api-clear mark a stretch where the agent's newest
		// session record is a Claude API error no prompt can help.
		"api-block": true,
		"api-clear": true,
		// lane marks a reviewer lane the changed-line cap picked or a waiver
		// kept.
		"lane": true,
		// checkpoint marks a finished stage; cause says whether a stop came
		// from outside the flow.
		"checkpoint": true,
		"cause":      true,
		// stop records a user stop of a running task before its client is signalled.
		"stop": true,
		// route links an answered decision to the stopped task it routes.
		"route": true,
		// supersedes names the stopped task a run replaces.
		"supersedes": true,
	}

	if !validKinds[kind] {
		return fmt.Errorf("invalid event kind: %s", kind)
	}

	// Truncate to 1000 runes: long enough for a whole recovery refusal, so a
	// user reads the instructions, not a cut that loses them.
	runes := []rune(line)
	if len(runes) > 1000 {
		line = string(runes[:1000])
	}

	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := l.db.Exec(
		"INSERT INTO events (task, time, kind, line) VALUES (?, ?, ?, ?)",
		task, now, kind, line,
	); err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// LastEventID returns the id of the newest event of a task, or 0 when it has
// none. A checkpoint uses it to name the report or verdict event of its stage.
func (l *Ledger) LastEventID(task string) (int64, error) {
	var id int64
	if err := l.db.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE task = ?", task).Scan(&id); err != nil {
		return 0, fmt.Errorf("read the last event id: %w", err)
	}
	return id, nil
}
