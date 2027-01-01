package quota

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// homeSource is the fetch memo source of a Claude home that no credential
// names, so it never shares an entry with a credential's own source.
const homeSource = "home"

// HomeReader is a Reader that can also read a claude lane with the Claude home
// its pane runs with. A pane started with CLAUDE_CONFIG_DIR set spends another
// profile than the default one, and ReadHome reads that profile's login. The
// app finds the method by type assertion; a reader without it keeps Read.
type HomeReader interface {
	ReadHome(ctx context.Context, lane config.Lane, claudeHome string) (Reading, bool, error)
}

// ReadHome reads the quota of a claude lane with the Claude home its pane runs
// with: the credential whose config dir is that home when quota.toml names one,
// else the home itself. A lane ReadHome cannot bind a home to, an empty
// claudeHome included, and a command provider of anthropic, which reads no
// login, read exactly as Read does. The login is read, never
// refreshed or written, and the Keychain item is AnthropicFetcher's choice for
// the dir: the plain one under <home>/.claude, the suffixed one elsewhere.
func (b *Builtin) ReadHome(ctx context.Context, lane config.Lane, claudeHome string) (Reading, bool, error) {
	if claudeHome == "" || lane.Harness != "claude" || Provider(lane) != "anthropic" ||
		strings.TrimSpace(b.Settings.Cmd) != "" || b.Fetchers["anthropic"] == nil || b.isCmd("anthropic") {
		return b.Read(ctx, lane)
	}
	lc, err := b.laneLookup("anthropic", "claude")
	if err != nil {
		if b.Settings.matchesInactive("anthropic", "claude", nil, false) {
			return b.inactiveReading(viaText("anthropic", "claude", ""), "")
		}
		return Reading{}, true, err
	}
	c, source := lc.homeCredential(claudeHome)
	// Another Claude home's credential is named in the note, as the old not
	// usable note did; the credential Read uses for the lane is not.
	account := ""
	if len(lc.creds) > 0 && c != lc.creds[0] {
		account = c.Account
	}
	// The home's own profile is the harness's own login, whatever table the
	// pair has; the table's credential is not.
	lc.table = source != homeSource && lc.table
	lines, err := b.fetch(ctx, b.Fetchers["anthropic"], c, source)
	if err != nil {
		if r, handled, nerr := b.notUsable(err, "anthropic", "claude", "", account); handled {
			return r, true, nerr
		}
		if errors.Is(err, ErrNotSubscribed) ||
			b.Settings.matchesInactive("anthropic", "claude", nil, false) {
			return b.inactiveReading(viaText("anthropic", "claude", ""), account)
		}
		return Reading{}, true, lc.refused(fmt.Errorf("%s: %w", viaText("anthropic", "claude", ""), err))
	}
	judged := judge(lines, b.now())
	r, _, err := Left(judged)
	if err != nil {
		if b.Settings.matchesInactive("anthropic", "claude", nil, false) {
			return b.inactiveReading(viaText("anthropic", "claude", ""), account)
		}
		return r, true, err
	}
	if b.Settings.matchesInactive("anthropic", "claude", lines, true) {
		return b.inactiveReading(viaText("anthropic", "claude", ""), account)
	}
	return r, true, nil
}

// homeCredential returns the credential that reads claudeHome and the source
// its fetch is memoised under: the credential whose config dir is that home, so
// Read and Machine share its entry, else a credential of the home itself, so
// two homes never share one.
func (l laneCreds) homeCredential(claudeHome string) (Credential, string) {
	clean := filepath.Clean(claudeHome)
	for _, c := range l.creds {
		if c.ConfigDir != "" && filepath.Clean(c.ConfigDir) == clean {
			return c, l.source()
		}
	}
	return Credential{Provider: "anthropic", Harness: "claude", Account: "claude:" + clean, ConfigDir: clean}, homeSource
}
