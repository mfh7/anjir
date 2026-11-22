// Package chatgpt reads the ChatGPT (openai) plan quota the way v1 does: a pure
// GET of the usage endpoint, 0 tokens.
package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// URL is the ChatGPT usage endpoint (v1 CODEX_USAGE).
const URL = "https://chatgpt.com/backend-api/wham/usage"

// Window is one ChatGPT quota window.
type Window struct {
	Name    string
	UsedPct float64
	Resets  time.Time
}

// machineWindows is the window key order and naming of v1's
// CODEX_MACHINE_WINDOWS: the 5h window comes first whatever the JSON order.
var machineWindows = []struct{ key, name string }{
	{"primary_window", "5h"},
	{"secondary_window", "1wk"},
}

// Read fetches and parses the ChatGPT usage. A non-empty accountID goes in the
// ChatGPT-Account-Id header v1 sends (codex_usage_data). Read never refreshes
// the token: a 401 is the *httpget.StatusError it is.
func Read(ctx context.Context, c *http.Client, url, token, accountID string) ([]Window, error) {
	headers := map[string]string{"Authorization": "Bearer " + token}
	if accountID != "" {
		headers["ChatGPT-Account-Id"] = accountID
	}
	body, err := httpget.GetHeaders(ctx, c, url, headers)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

// Parse turns a usage body into its windows in the v1 machine order.
func Parse(body []byte) ([]Window, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		if isSyntaxError(err) {
			return nil, err
		}
		return nil, shapeError("codex usage response is not an object")
	}
	if top == nil {
		return nil, shapeError("codex usage response is not an object")
	}
	// An absent or non-object rate_limit counts as empty (v1 codex_machine_rows).
	var rateLimit map[string]json.RawMessage
	if err := objectAt(top, "rate_limit", &rateLimit); err != nil {
		return nil, err
	}
	out := make([]Window, 0, len(machineWindows))
	for _, mw := range machineWindows {
		raw, ok := rateLimit[mw.key]
		if !ok {
			continue
		}
		w, err := parseWindow(raw, mw.name)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return nil, shapeError("no rate_limit windows in codex usage response")
	}
	return out, nil
}

// parseWindow reads one rate_limit window. A present value that is not an
// object fails the read, as v1 does.
func parseWindow(raw json.RawMessage, name string) (Window, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		if err != nil && isSyntaxError(err) {
			return Window{}, err
		}
		return Window{}, shapeError("codex usage window is not an object")
	}
	pct, err := usedPercent(fields["used_percent"])
	if err != nil {
		return Window{}, err
	}
	resets, err := resetAt(fields["reset_at"])
	if err != nil {
		return Window{}, err
	}
	return Window{Name: name, UsedPct: pct, Resets: resets}, nil
}

// usedPercent returns the one required measurement, never a fabricated zero: a
// JSON number only, as v1's required_measurement.
func usedPercent(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 {
		return 0, shapeError("codex used_percent is missing")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, shapeError("codex used_percent is not a finite number")
	}
	switch x := v.(type) {
	case nil, bool:
		return 0, shapeError("codex used_percent is missing")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, shapeError("codex used_percent is not a finite number")
		}
		return x, nil
	default:
		return 0, shapeError("codex used_percent is not a finite number")
	}
}

// The closed range of epoch seconds UTC years 1..9999 can hold (v1
// checked_epoch).
const (
	minEpoch = -62135596800
	maxEpoch = 253402300799
)

// resetAt turns reset_at in epoch seconds into a time. Absent, null and any
// value that is not a JSON number mean no reset time (v1 reads an int or float
// only); a number outside the representable range is a parse failure, so no
// renderer meets an overflow.
func resetAt(raw json.RawMessage) (time.Time, error) {
	if len(raw) == 0 {
		return time.Time{}, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return time.Time{}, nil
	}
	secs, ok := v.(float64)
	if !ok || math.IsNaN(secs) || math.IsInf(secs, 0) {
		return time.Time{}, nil
	}
	if secs < minEpoch || secs > maxEpoch {
		return time.Time{}, shapeError("timestamp is not representable")
	}
	return time.Unix(int64(secs), 0).UTC(), nil
}

// objectAt decodes one step into a JSON object, leaving the target nil when the
// step is absent or is not an object.
func objectAt(parent map[string]json.RawMessage, key string, dst *map[string]json.RawMessage) error {
	raw, ok := parent[key]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil && isSyntaxError(err) {
		return err
	}
	return nil
}

func shapeError(msg string) error {
	return fmt.Errorf("%s: %w", msg, httpget.ErrShape)
}

func isSyntaxError(err error) bool {
	var se *json.SyntaxError
	return errors.As(err, &se)
}
