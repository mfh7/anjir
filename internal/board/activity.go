package board

import (
	"strconv"
	"strings"
	"time"
)

// ActivityKey is the setting in which the manager or the architect records what
// it does outside a ticket, such as `anjir2 brief check`, so the board names it
// (D-1668). seat is "manager" or "architect", the words of manager.pane and
// architect.pane. The value is ActivityValue's; its writer deletes it at its end
// only where it still holds that value.
func ActivityKey(seat string) string { return seat + ".activity" }

// ActivityValue builds the value of ActivityKey: "<unix time>|<token>|<text>",
// with the time the activity started and a token unique to the one writer, so
// two writers never store the same value.
func ActivityValue(since time.Time, token, text string) string {
	return strconv.FormatInt(since.Unix(), 10) + "|" + token + "|" + text
}

// ParseActivity reads a value of ActivityKey. ok is false for an empty value,
// fewer than three parts, a time that is not an integer, or an empty token or
// text. The text keeps any "|" after the second one.
func ParseActivity(value string) (since time.Time, text string, ok bool) {
	parts := strings.SplitN(value, "|", 3)
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		return time.Time{}, "", false
	}
	sec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, "", false
	}
	return time.Unix(sec, 0), parts[2], true
}
