package quota

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/engine"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// Fetcher reads the quota windows of one credential. It fills Lane, Account,
// Window, the values, Resets, ReadAt and Source of each line; the caller sets
// State.
type Fetcher func(ctx context.Context, c Credential) ([]Line, error)

// Builtin is the built-in quota reader: one Fetcher per provider, credentials
// from quota.toml first and the built-in sources second. Its Read method has
// the method set of QCHK1's Reader.
type Builtin struct {
	Settings Settings
	Sources  Builtins
	Fetchers map[string]Fetcher
	// Providers is the provider table the machine lanes come from; nil means
	// the embedded one.
	Providers map[string]provtable.Provider
	// Getenv reads an environment variable; nil means os.Getenv.
	Getenv func(string) string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Run is passed to the override Checker; nil means os/exec.
	Run func(ctx context.Context, argv, env []string) (string, error)
	// StaleNote is called with a note the read wants the user to see, at most
	// once per (provider, account) for a stale rollout reading and once per
	// process for each ended-subscription note; nil prints nothing.
	StaleNote func(string)

	mu    sync.Mutex
	memo  map[string]fetched
	noted map[string]bool
}

// fetched is the memoised result of one (provider, account) fetch.
type fetched struct {
	lines []Line
	err   error
}

func (b *Builtin) getenv(k string) string {
	if b.Getenv != nil {
		return b.Getenv(k)
	}
	return os.Getenv(k)
}

func (b *Builtin) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// fetch reads one credential through the provider's Fetcher, at most once per
// Builtin value and source: a quota.toml table and the built-in login of the
// same harness share an account name, and must not share a request.
func (b *Builtin) fetch(ctx context.Context, f Fetcher, c Credential, source string) ([]Line, error) {
	key := c.Provider + "\x00" + c.Account + "\x00" + source
	b.mu.Lock()
	defer b.mu.Unlock()
	if r, ok := b.memo[key]; ok {
		return r.lines, r.err
	}
	lines, err := f(ctx, c)
	if b.memo == nil {
		b.memo = map[string]fetched{}
	}
	b.memo[key] = fetched{lines, err}
	return lines, err
}

// judge returns a copy of lines with State set against now.
func judge(lines []Line, now time.Time) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		l.State = MachineState(l.Source, l.Resets, now)
		out[i] = l
	}
	return out
}

// viaText names the login a lane read with: its own harness, or the harness
// whose login it borrowed.
func viaText(provider, harness, borrowed string) string {
	if borrowed == "" {
		return fmt.Sprintf("%s via %s", provider, harness)
	}
	return fmt.Sprintf("%s via %s, read with the %s login", provider, harness, borrowed)
}

// accountName is the account a lane's rows carry: the harness itself, or the
// harness and the borrowed login when the login came from another one.
func accountName(harness, borrowed string) string {
	if borrowed == "" {
		return harness
	}
	return fmt.Sprintf("%s:%s-login", harness, borrowed)
}

// staleNoteText is the note of a stale reading: it counts, and the one warning
// names it.
func staleNoteText(provider, harness, borrowed string, readAt time.Time) string {
	return fmt.Sprintf("quota: %s: stale reading from the codex rollout of %s, used as is",
		viaText(provider, harness, borrowed), machineTime(readAt))
}

// noteOnce calls StaleNote at most once per (provider, account), so a stale
// reading names itself one time however many lanes read it.
func (b *Builtin) noteOnce(provider, account, note string) {
	if b.StaleNote == nil {
		return
	}
	key := provider + "\x00" + account
	b.mu.Lock()
	if b.noted[key] {
		b.mu.Unlock()
		return
	}
	if b.noted == nil {
		b.noted = map[string]bool{}
	}
	b.noted[key] = true
	b.mu.Unlock()
	// Outside the lock: the note writes to stderr, and the reader's mutex
	// also guards the fetch memo.
	b.StaleNote(note)
}

