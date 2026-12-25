package ctxmeter

import (
	"encoding/json"
	"strings"
)

// Goal is the goal of a Claude Code session, read from its transcript.
type Goal struct {
	Condition string // the deciding record's condition, "" when it has none or it is not a string
	Found     bool   // the transcript holds a deciding record
	Active    bool   // Found, and the goal is live
}

// LastGoal returns the goal of the session whose transcript is at path: the
// last "attachment" record that is not a sidechain, holds a "goal_status"
// attachment with a boolean met. When the transcript holds no such record, the
// zero Goal and a nil error are returned. The errors are those of eachRecord.
func LastGoal(path string) (Goal, error) {
	var last Goal
	err := eachRecord(path, func(data []byte) {
		if g, ok := goalOf(data); ok {
			last = g
		}
	})
	if err != nil {
		return Goal{}, err
	}
	return last, nil
}

// goalOf reads one valid JSON line and returns its goal when it is a
// qualifying goal_status record.
func goalOf(data []byte) (Goal, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return Goal{}, false // valid JSON, but not an object: not a record
	}
	if t, _ := rawString(top["type"]); t != "attachment" {
		return Goal{}, false
	}
	if rawTrue(top["isSidechain"]) {
		return Goal{}, false
	}
	att, ok := rawObject(top["attachment"])
	if !ok {
		return Goal{}, false
	}
	if t, _ := rawString(att["type"]); t != "goal_status" {
		return Goal{}, false
	}
	met, ok := rawBool(att["met"])
	if !ok {
		return Goal{}, false
	}
	condition, _ := rawString(att["condition"])
	return Goal{
		Condition: condition,
		Found:     true,
		Active:    !met && !rawTrue(att["failed"]) && strings.TrimSpace(condition) != "",
	}, true
}

// rawBool returns the boolean a raw JSON value holds, if it holds one. A
// missing or null value does not hold one.
func rawBool(raw json.RawMessage) (bool, bool) {
	var p *bool
	if json.Unmarshal(raw, &p) != nil || p == nil {
		return false, false
	}
	return *p, true
}
