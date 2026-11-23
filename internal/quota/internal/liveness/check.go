package liveness

import "time"

// TTL is how long a cached answer stands before the profile is asked again
// (v1 LIVENESS_TTL, quota_lib.py:364).
const TTL = 6 * time.Hour

// Ask fetches a fresh answer for one key. ok false means no definite answer: a
// failed request, an unreadable login or a body that says nothing.
type Ask func() (usable bool, reason string, ok bool)

// Check returns the liveness entry of key, v1's claude_liveness
// (quota_lib.py:445-463) without its fresh flag: it asks only when the cached
// answer is missing or TTL old. The edge is v1's subtraction, so a CheckedAt
// exactly TTL back is stale and one in the future is fresh.
//
// A definite answer replaces the cache; a failed write is dropped, as v1 drops
// it (quota_lib.py:436-442) and Put is bounded by its lock wait. No answer
// keeps the cached entry at any age, and with none it is Entry{Usable: true}
// with a zero CheckedAt: a launch is not stopped by a network failure.
func Check(path, key string, now time.Time, ask Ask) Entry {
	cached, valid := Load(path)[key]
	if valid && now.Sub(cached.CheckedAt) < TTL {
		return cached
	}
	usable, reason, ok := ask()
	if !ok {
		if valid {
			return cached
		}
		return Entry{Usable: true}
	}
	e := Entry{Usable: usable, Reason: reason, CheckedAt: now.Truncate(time.Second).UTC()}
	_ = Put(path, key, e)
	return e
}