// laneCreds is one lane's resolved credentials and where they came from.
type laneCreds struct {
	creds    []Credential
	borrowed string // the harness whose login was taken, "" for the lane's own
	table    bool   // the credentials came from a quota.toml table
	// first is set when the pair's built-in source names try_first: its own
	// entry is then another client's login of the provider (pi's openai
	// entry), never the harness's own (D-2147 b1).
	first bool
}

// source names the origin of the credentials for the fetch memo.
func (l laneCreds) source() string {
	if l.table {
		return "toml"
	}
	return "builtin"
}

// laneLookup resolves the credentials of one lane. A quota.toml table for the
// pair wins whole. Else the TryFirst harness of the pair's built-in source is
// tried first when it names one (pi's openai entry and the Codex CLI's login
// are taken to be one ChatGPT account, D-780): only a missing file there falls
// through to the lane's own login, and any other error of it is the lane's, so
// the lane's own login is not tried.
func (b *Builtin) laneLookup(provider, harness string) (laneCreds, error) {
	_, table := b.Settings.Credentials[provider][harness]
	first := b.Sources[provider][harness].TryFirst
	if first != "" && !table {
		creds, err := Settings{}.Lookup(provider, first, b.Sources, b.getenv, b.now())
		switch {
		case err == nil:
			return laneCreds{creds: creds, borrowed: first}, nil
		case !errors.Is(err, fs.ErrNotExist):
			return laneCreds{borrowed: first}, fmt.Errorf("%s: %w", viaText(provider, harness, first), err)
		}
	}
	creds, err := b.Settings.Lookup(provider, harness, b.Sources, b.getenv, b.now())
	return laneCreds{creds: creds, table: table, first: first != ""}, err
}

// Read returns the quota left of the lane. A configured override command wins
// for every lane. checked is true whenever the lane could not be read for a
// reason the caller should show. An HTTP 401 or 403 of the lane's own login is
// a *LoginRefusedError.
func (b *Builtin) Read(ctx context.Context, lane config.Lane) (Reading, bool, error) {
	if strings.TrimSpace(b.Settings.Cmd) != "" {
		return Checker{Cmd: b.Settings.Cmd, Run: b.Run}.Read(ctx, lane)
	}
	provider := Provider(lane)
	if provider == "" {
		return Reading{}, true, errf(ErrNoReader, nil, "no quota reader for %s/%s", lane.Harness, lane.Model)
	}
	f := b.Fetchers[provider]
	if f == nil {
		// A missing reader is a failed read, so an [[inactive]] entry without
		// a plan ends the lane here too.
		if b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
			return b.inactiveReading(viaText(provider, lane.Harness, ""), "")
		}
		return Reading{}, true, errf(ErrNoReader, nil, "%s: no built-in quota reader yet", provider)
	}
	if b.isCmd(provider) {
		lines, err := b.fetch(ctx, f, cmdCredential(provider), "cmd")
		if err != nil {
			if errors.Is(err, ErrNotSubscribed) ||
				b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
				return b.inactiveReading(provider, "")
			}
			return Reading{}, true, err
		}
		judged := judge(lines, b.now())
		r, _, leftErr := Left(judged)
		if leftErr != nil {
			if b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
				return b.inactiveReading(provider, "")
			}
			return r, true, leftErr
		}
		if b.Settings.matchesInactive(provider, lane.Harness, lines, true) {
			return b.inactiveReading(provider, "")
		}
		return r, true, nil
	}
	lc, err := b.laneLookup(provider, lane.Harness)
	if err != nil {
		if b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
			return b.inactiveReading(viaText(provider, lane.Harness, lc.borrowed), "")
		}
		return Reading{}, true, err
	}
	lines, err := b.fetch(ctx, f, lc.creds[0], lc.source())
	if err == nil && len(lines) > 0 && RefusedStatus(lc.refused(lines[0].apiErr)) != 0 {
		// A rollout reading does not hide a refused own login from a gate;
		// Machine still shows the reading.
		err = lines[0].apiErr
	}
	if err != nil {
		if r, handled, nerr := b.notUsable(err, provider, lane.Harness, lc.borrowed, ""); handled {
			return r, true, nerr
		}
		if errors.Is(err, ErrNotSubscribed) ||
			b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
			return b.inactiveReading(viaText(provider, lane.Harness, lc.borrowed), "")
		}
		return Reading{}, true, lc.refused(fmt.Errorf("%s: %w", viaText(provider, lane.Harness, lc.borrowed), err))
	}
	judged := judge(lines, b.now())
	r, stale, err := Left(judged)
	if err != nil {
		if b.Settings.matchesInactive(provider, lane.Harness, nil, false) {
			return b.inactiveReading(viaText(provider, lane.Harness, lc.borrowed), "")
		}
		return r, true, err
	}
	if b.Settings.matchesInactive(provider, lane.Harness, lines, true) {
		return b.inactiveReading(viaText(provider, lane.Harness, lc.borrowed), "")
	}
	if stale {
		b.noteOnce(provider, lc.creds[0].Account, staleNoteText(provider, lane.Harness, lc.borrowed, judged[0].ReadAt))
	}
	return r, true, nil
}

