package draw

import (
	"github.com/mfh7/anjir/v2/internal/board"
)

// stageText is one stage: "<name> <symbol>", and the note in parentheses.
func stageText(st board.Stage) string {
	text := sanitize(st.Name) + " " + stageSymbol(st.State)
	if note := sanitize(st.Note); note != "" {
		text += " (" + note + ")"
	}
	return text
}

// stageSymbol is the one-cell symbol of a stage state.
func stageSymbol(st board.StageState) string {
	switch st {
	case board.StateDone:
		return "✓"
	case board.StateActive:
		return "▸"
	case board.StateFailed:
		return "✗"
	}
	return "·"
}

// stageSGR is the color of a stage state: done green, active bold yellow,
// failed bold red, waiting dim.
func stageSGR(st board.StageState) string {
	switch st {
	case board.StateDone:
		return green
	case board.StateActive:
		return "\x1b[1;33m"
	case board.StateFailed:
		return "\x1b[1;31m"
	}
	return dim
}
