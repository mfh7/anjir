package quota

import (
	"path/filepath"
	"strings"
)

// machineRow is one row of Builtin.machine before the final judge: the lines
// it shows, whether they are judged, where they came from, and whether the
// read failed for the ended-subscription match.
type machineRow struct {
	lane     string
	account  string
	provider string
	harness  string // "" for a named account, a command provider and a lane with no harness
	lines    []Line
	read     bool
	cred     *Credential
	failed   bool
	// notUsable is a harness-path Claude login that is not usable: its line
	// stays PlainOnly even when an [[inactive]] entry also matches.
	notUsable bool
}

// endedLine is the row of an account whose subscription has ended: a failed
// line with reason not-subscribed, keeping the Name and Plan of the read.
func endedLine(lane, account string, lines []Line) Line {
	l := FailedLine(lane, account, "not-subscribed")
	if len(lines) > 0 {
		l.Plan, l.Name = lines[0].Plan, lines[0].Name
	}
	return l
}

// plainOnlyEnded is the line of a harness-path Claude login that is not
// usable: reason not-subscribed, shown in the plain form and on the board,
// skipped by --machine and ExitCode.
func plainOnlyEnded(lane, account string) Line {
	l := FailedLine(lane, account, "not-subscribed")
	l.PlainOnly = true
	return l
}

// entryLogins returns the logins of every harness an [[inactive]] entry of
// provider names, resolved as laneLookup resolves them for a launch. A harness
// whose login cannot be read is left out: nobody can tell which account it is,
// so its entry ends no other row. A top-level cmd override applies no entries.
func (b *Builtin) entryLogins(provider string) map[string][]Credential {
	if strings.TrimSpace(b.Settings.Cmd) != "" {
		return nil
	}
	tried := map[string]bool{}
	var out map[string][]Credential
	for _, e := range b.Settings.inactive {
		if e.Provider != provider || e.Harness == "" || tried[e.Harness] {
			continue
		}
		tried[e.Harness] = true
		lc, err := b.laneLookup(provider, e.Harness)
		if err != nil {
			continue
		}
		if out == nil {
			out = map[string][]Credential{}
		}
		out[e.Harness] = lc.creds
	}
	return out
}

// sameLogin reports whether two credentials are one account for matching an
// [[inactive]] entry's harness login to a row: equal non-empty sameAccount, or
// two Claude config-dir logins of the same cleaned ConfigDir.
func sameLogin(a, b Credential) bool {
	ka, kb := sameAccount(a), sameAccount(b)
	if ka != "" || kb != "" {
		return ka != "" && ka == kb
	}
	return a.ConfigDir != "" && b.ConfigDir != "" &&
		filepath.Clean(a.ConfigDir) == filepath.Clean(b.ConfigDir)
}

// loginMatches reports whether any credential of creds is the same account as c.
func loginMatches(creds []Credential, c Credential) bool {
	for _, ec := range creds {
		if sameLogin(ec, c) {
			return true
		}
	}
	return false
}

// endedRow reports whether an [[inactive]] entry ends the row: for the row's
// own harness, or for an entry's harness whose login is the same account as
// the row's login. A top-level cmd override applies no entries.
func (b *Builtin) endedRow(provider, harness string, cred *Credential, lines []Line, readOK bool, logins map[string][]Credential) bool {
	if strings.TrimSpace(b.Settings.Cmd) != "" {
		return false
	}
	if b.Settings.matchesInactive(provider, harness, lines, readOK) {
		return true
	}
	if cred == nil {
		return false
	}
	for h, creds := range logins {
		if h == harness || !loginMatches(creds, *cred) {
			continue
		}
		if b.Settings.matchesInactive(provider, h, lines, readOK) {
			return true
		}
	}
	return false
}
