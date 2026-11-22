// Package zai reads the z.ai quota endpoint the way v1 does.
package zai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// URL is the z.ai usage limit endpoint (v1 fetch_zai).
const URL = "https://api.z.ai/api/monitor/usage/quota/limit"

// Window is one z.ai quota window.
type Window struct {
	Name   string
	Used   int64
	Limit  int64
	Resets time.Time
}

// Read fetches and parses the z.ai quota. The key goes in the header v1 uses,
// "Authorization: <key>" with no "Bearer".
func Read(ctx context.Context, c *http.Client, url, key string) ([]Window, error) {
	body, err := httpget.Get(ctx, c, url, "Authorization", key)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

// Parse turns a z.ai quota body into its windows, in the order the body lists
// them.
func Parse(body []byte) ([]Window, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		if isSyntaxError(err) {
			return nil, err
		}
		return nil, shapeError("zai quota response is not an object")
	}
	if top == nil {
		return nil, shapeError("zai quota response is not an object")
	}
	var data map[string]json.RawMessage
	if err := objectAt(top, "data", &data); err != nil {
		return nil, err
	}
	var limits []json.RawMessage
	if raw, ok := data["limits"]; ok {
		if err := json.Unmarshal(raw, &limits); err != nil && isSyntaxError(err) {
			return nil, err
		}
	}
	if len(limits) == 0 {
		return nil, shapeError("no zai quota limits in response")
	}
	out := make([]Window, 0, len(limits))
	for _, raw := range limits {
		w, err := parseLimit(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// parseLimit reads one entry of data.limits.
func parseLimit(raw json.RawMessage) (Window, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		if err != nil && isSyntaxError(err) {
			return Window{}, err
		}
		return Window{}, shapeError("zai quota limit is not an object")
	}
	used, err := measurement(fields["currentValue"])
	if err != nil {
		return Window{}, err
	}
	limit, err := measurement(fields["usage"])
	if err != nil {
		return Window{}, err
	}
	return Window{
		Name:   windowName(fields["unit"], fields["number"]),
		Used:   used,
		Limit:  limit,
		Resets: resetTime(fields["nextResetTime"]),
	}, nil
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

// measurement returns one required JSON number, truncated to int64 as v1's
// _zai_int does.
func measurement(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 {
		return 0, shapeError("zai window measurement is missing")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, shapeError("zai window measurement is not a finite number")
	}
	switch x := v.(type) {
	case nil, bool:
		return 0, shapeError("zai window measurement is missing")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, shapeError("zai window measurement is not a finite number")
		}
		return int64(x), nil
	default:
		return 0, shapeError("zai window measurement is not a finite number")
	}
}

// windowName maps unit 3 to "5h" and unit 6 to "1wk"; anything else stays
// visible as u<unit>x<number> with the raw JSON text (v1 zai_window).
func windowName(unit, number json.RawMessage) string {
	n := rawText(number)
	var v any
	if err := json.Unmarshal(unit, &v); err == nil {
		// A JSON null decodes into float64 without an error, so check the
		// decoded type before an integer unit is normalized.
		if u, ok := v.(float64); ok && !math.IsNaN(u) && !math.IsInf(u, 0) && u == math.Trunc(u) {
			switch i := int64(u); i {
			case 3:
				return "5h"
			case 6:
				return "1wk"
			default:
				return "u" + strconv.FormatInt(i, 10) + "x" + n
			}
		}
	}
	return "u" + rawText(unit) + "x" + n
}

// rawText is the JSON text of one value, as v1 prints it in an unknown window
// name.
func rawText(raw json.RawMessage) string {
	return strings.TrimSpace(string(raw))
}

// resetTime turns nextResetTime in epoch milliseconds into a time; a value that
// is not a JSON number means no reset time.
func resetTime(raw json.RawMessage) time.Time {
	if len(raw) == 0 {
		return time.Time{}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return time.Time{}
	}
	ms, ok := v.(float64)
	if !ok || math.IsNaN(ms) || math.IsInf(ms, 0) {
		return time.Time{}
	}
	return time.UnixMilli(int64(ms)).UTC()
}

func shapeError(msg string) error {
	return fmt.Errorf("%s: %w", msg, httpget.ErrShape)
}

func isSyntaxError(err error) bool {
	var se *json.SyntaxError
	return errors.As(err, &se)
}
