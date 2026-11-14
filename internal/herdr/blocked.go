package herdr

import (
	"encoding/json"
	"errors"
	"strings"
)

// ErrAgentBlocked marks a refused prompt: herdr says the agent in the pane is
// blocked on an interactive dialog (error code "agent_blocked"). Test it with
// errors.Is.
var ErrAgentBlocked = errors.New("agent is blocked and requires interactive input")

// blockedCode is the herdr error.code of a blocked agent.
const blockedCode = "agent_blocked"

// markBlocked returns err wrapped so that errors.Is(·, ErrAgentBlocked) holds
// when err carries a herdr JSON error body whose error.code is exactly
// agent_blocked; otherwise it returns err itself. The body starts at the first
// "{" of the error text; one JSON object is decoded and the text after it is
// ignored. A body that does not decode (for example a clipped one) is not
// blocked.
func markBlocked(err error) error {
	if err == nil || !isBlockedBody(err.Error()) {
		return err
	}
	return &blockedError{err: err}
}

func isBlockedBody(text string) bool {
	i := strings.IndexByte(text, '{')
	if i < 0 {
		return false
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(strings.NewReader(text[i:])).Decode(&body); err != nil {
		return false
	}
	return body.Error.Code == blockedCode
}

// blockedError keeps the original error text and wraps both the original error
// and ErrAgentBlocked.
type blockedError struct{ err error }

func (e *blockedError) Error() string   { return e.err.Error() }
func (e *blockedError) Unwrap() []error { return []error{e.err, ErrAgentBlocked} }
