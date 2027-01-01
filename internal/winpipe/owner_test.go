package winpipe

import "testing"

func TestPipeOwnerRule(t *testing.T) {
	const (
		user         = `S-1-5-21-100-200-300-1001`
		defaultOwner = `S-1-5-32-544`
		other        = `S-1-5-21-100-200-300-1002`
	)
	cases := []struct {
		name         string
		owner        string
		user         string
		defaultOwner string
		want         bool
	}{
		{"owner equals user", user, user, defaultOwner, true},
		{"owner equals default owner", defaultOwner, user, defaultOwner, true},
		{"another SID", other, user, defaultOwner, false},
		{"empty owner", "", user, defaultOwner, false},
		{"empty user", user, "", defaultOwner, false},
		{"empty default owner", defaultOwner, user, "", false},
		{"all empty", "", "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ownerMatches(c.owner, c.user, c.defaultOwner); got != c.want {
				t.Errorf("ownerMatches(%q, %q, %q) = %v, want %v", c.owner, c.user, c.defaultOwner, got, c.want)
			}
		})
	}
}
