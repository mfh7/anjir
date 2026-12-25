package ctxmeter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Synthetic goal_status records in the shape Claude Code writes.
const (
	goalSet    = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"ship the board fix","met":false,"sentinel":true}}`
	goalNotMet = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"ship the board fix","met":false,"reason":"still open"}}`
	goalMet    = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"ship the board fix","met":true,"reason":"done","durationMs":123,"iterations":2,"tokens":4567}}`
	goalClear  = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"ship the board fix","met":true,"sentinel":true}}`
	goalFailed = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"ship the board fix","met":false,"failed":true}}`
	goalBlank  = `{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"","met":false}}`
)

// TestLastGoalRecords covers which records decide a goal and how each record
// shape maps to Active.
func TestLastGoalRecords(t *testing.T) {
	live := func(condition string) Goal {
		return Goal{Condition: condition, Found: true, Active: true}
	}
	found := func(condition string) Goal {
		return Goal{Condition: condition, Found: true}
	}
	tests := []struct {
		name  string
		lines []string
		raw   string // written as is instead of lines when set
		want  Goal
	}{
		{
			"set",
			[]string{goalSet},
			"",
			live("ship the board fix"),
		},
		{
			"not met",
			[]string{goalNotMet},
			"",
			live("ship the board fix"),
		},
		{
			"met",
			[]string{goalMet},
			"",
			found("ship the board fix"),
		},
		{
			"cleared",
			[]string{goalClear},
			"",
			found("ship the board fix"),
		},
		{
			"failed",
			[]string{goalFailed},
			"",
			found("ship the board fix"),
		},
		{
			"set again after a clear",
			[]string{goalClear, goalSet},
			"",
			live("ship the board fix"),
		},
		{
			"replaced by another goal",
			[]string{
				`{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"first goal","met":false}}`,
				`{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"second goal","met":false}}`,
			},
			"",
			live("second goal"),
		},
		{
			"blank condition",
			[]string{goalBlank},
			"",
			found(""),
		},
		{
			"no boolean met after a valid record",
			[]string{
				goalSet,
				`{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"string met","met":"false"}}`,
				`{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"null met","met":null}}`,
				`{"type":"attachment","isSidechain":false,"attachment":{"type":"goal_status","condition":"no met"}}`,
			},
			"",
			live("ship the board fix"),
		},
		{
			"sidechain record after a valid record",
			[]string{
				goalSet,
				`{"type":"attachment","isSidechain":true,"attachment":{"type":"goal_status","condition":"ship the board fix","met":true}}`,
			},
			"",
			live("ship the board fix"),
		},
		{
			"another attachment type",
			[]string{`{"type":"attachment","isSidechain":false,"attachment":{"type":"todo","condition":"ship the board fix","met":false}}`},
			"",
			Goal{},
		},
		{
			"user message mentioning goal_status",
			[]string{`{"type":"user","message":{"role":"user","content":"ran /goal_status parsing"}}`},
			"",
			Goal{},
		},
		{
			"no goal record",
			[]string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`,
				`{"type":"user","message":{"role":"user","content":"hello"}}`,
			},
			"",
			Goal{},
		},
		{
			"empty file",
			nil,
			"",
			Goal{},
		},
		{
			"unfinished last line",
			nil,
			goalSet + "\n" + `{"type":"attachment","attach`,
			live("ship the board fix"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var path string
			if tc.raw != "" {
				path = filepath.Join(t.TempDir(), "s.jsonl")
				if err := os.WriteFile(path, []byte(tc.raw), 0o644); err != nil {
					t.Fatalf("write transcript: %v", err)
				}
			} else {
				path = writeTranscript(t, tc.lines...)
			}
			got, err := LastGoal(path)
			if err != nil {
				t.Fatalf("LastGoal: %v", err)
			}
			if got != tc.want {
				t.Fatalf("LastGoal = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestLastGoalErrors: a missing transcript is ErrNoTranscript and a damaged
// complete line is ErrUnreadable, both with the zero Goal.
func TestLastGoalErrors(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "none.jsonl")
		got, err := LastGoal(path)
		if !errors.Is(err, ErrNoTranscript) {
			t.Fatalf("LastGoal err = %v, want ErrNoTranscript", err)
		}
		if got != (Goal{}) {
			t.Fatalf("LastGoal = %+v, want the zero Goal", got)
		}
	})
	t.Run("damaged line", func(t *testing.T) {
		path := writeTranscript(t, goalSet, `{"type":"user"}`, "not json")
		got, err := LastGoal(path)
		if !errors.Is(err, ErrUnreadable) {
			t.Fatalf("LastGoal err = %v, want ErrUnreadable", err)
		}
		if got != (Goal{}) {
			t.Fatalf("LastGoal = %+v, want the zero Goal", got)
		}
	})
}
