package quota

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func ja(n, state string, seats []string, unused, doubt bool, advice string) SubscriptionAccount {
	return SubscriptionAccount{Name: n, State: state, Seats: seats, Unused: unused, Doubt: doubt, Advice: advice}
}

func TestSubscriptionJudge(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	adv := `add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml`
	homeAdv := "set seat.<seat>.claude-home to /profiles/w for a seat that runs claude"
	one := func(s, p string) map[string]SubscriptionStored {
		return map[string]SubscriptionStored{"zai pi": {State: s, Pending: p}}
	}
	st := func(s, p string) SubscriptionState { return SubscriptionState{Accounts: one(s, p)} }
	row := func(s string, seats []string, unused bool) []SubscriptionAccount {
		return []SubscriptionAccount{ja("zai pi", s, seats, unused, false, "")}
	}
	for _, tc := range []struct {
		name, want string
		stored     SubscriptionState
		rows       []SubscriptionAccount
		accounts   map[string]SubscriptionStored
	}{
		{"ended after one read", "", st(SubscriptionActive, ""), row(SubscriptionEnded, []string{"code-writer"}, false), one(SubscriptionActive, SubscriptionEnded)},
		{"ended after two reads", "subscription ended: zai pi; used by code-writer", st(SubscriptionActive, SubscriptionEnded), row(SubscriptionEnded, []string{"code-writer"}, false), one(SubscriptionEnded, "")},
		{"unknown between two ended reads", "", st(SubscriptionActive, SubscriptionEnded), row(SubscriptionUnknown, nil, false), one(SubscriptionActive, SubscriptionEnded)},
		{"change that reverts", "", st(SubscriptionActive, SubscriptionEnded), row(SubscriptionActive, []string{"code-writer"}, false), one(SubscriptionActive, "")},
		{"back after one read", "", st(SubscriptionEnded, ""), row(SubscriptionActive, []string{"code-writer"}, false), one(SubscriptionEnded, SubscriptionActive)},
		{"back after two reads", "subscription active again: zai pi; used by code-writer", st(SubscriptionEnded, SubscriptionActive), row(SubscriptionActive, []string{"code-writer"}, false), one(SubscriptionActive, "")},
		{"new account used", "", SubscriptionState{}, row(SubscriptionActive, []string{"code-writer"}, false), one(SubscriptionActive, "")},
		{"new account unused", "account not used: zai pi: " + adv, SubscriptionState{},
			[]SubscriptionAccount{ja("zai pi", SubscriptionActive, nil, true, false, adv)}, one(SubscriptionActive, "")},
		{"new account unused in doubt", "", SubscriptionState{},
			[]SubscriptionAccount{ja("zai pi", SubscriptionActive, nil, true, true, adv)}, one(SubscriptionActive, "")},
		{"known account never reported unused again", "", st(SubscriptionActive, ""),
			[]SubscriptionAccount{ja("zai pi", SubscriptionActive, nil, true, false, adv)}, one(SubscriptionActive, "")},
		{"row name changes", "account not used: zai other: " + adv, st(SubscriptionActive, ""),
			[]SubscriptionAccount{ja("zai other", SubscriptionActive, nil, true, false, adv)},
			map[string]SubscriptionStored{"zai pi": {State: SubscriptionActive}, "zai other": {State: SubscriptionActive}}},
		{"missing row changes nothing", "", st(SubscriptionActive, SubscriptionEnded), nil, one(SubscriptionActive, SubscriptionEnded)},
		{"nil stored value counts as first read", "account not used: zai pi: " + adv, SubscriptionState{},
			[]SubscriptionAccount{ja("zai pi", SubscriptionActive, nil, true, false, adv)}, one(SubscriptionActive, "")},
		{"broken stored value counts as first read", "account not used: zai pi: " + adv, DecodeSubscriptionState("not json"),
			[]SubscriptionAccount{ja("zai pi", SubscriptionActive, nil, true, false, adv)}, one(SubscriptionActive, "")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, lines := JudgeSubscriptions(tc.stored, tc.rows, at)
			got := ""
			if len(lines) == 1 {
				got = lines[0]
			} else if len(lines) > 1 {
				t.Fatalf("lines = %q", lines)
			}
			if got != tc.want || !next.ReadAt.Equal(at) || !maps.Equal(next.Accounts, tc.accounts) {
				t.Fatalf("lines = %q ReadAt = %s accounts = %#v; want %q at %s %#v", lines, next.ReadAt, next.Accounts, tc.want, at, tc.accounts)
			}
		})
	}
	t.Run("first read, network hiccup and one wrong answer", func(t *testing.T) {
		first := []SubscriptionAccount{
			ja("zai pi", SubscriptionEnded, []string{"code-writer", "the roster"}, false, false, ""),
			ja("zai other", SubscriptionEnded, nil, false, false, ""),
			ja("claude claude:a", SubscriptionActive, []string{"code-writer"}, false, false, ""),
			ja("kenari pi", SubscriptionActive, nil, true, false, adv),
			ja("claude claude:b", SubscriptionActive, nil, true, false, homeAdv),
			ja("zai doubt", SubscriptionActive, nil, true, true, adv),
			ja("zai down", SubscriptionUnknown, nil, false, false, ""),
		}
		next, lines := JudgeSubscriptions(SubscriptionState{}, first, at)
		want := []string{"subscription ended: zai pi; used by code-writer, the roster",
			"account not used: kenari pi: " + adv, "account not used: claude claude:b: " + homeAdv}
		if !slices.Equal(lines, want) || len(next.Accounts) != 6 || next.Accounts["zai down"].State != "" {
			t.Fatalf("first read lines = %q accounts = %#v", lines, next.Accounts)
		}
		done := SubscriptionState{Accounts: one(SubscriptionEnded, "")}
		if _, lines := JudgeSubscriptions(done, row(SubscriptionUnknown, nil, false), at); len(lines) != 0 {
			t.Fatalf("hiccup sent %q", lines)
		}
		if _, lines := JudgeSubscriptions(done, row(SubscriptionEnded, []string{"code-writer"}, false), at); len(lines) != 0 {
			t.Fatalf("ended again sent %q", lines)
		}
		// one wrong answer sends nothing and reverts
		bad, _ := JudgeSubscriptions(st(SubscriptionActive, ""), row(SubscriptionEnded, []string{"code-writer"}, false), at)
		if bad.Accounts["zai pi"].Pending != SubscriptionEnded {
			t.Fatal("ended once not remembered")
		}
		if bad, lines = JudgeSubscriptions(bad, row(SubscriptionActive, []string{"code-writer"}, false), at); len(lines) != 0 || bad.Accounts["zai pi"].Pending != "" {
			t.Fatalf("revert sent %q pending %q", lines, bad.Accounts["zai pi"].Pending)
		}
		changed := []SubscriptionAccount{ja("zai other", SubscriptionActive, nil, true, false, adv)}
		next, _ = JudgeSubscriptions(st(SubscriptionActive, ""), changed, at)
		if _, lines = JudgeSubscriptions(next, changed, at.Add(time.Hour)); len(lines) != 0 {
			t.Fatalf("new name reported twice: %q", lines)
		}
	})
}
