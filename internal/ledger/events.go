package ledger

import (
	"fmt"
	"time"
)

// AddEvent adds an event to a task.
// The kind must be one of: tier, required, dispatch, report, test, gate-host, verdict, review-part, review-decision, watchdog, escalate, merge, close, api-block, api-clear, lane, checkpoint, cause, stop, route, supersedes.
// A report line is cut to maxReportEventRunes, keeping its head and tail; a
// line of any other kind is cut to its first maxEventRunes runes.
func (l *Ledger) AddEvent(task, kind, line string) error {
	validKinds := map[string]bool{
		"tier":     true,
		"required": true,
		"dispatch": true,
		"report":   true,
		"test":     true,
		// gate-host says where the test commands of a gate round ran.
		"gate-host": true,
		"verdict":   true,
		"watchdog":  true,
		"escalate":  true,
		"merge":     true,
		"close":     true,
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
		// review-decision names decisions the next review and verification read.
		"review-decision": true,
	}

	if !validKinds[kind] {
		return fmt.Errorf("invalid event kind: %s", kind)
	}

	line = eventLine(kind, line)

	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := l.db.Exec(
		"INSERT INTO events (task, time, kind, line) VALUES (?, ?, ?, ?)",
		task, now, kind, line,
	); err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// maxEventRunes bounds the line of every event kind but report: long enough
// for a whole recovery refusal, so a user reads the instructions, not a cut
// that loses them.
const maxEventRunes = 1000

// maxReportEventRunes bounds a report line; it is above the 12000 runes plus
// marker that report.Write keeps, so a filed report is stored whole.
const maxReportEventRunes = 16000

// reportCutMarker replaces the middle of a report line over the bound.
const reportCutMarker = "\n[... middle of the report cut by the ledger ...]\n"

// eventLine returns line cut to the bound of its kind, or line as given when
// it fits. A report keeps its head and its tail around reportCutMarker, since
// its last line (OUTCOME, VERDICT) is at the end; any other kind keeps its
// first maxEventRunes runes.
func eventLine(kind, line string) string {
	runes := []rune(line)
	if kind != "report" {
		if len(runes) > maxEventRunes {
			return string(runes[:maxEventRunes])
		}
		return line
	}
	if len(runes) <= maxReportEventRunes {
		return line
	}
	half := (maxReportEventRunes - len([]rune(reportCutMarker))) / 2
	return string(runes[:half]) + reportCutMarker + string(runes[len(runes)-half:])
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
