package quota

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// machineTimeLayout is v1's iso_z form: UTC, second precision, trailing Z.
const machineTimeLayout = "2006-01-02T15:04:05Z"

// Line is one capacity line in v1's machine form (quota_lib.py:893-949).
// String renders the lane line byte for byte; a failed line carries a reason.
type Line struct {
	Lane    string
	Account string
	Window  string

	UsedPct    float64
	HasUsedPct bool
	Used       int64
	Limit      int64
	HasUsed    bool

	RemainingRp  int64
	HasRemaining bool

	Resets time.Time
	ReadAt time.Time

	Source string
	State  string
	Reason string
	// Code is the provider's short error code beside a parse reason, ""
	// when there is none. The machine form does not print it.
	Code string

	// Plan is the account's plan name for display, "" when unknown. The
	// machine form does not print it.
	Plan string
	// Color is the display colour of the line's provider, "#rrggbb", ""
	// when it has none. The machine form does not print it.
	Color string
	// Name is the account's display name, a Claude login's organization,
	// "" when unknown. The machine form does not print it.
	Name string
	// Display is the provider's display name from its table, "" when it
	// sets none. The machine form does not print it.
	Display string

	// Ended marks a line whose subscription has ended: plain output and the
	// board say "subscription not active". The machine form does not print
	// it.
	Ended bool
	// PlainOnly marks a line the plain form and the board show but the
	// machine form skips and ExitCode ignores.
	PlainOnly bool

	// apiErr is the error of the API read that a Codex rollout reading
	// replaced (codexRollout), nil otherwise. The machine form does not
	// print it; Read takes a refused own login back from it.
	apiErr error
}

// MachineLanes is v1's fixed lane order (quota_lib.py:872), so positional
// readers keep working; v1's "chatgpt" lane is named "openai", the provider's
// own name.
var MachineLanes = []string{"claude", "openai", "kenari", "zai"}

// String renders the line in v1's machine form. A value whose Has flag is
// false, an empty Account or Source, and a zero time print `-`; the reason
// suffix appears only when Reason is set.
func (l Line) String() string {
	account := machineText(l.Account)
	window := l.Window
	var b strings.Builder
	switch l.Lane {
	case "kenari":
		fmt.Fprintf(&b, "lane=kenari account=%s window=%s used_pct=%s remaining_rp=%s",
			account, window, machinePct(l.UsedPct, l.HasUsedPct), machineInt(l.RemainingRp, l.HasRemaining))
	case "zai":
		fmt.Fprintf(&b, "lane=zai account=%s window=%s used=%s limit=%s",
			account, window, machineInt(l.Used, l.HasUsed), machineInt(l.Limit, l.HasUsed))
	default:
		fmt.Fprintf(&b, "lane=%s account=%s window=%s used_pct=%s",
			l.Lane, account, window, machinePct(l.UsedPct, l.HasUsedPct))
	}
	fmt.Fprintf(&b, " resets=%s read_at=%s source=%s state=%s",
		machineTime(l.Resets), machineTime(l.ReadAt), machineText(l.Source), l.State)
	if l.Reason != "" {
		fmt.Fprintf(&b, " reason=%s", ReasonToken(l.Reason))
	}
	return b.String()
}

// FailedLine is the line of a lane whose quota could not be read (v1
// quota_lib.py:934-947): window 5h, every value `-`, state unknown. A
// not-subscribed reason marks the line Ended too.
func FailedLine(lane, account, reason string) Line {
	return Line{
		Lane:    lane,
		Account: account,
		Window:  "5h",
		State:   "unknown",
		Reason:  reason,
		Ended:   reason == "not-subscribed",
	}
}

// MachineState judges a line, with v1's precedence (quota_lib.py:877-886):
// unknown, then expired, then stale, then ok.
func MachineState(source string, resets, now time.Time) string {
	if source == "" {
		return "unknown"
	}
	if !resets.IsZero() && !resets.After(now) {
		return "expired"
	}
	if source == "rollout" {
		return "stale"
	}
	return "ok"
}

// ExitCode is 0 when every line is ok, else 3 (v1 quota_lib.py:888-890). A
// PlainOnly line does not count.
func ExitCode(lines []Line) int {
	for _, l := range lines {
		if l.PlainOnly {
			continue
		}
		if l.State != "ok" {
			return 3
		}
	}
	return 0
}

// ReasonToken turns a reason into one token on one physical line
// (v1 quota_lib.py:253-260): alphanumeric plus `._:/+-` stays as is,
// anything else is quoted and escaped.
func ReasonToken(reason string) string {
	if reason == "" {
		return "error"
	}
	plain := true
	for _, r := range reason {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune("._:/+-", r) {
			plain = false
			break
		}
	}
	if plain {
		return reason
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range reason {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// machineText is a string value, `-` when empty.
func machineText(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// machinePct is v1's one-decimal percent, `-` when the reading has none.
func machinePct(v float64, ok bool) string {
	if !ok {
		return "-"
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// machineInt is a whole number, `-` when the reading has none.
func machineInt(v int64, ok bool) string {
	if !ok {
		return "-"
	}
	return strconv.FormatInt(v, 10)
}

// machineTime is v1's iso_z, `-` for the zero time.
func machineTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format(machineTimeLayout)
}