// Machine reads every machine lane and returns v1's lines: one per window of
// each credential, or one failed line per lane or credential that could not
// be read. A provider with [account] tables prints one set per named account
// instead of per harness (accountLines). Without them, a harness whose login
// reaches an account already read for the lane prints nothing, so one account
// is one set of rows (sameAccount). The override command is not used; it is
// per lane. Every read line is judged once, against one clock reading taken
// after the last fetch.
func (b *Builtin) Machine(ctx context.Context) []Line {
	return b.machine(ctx, b.machineLanes())
}

// machine reads lanes in their order, as Machine describes.
func (b *Builtin) machine(ctx context.Context, lanes []laneProvider) []Line {
	var out []Line
	for _, r := range b.machineRows(ctx, lanes) {
		out = append(out, r.lines...)
	}
	return out
}

// machineRows reads lanes in their order and returns the rows Machine prints.
func (b *Builtin) machineRows(ctx context.Context, lanes []laneProvider) []machineRow {
	var rows []machineRow
	for _, lp := range lanes {
		lane, provider := lp.lane, lp.provider
		f := b.Fetchers[provider]
		if f == nil {
			rows = append(rows, machineRow{
				lane: lane, provider: provider, failed: true,
				lines: []Line{FailedLine(lane, "", "no-reader")},
			})
			continue
		}
		if b.isCmd(provider) {
			lines, err := b.fetch(ctx, f, cmdCredential(provider), "cmd")
			if err != nil {
				rows = append(rows, machineRow{
					lane: lane, account: "cmd", provider: provider, failed: true,
					lines: []Line{FailedLine(lane, "cmd", Reason(err))},
				})
				continue
			}
			rows = append(rows, machineRow{lane: lane, account: "cmd", provider: provider, lines: lines, read: true})
			continue
		}
		if accounts := b.Settings.Accounts[provider]; len(accounts) > 0 {
			rows = append(rows, b.accountLines(ctx, f, lane, provider, accounts)...)
			continue
		}
		harnesses := b.harnesses(provider)
		if len(harnesses) == 0 {
			rows = append(rows, machineRow{
				lane: lane, provider: provider, failed: true,
				lines: []Line{FailedLine(lane, "", "no-key")},
			})
			continue
		}
		lcs := make([]laneCreds, len(harnesses))
		errs := make([]error, len(harnesses))
		for i, h := range harnesses {
			lcs[i], errs[i] = b.laneLookup(provider, h)
		}
		oneKey := b.oneKey(provider, harnesses, lcs, errs)
		seen := map[string]bool{}
		for i, h := range harnesses {
			lc, err := lcs[i], errs[i]
			keyRow := oneKey && lc.borrowed == "" && b.isKeySource(provider, h)
			if err != nil {
				account := accountName(h, lc.borrowed)
				if keyRow {
					account = ""
				}
				rows = append(rows, machineRow{
					lane: lane, account: account, provider: provider, harness: h, failed: true,
					lines: []Line{FailedLine(lane, account, Reason(err))},
				})
				continue
			}
			for _, c := range lc.creds {
				if key := sameAccount(c); key != "" {
					if seen[key] {
						continue
					}
					seen[key] = true
				}
				account := c.Account
				switch {
				case lc.borrowed != "":
					account = accountName(h, lc.borrowed)
				case keyRow:
					account = ""
				}
				cred := c
				lines, err := b.fetch(ctx, f, c, lc.source())
				if err != nil {
					if errors.Is(err, ErrNotUsable) || errors.Is(err, ErrLoginEnded) {
						// v1's machine form prints no line for a not usable
						// Claude login; the plain form and the board still
						// show it ended.
						rows = append(rows, machineRow{
							lane: lane, account: account, provider: provider, harness: h,
							cred: &cred, failed: true, notUsable: true,
							lines: []Line{plainOnlyEnded(lane, account)},
						})
						continue
					}
					rows = append(rows, machineRow{
						lane: lane, account: account, provider: provider, harness: h,
						cred: &cred, failed: true,
						lines: []Line{failedLine(lane, account, err)},
					})
					continue
				}
				if account != c.Account {
					lines = borrowLines(lines, account)
				}
				failed := len(lines) > 0 && RefusedStatus(lc.refused(lines[0].apiErr)) != 0
				rows = append(rows, machineRow{
					lane: lane, account: account, provider: provider, harness: h,
					cred: &cred, failed: failed, read: true, lines: lines,
				})
			}
		}
	}
	logins := map[string]map[string][]Credential{}
	for i := range rows {
		if _, ok := logins[rows[i].provider]; !ok {
			logins[rows[i].provider] = b.entryLogins(rows[i].provider)
		}
	}
	now := b.now()
	ps := b.providers()
	colors, displays := map[string]string{}, map[string]string{}
	for _, lp := range lanes {
		colors[lp.lane] = string(ps[lp.provider].Color)
		displays[lp.lane] = string(ps[lp.provider].Display)
	}
	for i := range rows {
		r := &rows[i]
		if r.read {
			r.lines = judge(r.lines, now)
		}
		if !r.notUsable {
			if r.read && !r.failed {
				if _, _, err := Left(r.lines); err != nil {
					r.failed = true
				}
			}
			readOK := !r.failed
			var lines []Line
			if readOK {
				lines = r.lines
			}
			if b.endedRow(r.provider, r.harness, r.cred, lines, readOK, logins[r.provider]) {
				r.lines = []Line{endedLine(r.lane, r.account, r.lines)}
			}
		}
		for j, l := range r.lines {
			l.Color = colors[l.Lane]
			l.Display = displays[l.Lane]
			r.lines[j] = l
		}
	}
	return rows
}

