package quota

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/mfh7/anjir/v2/internal/config"
)

// SubscriptionSeat is one seat: its lanes, the Claude homes its claude lanes
// on anthropic use, and whether reading a home failed.
type SubscriptionSeat struct {
	Name           string
	Lanes          []UnusedLane
	Homes          []string
	HomeUnreadable bool
}

// SubscriptionAccount is one merged account row.
type SubscriptionAccount struct {
	Name   string
	State  string
	Seats  []string
	Unused bool
	Doubt  bool
	Advice string
	active bool
}

// Detached returns a Builtin over the same configuration, with an empty memo.
func (b *Builtin) Detached() *Builtin {
	return &Builtin{Settings: b.Settings, Sources: b.Sources, Fetchers: b.Fetchers, Providers: b.Providers, Getenv: b.Getenv, Now: b.Now, Run: b.Run}
}

type noticeSeatMatcher struct {
	name  string
	creds []Credential
	cmds  map[string]bool
	pairs map[string]bool
}

func (b *Builtin) noticeSeatMatchers(seats []SubscriptionSeat) []noticeSeatMatcher {
	out := make([]noticeSeatMatcher, 0, len(seats))
	for _, seat := range seats {
		m := noticeSeatMatcher{name: seat.Name, cmds: map[string]bool{}, pairs: map[string]bool{}}
		homeDone := false
		for _, ul := range seat.Lanes {
			if ul.Harness == "" {
				continue
			}
			provider := Provider(config.Lane{Harness: ul.Harness, Model: ul.Model})
			if provider == "" {
				continue
			}
			if b.isCmd(provider) {
				m.cmds[provider] = true
				continue
			}
			m.pairs[provider+"\x00"+ul.Harness] = true
			if ul.Harness == "claude" && provider == "anthropic" {
				if !homeDone && !seat.HomeUnreadable {
					m.creds = append(m.creds, b.noticeHomeLogins(seat.Homes)...)
				}
				homeDone = true
				continue
			}
			used, _, _ := b.unusedLogins([]UnusedLane{ul}, nil)
			m.creds = append(m.creds, used...)
		}
		out = append(out, m)
	}
	return out
}

func (b *Builtin) noticeHomeLogins(homes []string) []Credential {
	lc, err := b.laneLookup("anthropic", "claude")
	var out []Credential
	add := func(h string) {
		c := Credential{ConfigDir: filepath.Clean(h)}
		if err == nil && len(lc.creds) > 0 {
			c, _ = lc.homeCredential(h)
		}
		out = append(out, c)
	}
	if len(homes) == 0 {
		homes = []string{""}
	}
	for _, h := range homes {
		if h == "" {
			if env := os.Getenv("CLAUDE_CONFIG_DIR"); env != "" {
				add(env)
				continue
			}
			if err == nil && len(lc.creds) > 0 {
				out = append(out, lc.creds[0])
			}
			continue
		}
		add(h)
	}
	return out
}

func (m noticeSeatMatcher) uses(b *Builtin, r machineRow) bool {
	if b.isCmd(r.provider) {
		return m.cmds[r.provider]
	}
	if r.cred == nil {
		return m.pairs[r.provider+"\x00"+r.harness]
	}
	return slices.ContainsFunc(m.creds, func(c Credential) bool { return sameLogin(*r.cred, c) })
}

// SubscriptionAccounts reads every account row once.
func (b *Builtin) SubscriptionAccounts(ctx context.Context, seats []SubscriptionSeat, lanes []UnusedLane, homes []string) []SubscriptionAccount {
	used, cmdUsed, bad := b.unusedLogins(lanes, homes)
	matchers := b.noticeSeatMatchers(seats)
	var out []SubscriptionAccount
	index := map[string]int{}
	for _, r := range b.machineRows(ctx, b.machineLanes()) {
		row := SubscriptionAccount{Name: accountRowName(r), State: subscriptionRowState(r)}
		for _, m := range matchers {
			if m.uses(b, r) && !slices.Contains(row.Seats, m.name) {
				row.Seats = append(row.Seats, m.name)
			}
		}
		if slices.ContainsFunc(r.lines, func(l Line) bool { return l.Reason == "" && !l.Ended }) && b.rowUnused(r, used, cmdUsed) {
			row.Unused, row.Advice = true, unusedAdvice(b, r)
			row.Doubt = len(doubtLabels(r.provider, bad)) > 0
		}
		row.active = row.State == SubscriptionActive
		out = mergeSubscriptionAccount(out, index, row)
	}
	return out
}

func mergeSubscriptionAccount(out []SubscriptionAccount, index map[string]int, row SubscriptionAccount) []SubscriptionAccount {
	i, ok := index[row.Name]
	if !ok {
		row.Seats = sortSeatNames(row.Seats)
		index[row.Name] = len(out)
		return append(out, row)
	}
	acc := &out[i]
	acc.State = mergeSubscriptionState(acc.State, row.State)
	acc.Seats = sortSeatNames(append(acc.Seats, row.Seats...))
	if !row.active {
		return out
	}
	switch {
	case !acc.active:
		acc.active, acc.Unused, acc.Doubt, acc.Advice = true, row.Unused, row.Doubt, row.Advice
	case !row.Unused:
		acc.Unused, acc.Doubt, acc.Advice = false, false, ""
	default:
		if acc.Advice == "" {
			acc.Advice = row.Advice
		}
		acc.Doubt = acc.Doubt || row.Doubt
	}
	return out
}

func subscriptionRowState(r machineRow) string {
	if slices.ContainsFunc(r.lines, func(l Line) bool { return l.Ended }) {
		return SubscriptionEnded
	}
	if slices.ContainsFunc(r.lines, func(l Line) bool { return l.Reason == "" }) {
		return SubscriptionActive
	}
	return SubscriptionUnknown
}

func mergeSubscriptionState(a, b string) string {
	rank := map[string]int{SubscriptionUnknown: 1, SubscriptionActive: 2, SubscriptionEnded: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func sortSeatNames(names []string) []string {
	out := slices.Compact(slices.Sorted(slices.Values(names)))
	if i := slices.Index(out, "the roster"); i >= 0 {
		out = append(slices.Delete(out, i, i+1), "the roster")
	}
	return out
}
