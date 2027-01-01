package liveness

import "time"

// maxPlan is the longest plan or organization name, in bytes, an entry
// stores; a longer one is stored as "", so a server's text cannot push the
// file past maxFile.
const maxPlan = 64

// TTL is how long a usable cached answer stands before the profile is asked
// again (v1 LIVENESS_TTL, quota_lib.py:364). Not usableTTL is the shorter life
// of a not usable answer, so a renewed account is seen at the next launch.
const (
	TTL          = 6 * time.Hour
	notUsableTTL = 5 * time.Minute
)

// entryTTL is how long one entry stands before the profile is asked again.
func entryTTL(e Entry) time.Duration {
	if !e.Usable {
		return notUsableTTL
	}
	return TTL
}

// Ask fetches a fresh answer for one key, with the profile's plan name and
// organization name. ok false means no definite answer: a failed request, an
// unreadable login or a body that says nothing.
type Ask func() (usable bool, reason, plan, org string, ok bool)

// Check returns the liveness entry of key, v1's claude_liveness
// (quota_lib.py:445-463) without its fresh flag: it asks only when the cached
// answer is missing or old. A usable answer is good for TTL; a not usable one
// is asked again once notUsableTTL old. The edge is v1's subtraction, so a
// CheckedAt exactly the life back is stale and one in the future is fresh.
//
// A definite answer replaces the cache; a failed write is dropped, as v1 drops
// it (quota_lib.py:436-442) and Put is bounded by its lock wait. No answer
// keeps the cached entry at any age, and with none it is Entry{Usable: true}
// with a zero CheckedAt: a launch is not stopped by a network failure.
func Check(path, key string, now time.Time, ask Ask) Entry {
	cached, valid := Load(path)[key]
	if valid && now.Sub(cached.CheckedAt) < entryTTL(cached) {
		return cached
	}
	usable, reason, plan, org, ok := ask()
	if len(plan) > maxPlan {
		plan = ""
	}
	if len(org) > maxPlan {
		org = ""
	}
	if !ok {
		if valid {
			return cached
		}
		return Entry{Usable: true}
	}
	e := Entry{Usable: usable, Reason: reason, CheckedAt: now.Truncate(time.Second).UTC(), Plan: plan, Org: org}
	_ = Put(path, key, e)
	return e
}
