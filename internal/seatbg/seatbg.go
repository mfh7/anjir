// Package seatbg holds the one rule for a seat that waits for a background job.
package seatbg

import "time"

// Fresh is how old a seat's background setting may be and still count: the last
// two ticks of the watchdog.
const Fresh = 60 * time.Second

// Key is the ledger setting that holds the last time a seat was seen with a
// background job, as an RFC3339 time, or "" once it was seen with none.
func Key(seat string) string {
	return "seat." + seat + ".background"
}

// WhatKey is the ledger setting that says which job the seat waits for. It is
// written together with Key and emptied with it.
func WhatKey(seat string) string {
	return "seat." + seat + ".background-what"
}

// Waiting reports whether a seat waits for a background job: herdr says it is
// idle or done, and background is an RFC3339 time within Fresh of now. A time
// in the future counts only when it is at most Fresh ahead, which allows for
// clock skew. Any other state, and an empty, unparsable or older value, is not
// waiting.
func Waiting(state, background string, now time.Time) bool {
	if state != "idle" && state != "done" {
		return false
	}
	t, err := time.Parse(time.RFC3339, background)
	if err != nil {
		return false
	}
	age := now.Sub(t)
	return age >= -Fresh && age <= Fresh
}
