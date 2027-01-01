// Package winpipe dials Windows named pipes and checks which user owns a pipe.
package winpipe

// ownerMatches reports whether owner is this process token's user SID or its
// default owner SID. An elevated process creates objects owned by
// Administrators, which is the token's default owner. An empty SID never
// matches.
func ownerMatches(owner, user, defaultOwner string) bool {
	if owner == "" {
		return false
	}
	if user != "" && owner == user {
		return true
	}
	if defaultOwner != "" && owner == defaultOwner {
		return true
	}
	return false
}
