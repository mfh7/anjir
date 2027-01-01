package proc

import "time"

// windowsEpochTicks is the number of 100ns ticks from 1601-01-01 to 1970-01-01.
const windowsEpochTicks = 116444736000000000

// createdAfterSnapshot reports whether created started after the snapshot.
func createdAfterSnapshot(created, snapshot time.Time) bool {
	return !created.IsZero() && created.After(snapshot)
}

// creationTime turns FILETIME ticks into a time; zero ticks give the zero time.
func creationTime(ticks uint64) time.Time {
	if ticks == 0 {
		return time.Time{}
	}
	t := int64(ticks) - windowsEpochTicks
	return time.Unix(t/10_000_000, (t%10_000_000)*100)
}

// creationElapsed returns now minus created, or 0 when created is unknown or
// in the future.
func creationElapsed(created, now time.Time) time.Duration {
	if d := now.Sub(created); !created.IsZero() && d > 0 {
		return d
	}
	return 0
}