// isKeySource reports whether the pair's source, the quota.toml table else
// the built-in one, yields an API key.
func (b *Builtin) isKeySource(provider, harness string) bool {
	src, ok := b.Settings.Credentials[provider][harness]
	if !ok {
		src = b.Sources[provider][harness]
	}
	return src.isKey()
}

// oneKey reports whether the provider's API-key pairs come to at most one key:
// a key's quota belongs to the key, not to the harness whose file holds it, so
// its rows then carry no account and name the lane alone (D-1998). Distinct
// keys, or a key beside a key pair that failed, keep their harness accounts so
// every view tells them apart. A failed pair counts as a key of its own.
func (b *Builtin) oneKey(provider string, harnesses []string, lcs []laneCreds, errs []error) bool {
	keys := map[string]bool{}
	for i, h := range harnesses {
		if lcs[i].borrowed != "" || !b.isKeySource(provider, h) {
			continue
		}
		if errs[i] != nil {
			keys["harness\x00"+h] = true
			continue
		}
		for _, c := range lcs[i].creds {
			keys["token\x00"+c.Token] = true
		}
	}
	return len(keys) <= 1
}

// sameAccount is what makes two credentials one account for the fold of
// Machine: the account id the login names, else the token itself; "" when the
// credential has neither (a login read later from a config dir), which never
// folds.
func sameAccount(c Credential) string {
	if c.AccountID != "" {
		return "id\x00" + c.AccountID
	}
	if c.Token != "" {
		return "token\x00" + c.Token
	}
	return ""
}

