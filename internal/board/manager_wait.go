package board

import (
	"strconv"
	"strings"
	"time"
)

// ManagerWaitKey is the ledger setting in which the watchdog stores the one
// line that says why the manager is idle while a task is open: a recorded wait,
// a background job, or no reason at all. It is empty when the manager is not
// idle or the idle manager is held (IdleHeldKey). The board and anjir2 status
// only read it.
const ManagerWaitKey = "watchdog.manager-wait"

// WaitKey is the setting in which `anjir2 wait` records what the manager seat
// waits for: "<T-n>|<unix time>|<text>".
func WaitKey(seat string) string { return "seat." + seat + ".wait" }

// WaitUntilKey is the setting in which `anjir2 wait --until` records a
// deliberate manager wait: "<unix time>|<text>".
func WaitUntilKey(seat string) string { return "seat." + seat + ".wait-until" }

// WaitUntilValue builds the value of WaitUntilKey.
func WaitUntilValue(until time.Time, text string) string {
	return strconv.FormatInt(until.Unix(), 10) + "|" + text
}

// ParseWaitUntil reads a value of WaitUntilKey. ok is false for an empty value,
// no "|", a time that is not an integer, or an empty text. The text keeps any
// "|" after the first one.
func ParseWaitUntil(value string) (until time.Time, text string, ok bool) {
	parts := strings.SplitN(value, "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", false
	}
	sec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || parts[1] == "" {
		return time.Time{}, "", false
	}
	return time.Unix(sec, 0), parts[1], true
}

// WaitUntilLine is the held line for a manager wait-until mark.
func WaitUntilLine(until time.Time, text string) string {
	return "manager waits until " + until.Local().Format("15:04") + ": " + text
}

// TurnStartKey is the setting in which the watchdog records when the latest
// turn of the manager seat began, as a unix time.
func TurnStartKey(seat string) string { return "seat." + seat + ".turn-start" }

// NoReasonLine is the manager line while a task is open, the manager is idle
// and nothing explains it.
const NoReasonLine = "idle, no recorded reason"

// WaitValue builds the value of WaitKey.
func WaitValue(task string, at time.Time, text string) string {
	return task + "|" + strconv.FormatInt(at.Unix(), 10) + "|" + text
}

// ParseWait reads a value of WaitKey. ok is false for any other shape.
func ParseWait(value string) (task string, at time.Time, text string, ok bool) {
	parts := strings.SplitN(value, "|", 3)
	if len(parts) != 3 || parts[0] == "" {
		return "", time.Time{}, "", false
	}
	sec, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", time.Time{}, "", false
	}
	return parts[0], time.Unix(sec, 0), parts[2], true
}

// WaitLine is the manager line for a recorded wait.
func WaitLine(task string, at time.Time, text string) string {
	return "waiting: " + task + " (recorded " + at.Local().Format("15:04") + "): " + text
}

// BackgroundWaitLine is the manager line for a background job the seat waits for.
func BackgroundWaitLine(what string) string {
	return "waiting: background " + what
}

// OpenTaskStatus reports whether a task status is an open one.
func OpenTaskStatus(status string) bool {
	switch status {
	case "open", "working", "review":
		return true
	}
	return false
}
