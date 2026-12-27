package ctxmeter

import (
	"encoding/json"
	"strings"
)

// wrapPrefix is the start of the refresher's wrap request.
const wrapPrefix = "anjir2: your context is at "

// UnansweredReports returns the finished assistant texts of the transcript at
// path that a person has not answered yet, in the order they were written, and
// whether the transcript holds input of a person at all.
//
// A finished text is an assistant record, not a sidechain and not an API error,
// whose message has stop_reason "end_turn" and whose text blocks are not all
// white space; its text blocks are joined with a newline.
//
// A prompt is a user record that is not a sidechain and not meta, with a
// parseable timestamp, whose content is a non-empty string or holds a text
// block. Input of a person is a prompt whose promptSource is not "system",
// whose turnOrigin is neither "peer" nor "task_notification", and whose text,
// after one leading "[name] " tag is stripped, starts with none of "anjir2: ",
// "<local-command-" and "<command-name>/goal<". Input of a person empties the
// list, so only texts written after it are returned. It sets the flag, except
// when its stripped text starts with "<command-name>/clear<", because every
// cleared session begins with one, also when anjir2 typed the /clear.
//
// A wrap request (a prompt whose text starts with "anjir2: your context is at ")
// holds a mark while it is set: finished texts are not added. The mark ends at
// the next prompt that is not a wrap request, or at a type "user" record whose
// turnOrigin is "peer".
//
// The errors are those of eachRecord. An empty result is nil and no error.
func UnansweredReports(path string) ([]string, bool, error) {
	var out []string
	person := false
	wrapping := false
	err := eachRecord(path, func(data []byte) {
		var top map[string]json.RawMessage
		if json.Unmarshal(data, &top) != nil {
			return // valid JSON, but not an object: not a record
		}
		if text, ok := finishedText(top); ok {
			if !wrapping {
				out = append(out, text)
			}
		}
		if _, ok := promptTime(data); ok {
			text := stripTag(promptText(top))
			if strings.HasPrefix(text, wrapPrefix) {
				wrapping = true
			} else {
				wrapping = false
				if isPersonPrompt(top, text) {
					out = nil
					if !strings.HasPrefix(text, "<command-name>/clear<") {
						person = true
					}
				}
			}
		}
		if t, _ := rawString(top["type"]); t == "user" {
			if o, _ := rawString(top["turnOrigin"]); o == "peer" {
				wrapping = false
			}
		}
	})
	if err != nil {
		return nil, false, err
	}
	return out, person, nil
}

// finishedText returns the joined text of one valid JSON line when it is a
// finished assistant text.
func finishedText(top map[string]json.RawMessage) (string, bool) {
	if t, _ := rawString(top["type"]); t != "assistant" {
		return "", false
	}
	if rawTrue(top["isSidechain"]) || rawTrue(top["isApiErrorMessage"]) {
		return "", false
	}
	msg, ok := rawObject(top["message"])
	if !ok {
		return "", false
	}
	if sr, _ := rawString(msg["stop_reason"]); sr != "end_turn" {
		return "", false
	}
	text, _ := contentText(msg["content"])
	if strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// promptText returns the content of a prompt record as a string or as its text
// blocks joined with a newline.
func promptText(top map[string]json.RawMessage) string {
	msg, ok := rawObject(top["message"])
	if !ok {
		return ""
	}
	text, _ := contentText(msg["content"])
	return text
}

// contentText returns a content value as a string, or the text blocks of an
// array joined with a newline. The flag is false when it holds no text.
func contentText(raw json.RawMessage) (string, bool) {
	if s, ok := rawString(raw); ok {
		return s, true
	}
	var blocks []json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return "", false
	}
	var texts []string
	for _, b := range blocks {
		obj, ok := rawObject(b)
		if !ok {
			continue
		}
		if t, _ := rawString(obj["type"]); t != "text" {
			continue
		}
		s, _ := rawString(obj["text"])
		texts = append(texts, s)
	}
	if len(texts) == 0 {
		return "", false
	}
	return strings.Join(texts, "\n"), true
}

// isPersonPrompt reports whether a prompt record is input of a person. text is
// the prompt text with its leading tag already stripped.
func isPersonPrompt(top map[string]json.RawMessage, text string) bool {
	if s, _ := rawString(top["promptSource"]); s == "system" {
		return false
	}
	if o, _ := rawString(top["turnOrigin"]); o == "peer" || o == "task_notification" {
		return false
	}
	for _, prefix := range []string{"anjir2: ", "<local-command-", "<command-name>/goal<"} {
		if strings.HasPrefix(text, prefix) {
			return false
		}
	}
	return true
}

// stripTag removes one leading "[<name>] " tag: at most 64 bytes between the
// brackets and no line break inside. Anything else is left as it is.
func stripTag(s string) string {
	if !strings.HasPrefix(s, "[") {
		return s
	}
	end := strings.IndexByte(s, ']')
	if end < 1 || end-1 > 64 {
		return s
	}
	if end+1 >= len(s) || s[end+1] != ' ' {
		return s
	}
	if strings.ContainsAny(s[1:end], "\r\n") {
		return s
	}
	return s[end+2:]
}
