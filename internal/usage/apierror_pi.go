package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// piAbortedMessage is the errorMessage of an interrupt, ours or a person's.
const piAbortedMessage = "This operation was aborted"

// piAPIErrorLine is the part of a pi message record the reader looks at.
type piAPIErrorLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Message   struct {
		Role       string `json:"role"`
		StopReason string `json:"stopReason"`
		ErrorMsg   string `json:"errorMessage"`
		ResponseID string `json:"responseId"`
	} `json:"message"`
}

// lastPiAPIErrorInFile applies the pi rule to one session file: its newest
// assistant or user message record is an assistant error record.
func lastPiAPIErrorInFile(path string) (APIError, bool, error) {
	tail, err := readTail(path, apiTailBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil
	}
	if err != nil {
		return APIError{}, false, err
	}
	e, ok := newestPiAPIError(tail)
	return e, ok, nil
}

// newestPiAPIError scans lines from the end for the newest assistant or user
// message record and reports it when it is an assistant error record. A
// toolResult or system record is not a turn of the conversation and is
// skipped. An abort is not an error: it is the record of an interrupt.
func newestPiAPIError(data []byte) (APIError, bool) {
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		raw := bytes.TrimSpace(lines[i])
		if len(raw) == 0 {
			continue
		}
		var l piAPIErrorLine
		if json.Unmarshal(raw, &l) != nil || l.Type != "message" {
			continue
		}
		if l.Message.Role != "assistant" && l.Message.Role != "user" {
			continue
		}
		if l.Message.Role != "assistant" || l.Message.StopReason != "error" {
			return APIError{}, false
		}
		if l.Message.ErrorMsg == piAbortedMessage {
			return APIError{}, false
		}
		return piAPIError(l), true
	}
	return APIError{}, false
}

// piAPIError builds the record of one pi error message.
func piAPIError(l piAPIErrorLine) APIError {
	status, code, message := piErrorFields(l.Message.ErrorMsg)
	text := message
	if text == "" {
		text = l.Message.ErrorMsg
	}
	transient := piAPIErrorTransient(APIError{Status: status, Code: code, Text: text})
	e := APIError{
		ID:           l.Message.ResponseID,
		Status:       status,
		Code:         code,
		Transient:    &transient,
		Text:         cutRunes(text, apiTextRunes),
		LoginRefused: loginRefused("pi", status, l.Message.ErrorMsg),
	}
	if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
		e.At = t
	}
	return e
}

// piErrorFields reads the leading status and the JSON code and message of a pi
// errorMessage.
func piErrorFields(text string) (status int, code, message string) {
	status = piLeadingStatus(text)
	if i := strings.IndexByte(text, '{'); i >= 0 {
		var body struct {
			Code    json.RawMessage `json:"code"`
			Message json.RawMessage `json:"message"`
		}
		if json.NewDecoder(strings.NewReader(text[i:])).Decode(&body) == nil {
			code = rawString(body.Code)
			message = rawString(body.Message)
		}
	}
	return status, code, message
}

// piLeadingStatus reads the leading "NNN:" number of an errorMessage; 0 when
// there is none.
func piLeadingStatus(text string) int {
	i := 0
	for i < len(text) && text[i] >= '0' && text[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(text) || text[i] != ':' {
		return 0
	}
	n, err := strconv.Atoi(text[:i])
	if err != nil {
		return 0
	}
	return n
}

// piAPIErrorTransient reports whether one prompt can help a pi provider error.
// The table is read top to bottom and the first matching row decides.
func piAPIErrorTransient(e APIError) bool {
	text := strings.ToLower(e.Text)
	switch {
	case e.Status == 401 || e.Status == 403:
		// A bad key or a forbidden project: no prompt can help.
		return false
	case e.Code == "free_quota_rpm" || strings.Contains(text, "free_quota_rpm"):
		// "429: {...free_quota_rpm...}": this rate-limit row stands above the
		// quota rows because the code itself holds the word "quota".
		return true
	case strings.Contains(text, "rate limit"):
		// "429: {...You've reached the API rate limit for free users...}".
		return true
	case e.Status == 429 && e.Code == "1308":
		// "429: {...code 1308, Usage limit reached for 5 hour...}".
		return false
	case strings.Contains(text, "usage limit"):
		// "429: {...usage limit...}" and the same text without a status.
		return false
	case e.Status == 429 && strings.Contains(text, "quota"):
		// "429: {...used up today's text quota...}".
		return false
	case e.Code == "model_not_found":
		// "503: {...model_not_found, No available channel...}": a configuration error.
		return false
	case strings.Contains(text, "no available channel"):
		// "503: {...No available channel for model...}".
		return false
	case e.Status >= 500 && e.Status <= 599:
		// "503: {...all_providers_failed...}" and every other 5xx.
		return true
	case strings.Contains(text, "overloaded"):
		// "Our servers are currently overloaded. Please try again later."
		return true
	case strings.Contains(text, "connection error"):
		// "Connection error."
		return true
	case strings.Contains(text, "terminated"):
		// "terminated"
		return true
	case strings.Contains(text, "interrupted the response"):
		// "the model's provider interrupted the response before it finished..."
		return true
	default:
		// "This operation was aborted" and any unknown error: no prompt can help.
		return false
	}
}
