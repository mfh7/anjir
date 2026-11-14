package herdr

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// readFormats are the values herdr accepts for a read result format.
var readFormats = map[string]bool{
	"text": true,
	"ansi": true,
}

// scrollInfoFields are the fields PaneScrollInfo requires, each with the check
// its schema type needs.
var scrollInfoFields = map[string]func(json.RawMessage) bool{
	"offset_from_bottom":     isJSONUint,
	"max_offset_from_bottom": isJSONUint,
	"viewport_rows":          isJSONUint,
}

// readResultFields are the fields PaneReadResult requires, each with the check
// its schema type needs.
var readResultFields = map[string]func(json.RawMessage) bool{
	"pane_id":      isJSONString,
	"workspace_id": isJSONString,
	"tab_id":       isJSONString,
	"source":       isOneOf(readSources),
	"format":       isOneOf(readFormats),
	"text":         isJSONString,
	"revision":     isJSONUint,
	"truncated":    isJSONBool,
}

// parseEvent maps one event line to an Event. A well-formed event of an
// unknown kind returns errUnknownKind; a malformed line, or a known event
// missing a field the schema requires, returns another error.
func parseEvent(line []byte) (Event, error) {
	var env struct {
		Event string          `json:"event"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(line, &env); err != nil {
		return Event{}, fmt.Errorf("malformed event line: %v", err)
	}
	if env.Event == "" {
		return Event{}, fmt.Errorf("event line has no event kind")
	}
	ev := Event{Kind: env.Event, Raw: append(json.RawMessage(nil), bytes.TrimSpace(line)...)}
	switch env.Event {
	case EventAgentStatusChanged:
		var d struct {
			PaneID      *string `json:"pane_id"`
			WorkspaceID *string `json:"workspace_id"`
			AgentStatus *string `json:"agent_status"`
			Agent       *string `json:"agent"`
		}
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return Event{}, fmt.Errorf("malformed %s event: %v", env.Event, err)
		}
		if !nonEmpty(d.PaneID) || !nonEmpty(d.WorkspaceID) || !nonEmpty(d.AgentStatus) {
			return Event{}, fmt.Errorf("%s event is missing a required field", env.Event)
		}
		ev.PaneID, ev.WorkspaceID, ev.Status = *d.PaneID, *d.WorkspaceID, *d.AgentStatus
		if d.Agent != nil {
			ev.Agent = *d.Agent
		}
	case EventOutputMatched:
		var d struct {
			PaneID      *string         `json:"pane_id"`
			MatchedLine *string         `json:"matched_line"`
			Read        json.RawMessage `json:"read"`
		}
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return Event{}, fmt.Errorf("malformed %s event: %v", env.Event, err)
		}
		if !nonEmpty(d.PaneID) || d.MatchedLine == nil || !hasRequiredFields(d.Read, readResultFields) {
			return Event{}, fmt.Errorf("%s event is missing a required field", env.Event)
		}
		ev.PaneID = *d.PaneID
	case EventScrollChanged:
		var d struct {
			PaneID      *string         `json:"pane_id"`
			WorkspaceID *string         `json:"workspace_id"`
			Scroll      json.RawMessage `json:"scroll"`
		}
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return Event{}, fmt.Errorf("malformed %s event: %v", env.Event, err)
		}
		if !nonEmpty(d.PaneID) || !nonEmpty(d.WorkspaceID) || !hasRequiredFields(d.Scroll, scrollInfoFields) {
			return Event{}, fmt.Errorf("%s event is missing a required field", env.Event)
		}
		ev.PaneID, ev.WorkspaceID = *d.PaneID, *d.WorkspaceID
	default:
		return Event{}, errUnknownKind
	}
	return ev, nil
}

// nonEmpty reports whether p is present and not the empty string.
func nonEmpty(p *string) bool {
	return p != nil && *p != ""
}

// isJSONObject reports whether raw is a JSON object.
func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// hasRequiredFields reports whether raw is a JSON object carrying every field
// in fields with a value the field's check accepts. Unknown extra fields are
// allowed; a missing field, a wrong type or a value that is not an object
// fails closed.
func hasRequiredFields(raw json.RawMessage, fields map[string]func(json.RawMessage) bool) bool {
	if !isJSONObject(raw) {
		return false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	for name, ok := range fields {
		v, present := obj[name]
		if !present || !ok(v) {
			return false
		}
	}
	return true
}

// isJSONString reports whether raw is a JSON string.
func isJSONString(raw json.RawMessage) bool {
	var s *string
	return json.Unmarshal(raw, &s) == nil && s != nil
}

// isJSONUint reports whether raw is a JSON number that fits an unsigned
// integer, which is what the schema's integer fields require.
func isJSONUint(raw json.RawMessage) bool {
	var n *uint64
	return json.Unmarshal(raw, &n) == nil && n != nil
}

// isJSONBool reports whether raw is a JSON boolean.
func isJSONBool(raw json.RawMessage) bool {
	var b *bool
	return json.Unmarshal(raw, &b) == nil && b != nil
}

// isOneOf returns a check that accepts a JSON string in set.
func isOneOf(set map[string]bool) func(json.RawMessage) bool {
	return func(raw json.RawMessage) bool {
		var s *string
		return json.Unmarshal(raw, &s) == nil && s != nil && set[*s]
	}
}
