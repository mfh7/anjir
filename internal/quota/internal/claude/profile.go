package claude

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// ProfileURL is the Anthropic profile endpoint (v1 CLAUDE_PROFILE_URL, "from the
// CLI binary; undocumented"). The plan behind a login lives here, not in the
// usage endpoint.
const ProfileURL = "https://api.anthropic.com/api/oauth/profile"

// noVerdict is the one text of every "this body answers nothing" case, so a
// caller can tell a shape failure from a JSON syntax error.
const noVerdict = "claude profile has no verdict"

// Standing is whether the profile of a login may start work, the reason it
// may not, its raw plan name (plan) and its organization's name, "" when the
// profile has none. A usable standing carries no reason.
type Standing struct {
	Usable bool
	Reason string
	Plan   string
	Org    string
}

// ReadProfile fetches the profile and classifies it. It sends the token as the
// one Bearer header v1 sends and never refreshes it: a 401 or a 429 is the
// *httpget.StatusError it is, and no error quotes the token or the body.
func ReadProfile(ctx context.Context, c *http.Client, url, token string) (Standing, error) {
	body, err := httpget.Get(ctx, c, url, "Authorization", "Bearer "+token)
	if err != nil {
		return Standing{}, err
	}
	return ClassifyProfile(body)
}

// ClassifyProfile applies v1's R1 rule (classify_claude_profile,
// quota_lib.py:372-391): a cancel without Max or Pro is not usable, and every
// field the rule reads has to be there with its type. Anything else is no
// answer, never a guess.
func ClassifyProfile(body []byte) (Standing, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		if isSyntaxError(err) {
			return Standing{}, err
		}
		return Standing{}, shapeError(noVerdict)
	}
	if top == nil {
		return Standing{}, shapeError(noVerdict)
	}
	org, ok := profileObject(top["organization"])
	if !ok {
		return Standing{}, shapeError(noVerdict)
	}
	account, ok := profileObject(top["account"])
	if !ok {
		return Standing{}, shapeError(noVerdict)
	}
	status, ok := profileString(org, "subscription_status")
	if !ok {
		return Standing{}, shapeError(noVerdict)
	}
	hasMax, ok := profileBool(account, "has_claude_max")
	if !ok {
		return Standing{}, shapeError(noVerdict)
	}
	hasPro, ok := profileBool(account, "has_claude_pro")
	if !ok {
		return Standing{}, shapeError(noVerdict)
	}
	if status != "active" && !hasMax && !hasPro {
		reason := "subscription_status=" + safeReason(status)
		if billing, ok := profileString(org, "billing_type"); ok {
			reason += " billing_type=" + safeReason(billing)
		}
		return Standing{Usable: false, Reason: reason, Plan: plan(org, hasMax, hasPro), Org: orgName(org)}, nil
	}
	return Standing{Usable: true, Plan: plan(org, hasMax, hasPro), Org: orgName(org)}, nil
}

// orgName is organization.name, the name Claude Code shows as the login's
// organization; missing or not a string is "".
func orgName(org map[string]json.RawMessage) string {
	name, _ := profileString(org, "name")
	return name
}

// plan is v1's claude_plan_from_profile (quota_lib.py:309-324) before its
// titling: the rate-limit tier without its default_ and claude_ prefixes,
// unless it is empty or the generic "ai"; else Max or Pro from the account
// flags; else the organization type without its claude_ prefix. A field that
// is missing or not a string counts as empty.
func plan(org map[string]json.RawMessage, hasMax, hasPro bool) string {
	tier, _ := profileString(org, "rate_limit_tier")
	tier = strings.TrimPrefix(strings.TrimPrefix(tier, "default_"), "claude_")
	switch {
	case tier != "" && tier != "ai":
		return tier
	case hasMax:
		return "Max"
	case hasPro:
		return "Pro"
	}
	kind, _ := profileString(org, "organization_type")
	return strings.TrimPrefix(kind, "claude_")
}

// profileObject reads one value as an object. A missing key and a JSON null both
// fail, as v1's isinstance check does.
func profileObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, false
	}
	return fields, true
}

// profileString reads one value as a JSON string. A null, a number and a bool
// fail.
func profileString(fields map[string]json.RawMessage, name string) (string, bool) {
	raw, ok := fields[name]
	if !ok {
		return "", false
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// profileBool reads one value as a JSON bool. A null is not a bool.
func profileBool(fields map[string]json.RawMessage, name string) (bool, bool) {
	raw, ok := fields[name]
	if !ok {
		return false, false
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// safeReason narrows a value the server wrote before it goes into a reason,
// which ends up on a terminal line: 1 to 64 bytes of [A-Za-z0-9_.-], or the
// word "other". v1 writes the text raw; the narrowing only ever replaces
// server text that could carry an escape sequence.
func safeReason(s string) string {
	if len(s) == 0 || len(s) > 64 {
		return "other"
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '_', c == '.', c == '-':
		default:
			return "other"
		}
	}
	return s
}
