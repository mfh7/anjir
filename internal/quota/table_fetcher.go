package quota

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/quota/internal/engine"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// TableFetcher reads the endpoint of provider p with the generic engine and
// fills one Line per window, with the credential's token and account id in
// p's header templates. A nil client means httpget's client with a 15 second
// timeout.
func TableFetcher(client *http.Client, p provtable.Provider) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := engine.Read(ctx, client, p, c.Token, c.AccountID)
		if err != nil {
			return nil, err
		}
		readAt := time.Now()
		lines := make([]Line, 0, len(windows))
		for _, w := range windows {
			lines = append(lines, Line{
				Lane:         p.Lane,
				Account:      c.Account,
				Window:       w.Name,
				UsedPct:      w.UsedPct,
				HasUsedPct:   w.HasUsedPct,
				Used:         w.Used,
				Limit:        w.Limit,
				HasUsed:      w.HasUsed,
				RemainingRp:  w.Remaining,
				HasRemaining: w.HasRemaining,
				Resets:       w.Resets,
				ReadAt:       readAt,
				Source:       "api",
				Plan:         PlanName(w.Plan),
			})
		}
		return lines, nil
	}
}

// builtinTableFetcher is the TableFetcher of the built-in provider name. A
// table that does not load, or has no such provider, gives a fetcher that
// returns that error on every read, so one bad table never hides the other
// providers.
func builtinTableFetcher(tables map[string]provtable.Provider, err error, name string) Fetcher {
	p, ok := tables[name]
	if err == nil && !ok {
		err = fmt.Errorf("no built-in provider %q", name)
	}
	if err != nil {
		return func(context.Context, Credential) ([]Line, error) { return nil, err }
	}
	return TableFetcher(nil, p)
}

const maxPlan = 40

// PlanName turns a raw plan value into its display name the way v1's titled
// does (quota_lib.py:389): underscores become spaces and each word starts
// upper-case, so "max_5x" is "Max 5x". A value with a rune that is not
// printable, or longer than maxPlan runes after that, is "": server text never
// reaches a terminal with an escape sequence in it.
func PlanName(raw string) string {
	words := strings.Fields(strings.ReplaceAll(raw, "_", " "))
	for i, w := range words {
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	name := strings.Join(words, " ")
	if utf8.RuneCountInString(name) > maxPlan {
		return ""
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return ""
		}
	}
	return name
}

// OrgName is the display form of an organization name: its words joined by
// single spaces, "" when that is longer than maxPlan runes or holds a rune
// that is not printable, as PlanName refuses one.
func OrgName(raw string) string {
	name := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(name) > maxPlan {
		return ""
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return ""
		}
	}
	return name
}
