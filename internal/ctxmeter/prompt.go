package ctxmeter

import (
	"encoding/json"
	"time"
)

// LastUserPrompt returns the time of the last record of the transcript at path
// that is a real user prompt: a "user" record that is not a sidechain and not
// meta, whose content is a non-empty string or an array holding at least one
// "text" block. A tool result is not a prompt. A record without a parseable
// timestamp is skipped. When the transcript holds no prompt, the zero time and
// a nil error are returned. The errors are those of eachRecord.
func LastUserPrompt(path string) (time.Time, error) {
	var last time.Time
	err := eachRecord(path, func(data []byte) {
		if at, ok := promptTime(data); ok {
			last = at
		}
	})
	if err != nil {
		return time.Time{}, err
	}
	return last, nil
}

// promptTime reads one valid JSON line and returns its timestamp when it is a
// real user prompt.
func promptTime(data []byte) (time.Time, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return time.Time{}, false // valid JSON, but not an object: not a record
	}
	if t, _ := rawString(top["type"]); t != "user" {
		return time.Time{}, false
	}
	if rawTrue(top["isSidechain"]) || rawTrue(top["isMeta"]) {
		return time.Time{}, false
	}
	ts, ok := rawString(top["timestamp"])
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, false
	}
	msg, ok := rawObject(top["message"])
	if !ok || !isPromptContent(msg["content"]) {
		return time.Time{}, false
	}
	return at, true
}

// isPromptContent reports whether a message content is a prompt the user typed:
// a non-empty string, or an array with a "text" block. An array of only
// tool_result blocks is a tool result.
func isPromptContent(raw json.RawMessage) bool {
	if s, ok := rawString(raw); ok {
		return s != ""
	}
	var blocks []json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if obj, ok := rawObject(b); ok {
			if t, _ := rawString(obj["type"]); t == "text" {
				return true
			}
		}
	}
	return false
}
