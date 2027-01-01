package flow

import (
	"strconv"
	"strings"
	"time"
)

// defaultAPIBackoff is how long a provider error may stay the agent's newest
// record before the guard acts; Deps.APIBackoff overrides it.
const defaultAPIBackoff = 30 * time.Second

// APIRecord is a Claude API error record from the agent's own session file, as
// the guard reads it. It mirrors the reader's record so flow does not import
// the usage package.
type APIRecord struct {
	// ID is the record's uuid; empty when the line has none.
	ID string
	// At is the record's timestamp.
	At time.Time
	// Status is the API status (0 when unknown).
	Status int
	// Code is the API error code, such as usage_limit_reached; empty when absent.
	Code string
	// ErrorKind is the record's error field, such as rate_limit.
	ErrorKind string
	// Transient is the record's own apiErrorIsTransient; nil when the key is absent.
	Transient *bool
	// Text is the human text of the record.
	Text string
	// LoginRefused says whether the record is a refused login.
	LoginRefused bool
}

// apiTransient says whether a prompt can help the error. It is non-transient
// when the record says so, when the code is a usage or credit limit, or when the
// status is 401 or 403; transient when the record says so or, without the key,
// when the status is 5xx or 529. Everything else is treated as non-transient: no
// prompt can help an error that is not known to be transient.
func apiTransient(r APIRecord) bool {
	if r.Transient != nil && !*r.Transient {
		return false
	}
	switch r.Code {
	case "usage_limit_reached", "model_requires_usage_credits":
		return false
	}
	if r.Status == 401 || r.Status == 403 {
		return false
	}
	if r.Transient != nil {
		return true
	}
	return r.Status >= 500 && r.Status <= 599
}

// apiLabel names the error: its code, else its status number, else its text cut
// to 80 runes and quoted, else "unknown".
func apiLabel(r APIRecord) string {
	switch {
	case r.Code != "":
		return r.Code
	case r.Status > 0:
		return strconv.Itoa(r.Status)
	case r.Text != "":
		return apiTextLabel(r.Text)
	}
	return "unknown"
}

// apiTextLabel is the provider's own text as a label: newlines and tabs become
// spaces, and the result is cut to 80 runes and quoted.
func apiTextLabel(s string) string {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return strconv.Quote(s)
}

// apiEpisodeKey identifies one error record: its id, else its timestamp.
func apiEpisodeKey(r APIRecord) string {
	if r.ID != "" {
		return "id:" + r.ID
	}
	return "at:" + r.At.UTC().Format(time.RFC3339Nano)
}

// apiBackoff is the configured backoff, or the default when unset.
func (d Deps) apiBackoff() time.Duration {
	if d.APIBackoff > 0 {
		return d.APIBackoff
	}
	return defaultAPIBackoff
}

// apiGraceStart is when the grace of an episode starts: the record's own time,
// or now when that time is absent or ahead of the clock.
func apiGraceStart(r APIRecord, now time.Time) time.Time {
	if r.At.IsZero() || r.At.After(now.Add(2*time.Second)) {
		return now
	}
	return r.At
}
