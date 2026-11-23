package quota

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/chatgpt"
	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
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

// OpenAIFetcher reads the ChatGPT usage endpoint with the credential's token and
// account id. A codex lane whose GET fails falls back to the Codex CLI's newest
// rollout, the CLI's own record, as a stale reading; no other harness reads it.
// A nil client means httpget's client with a 15 second timeout.
func OpenAIFetcher(client *http.Client, url, sessions string) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := chatgpt.Read(ctx, client, url, c.Token, c.AccountID)
		if err != nil {
			if c.Harness != "codex" || sessions == "" {
				return nil, err
			}
			windows, readAt, rolloutErr := chatgpt.ReadRollout(sessions)
			if rolloutErr != nil {
				if errors.Is(rolloutErr, httpget.ErrShape) {
					return nil, rolloutErr
				}
				return nil, err
			}
			return openAILines(windows, c.Account, readAt, "rollout"), nil
		}
		return openAILines(windows, c.Account, time.Now(), "api"), nil
	}
}

// openAILines turns the windows of one read into lines of the chatgpt lane.
func openAILines(windows []chatgpt.Window, account string, readAt time.Time, source string) []Line {
	lines := make([]Line, 0, len(windows))
	for _, w := range windows {
		lines = append(lines, Line{
			Lane:       "chatgpt",
			Account:    account,
			Window:     w.Name,
			UsedPct:    w.UsedPct,
			HasUsedPct: true,
			Resets:     w.Resets,
			ReadAt:     readAt,
			Source:     source,
		})
	}
	return lines
}

// DefaultFetchers returns one live fetcher per provider that has a reader. The
// openai one reads the rollouts of home's Codex CLI on the codex lane's
// fallback path.
func DefaultFetchers(home string) map[string]Fetcher {
	return map[string]Fetcher{
		"kenari": KenariFetcher(nil, kenari.URL),
		"openai": OpenAIFetcher(nil, chatgpt.URL, filepath.Join(home, ".codex", "sessions")),
		"zai":    ZaiFetcher(nil, zai.URL),
	}
}

// NewBuiltin returns the built-in reader of one user home: pi's and the Codex
// CLI's logins as the credential sources, and the live fetchers.
func NewBuiltin(home string, s Settings) *Builtin {
	return &Builtin{Settings: s, Sources: DefaultSources(home), Fetchers: DefaultFetchers(home)}
}
