package view

import "github.com/mfh7/anjir/v2/internal/board"

// questionRows is the section "Questions waiting for the user": a heading and
// one row per open question, then the all-idle hold line when there is one. It
// is empty when nothing waits and nothing is held.
func questionRows(s board.Snapshot) []row {
	if len(s.Questions) == 0 {
		return idleHeldRows(s)
	}
	rows := []row{{parts: []part{{"Questions waiting for the user", bold}}, heading: true}}
	for _, q := range s.Questions {
		rows = append(rows, row{parts: []part{{q, ""}}})
	}
	return append(rows, idleHeldRows(s)...)
}
