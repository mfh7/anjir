package quota

import (
	"context"
	"net/http"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/kenari"
	"github.com/mfh7/anjir/v2/internal/quota/internal/zai"
)

// KenariFetcher reads the kenari quota endpoint with the credential's key. A
// nil client means httpget's client with a 15 second timeout.
func KenariFetcher(client *http.Client, url string) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := kenari.Read(ctx, client, url, c.Token)
		if err != nil {
			return nil, err
		}
		readAt := time.Now()
		lines := make([]Line, 0, len(windows))
		for _, w := range windows {
			lines = append(lines, Line{
				Lane:         "kenari",
				Account:      c.Account,
				Window:       w.Name,
				UsedPct:      w.UsedPct,
				HasUsedPct:   true,
				RemainingRp:  w.RemainingRp,
				HasRemaining: true,
				Resets:       w.Resets,
				ReadAt:       readAt,
				Source:       "api",
			})
		}
		return lines, nil
	}
}

// ZaiFetcher reads the z.ai quota endpoint with the credential's key. A nil
// client means httpget's client with a 15 second timeout.
func ZaiFetcher(client *http.Client, url string) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := zai.Read(ctx, client, url, c.Token)
		if err != nil {
			return nil, err
		}
		readAt := time.Now()
		lines := make([]Line, 0, len(windows))
		for _, w := range windows {
			lines = append(lines, Line{
				Lane:    "zai",
				Account: c.Account,
				Window:  w.Name,
				Used:    w.Used,
				Limit:   w.Limit,
				HasUsed: true,
				Resets:  w.Resets,
				ReadAt:  readAt,
				Source:  "api",
			})
		}
		return lines, nil
	}
}

// DefaultFetchers returns one live fetcher per provider that has a reader.
func DefaultFetchers() map[string]Fetcher {
	return map[string]Fetcher{
		"kenari": KenariFetcher(nil, kenari.URL),
		"zai":    ZaiFetcher(nil, zai.URL),
	}
}

// NewBuiltin returns the built-in reader of one user home: pi's keys as the
// credential source and the live fetchers.
func NewBuiltin(home string, s Settings) *Builtin {
	return &Builtin{Settings: s, Sources: PiSources(home), Fetchers: DefaultFetchers()}
}