// accountLines reads a provider's named accounts, sorted by name, each under
// its name: its windows, or one failed line naming why it could not be read.
func (b *Builtin) accountLines(ctx context.Context, f Fetcher, lane, provider string, accounts map[string]CredentialSource) []machineRow {
	var out []machineRow
	for _, name := range slices.Sorted(maps.Keys(accounts)) {
		row := machineRow{lane: lane, account: name, provider: provider, failed: true}
		creds, err := accounts[name].resolve(provider, name, b.getenv, b.now())
		if err == nil && len(creds) == 0 {
			err = errf(ErrNoKey, nil, "%s account %s: no login", provider, name)
		}
		if err != nil {
			row.lines = []Line{FailedLine(lane, name, Reason(err))}
			out = append(out, row)
			continue
		}
		// A named account is no harness: an empty Harness keeps the
		// harness-only codex rollout off its reading. Its Account is the
		// table's name, so two accounts never share one memo entry.
		c := creds[0]
		c.Harness = ""
		c.Account = name
		cred := c
		row.cred = &cred
		lines, err := b.fetch(ctx, f, c, "account")
		if err != nil {
			l := failedLine(lane, name, err)
			if errors.Is(err, ErrNotUsable) || errors.Is(err, ErrLoginEnded) {
				// A named account keeps its reason=error line in --machine;
				// it only gains Ended. A matching entry makes it a declared
				// row.
				l.Ended = true
			}
			row.lines = []Line{l}
			out = append(out, row)
			continue
		}
		row.lines = borrowLines(lines, name)
		row.read = true
		row.failed = false
		out = append(out, row)
	}
	return out
}

// providers is b.Providers, or the embedded table when it is nil.
func (b *Builtin) providers() map[string]provtable.Provider {
	if b.Providers != nil {
		return b.Providers
	}
	ps, _ := provtable.Defaults()
	return ps
}

// isCmd reports a command provider (D-1341): it needs no credential.
func (b *Builtin) isCmd(provider string) bool {
	return b.providers()[provider].Cmd != ""
}

// cmdCredential is the one credential of a command provider.
func cmdCredential(provider string) Credential {
	return Credential{Provider: provider, Account: "cmd"}
}

// laneProvider is one machine lane and the provider behind it.
type laneProvider struct{ lane, provider string }

// machineLanes returns the machine lanes in order: v1's four at their
// positions, then the lanes of added providers sorted by name (D3). A v1 lane
// no provider holds has the provider "", so it still prints its no-reader
// line.
func (b *Builtin) machineLanes() []laneProvider {
	byLane := map[string]string{}
	for name, p := range b.providers() {
		byLane[p.Lane] = name
	}
	out := make([]laneProvider, 0, len(MachineLanes)+len(byLane))
	for _, lane := range MachineLanes {
		out = append(out, laneProvider{lane, byLane[lane]})
		delete(byLane, lane)
	}
	for _, lane := range slices.Sorted(maps.Keys(byLane)) {
		out = append(out, laneProvider{lane, byLane[lane]})
	}
	return out
}

// borrowLines returns copies of lines under the account of a borrowed read or
// of a lone key (none), so the memoised lines of the login stay as they are.
func borrowLines(lines []Line, account string) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		l.Account = account
		out[i] = l
	}
	return out
}

// harnesses lists the harnesses that have a credential source for the
// provider in quota.toml or the built-in sources, sorted.
func (b *Builtin) harnesses(provider string) []string {
	seen := map[string]bool{}
	for h := range b.Settings.Credentials[provider] {
		seen[h] = true
	}
	for h := range b.Sources[provider] {
		seen[h] = true
	}
	hs := make([]string, 0, len(seen))
	for h := range seen {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	return hs
}

// failedLine is FailedLine for err, with the plan and display name a
// shownError carries and the provider's short code beside a parse reason.
func failedLine(lane, account string, err error) Line {
	l := FailedLine(lane, account, Reason(err))
	var se *shownError
	if errors.As(err, &se) {
		l.Plan, l.Name = se.plan, se.name
	}
	if l.Reason == "parse" {
		l.Code = engine.ShapeCode(err)
	}
	return l
}
