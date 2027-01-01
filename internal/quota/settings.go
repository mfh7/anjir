package quota

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// CredentialSource is one [credential.<provider>.<harness>] table: where the
// credential of that pair comes from. Exactly one kind of value is used:
// file with token, which may also name type and account_id, key_file, env, or
// config_dirs.
type CredentialSource struct {
	File       string   `toml:"file"`
	Token      string   `toml:"token"`
	Expires    string   `toml:"expires"`
	KeyFile    string   `toml:"key_file"`
	Env        string   `toml:"env"`
	ConfigDirs []string `toml:"config_dirs"`
	// PiKey marks a token that pi itself resolves: a literal, $NAME or ${NAME}
	// from the environment, or a leading !command. It comes from a built-in
	// source only, never from quota.toml, so the file cannot turn it on.
	PiKey bool `toml:"-"`
	// TypeAt is the dotted path of the credential type in the file. When the
	// path holds a value, only "oauth" is taken: an "api_key" is ErrAPIKey, and
	// any other kind or a non-string value is refused; a file without the path
	// is taken. It goes with file and token only.
	TypeAt string `toml:"type"`
	// AccountIDAt is the dotted path of the ChatGPT account id in the file;
	// the usage request sends it as ChatGPT-Account-Id. It goes with file and
	// token only.
	AccountIDAt string `toml:"account_id"`
	// TryFirst names the harness of the same provider whose built-in source a
	// lane tries before its own: a missing file there falls through to the
	// lane's own source. It comes from a built-in source only, never from
	// quota.toml, whose table for the pair wins whole.
	TryFirst string `toml:"-"`
}

// Settings is the per-user quota file: the quota command override, the
// credential sources per provider and harness, and the named accounts per
// provider.
type Settings struct {
	Cmd         string                                 `toml:"cmd"`
	Credentials map[string]map[string]CredentialSource `toml:"credential"`
	// Accounts is the [account.<provider>.<name>] tables: the logins of a
	// provider's subscriptions under the user's own names. A provider with
	// account tables prints one set of machine rows per account (D-1383).
	Accounts map[string]map[string]CredentialSource `toml:"account"`
	// Inactive is the raw [[inactive]] value: the user's declaration that a
	// subscription has ended. LoadSettings checks each entry by hand and keeps
	// the valid ones in inactive, so a wrong entry warns and never fails the
	// load.
	Inactive any `toml:"inactive"`
	// inactive holds the valid [[inactive]] entries.
	inactive []inactiveEntry
	// Providers is the embedded provider table with the file's
	// [provider.<name>] tables merged over it; nil when there is no file.
	Providers map[string]provtable.Provider `toml:"-"`
}

// SettingsPath returns the per-user quota file under home.
func SettingsPath(home string) string {
	return filepath.Join(home, ".anjir2", "quota.toml")
}

// HasReader reports whether the settings have a quota reader for provider: the
// override command reads every lane, else the provider is in the provider
// table, or in the built-in tables when the file is absent. A table the load
// left out with a warning is not in the table and does not count.
func (s Settings) HasReader(provider string) bool {
	if strings.TrimSpace(s.Cmd) != "" {
		return true
	}
	if s.Providers != nil {
		_, ok := s.Providers[provider]
		return ok
	}
	defaults, err := provtable.Defaults()
	if err != nil {
		return false
	}
	_, ok := defaults[provider]
	return ok
}

// LoadSettings reads the per-user quota file for home. A missing file gives an
// empty Settings and no warning. A TOML syntax error names the path. An unknown
// key is a warning, not an error: a broken per-user file must not block a
// launch. LoadSettings reads only quota.toml, never a credential file.
func LoadSettings(home string) (Settings, []string, error) {
	path := SettingsPath(home)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Settings{}, nil, nil
		}
		return Settings{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	var s Settings
	md, err := toml.DecodeFile(path, &s)
	if err != nil {
		return Settings{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	providers, warnings, err := provtable.Load(path)
	if err != nil {
		return Settings{}, nil, err
	}
	s.Providers = providers
	entries, inactiveWarnings := parseInactiveEntries(path, s.Inactive)
	s.inactive = entries
	warnings = append(warnings, inactiveWarnings...)
	warnings = append(warnings, s.dropUnknownAccounts(path)...)
	for _, k := range md.Undecoded() {
		// provtable.Load reads and warns about [provider] itself; the
		// [[inactive]] entries are checked by hand above.
		if k[0] != "provider" && k[0] != "inactive" {
			warnings = append(warnings, unknownKeyWarning(path, k))
		}
	}
	sort.Strings(warnings)
	s.expandHome(home)
	return s, warnings, nil
}

// unknownKeyWarning names one key the file does not take and the table it sits
// in.
func unknownKeyWarning(path string, k toml.Key) string {
	if len(k) >= 4 && (k[0] == "credential" || k[0] == "account") {
		return fmt.Sprintf("%s: unknown key %q in [%s.%s.%s]: it takes file, token, expires, type, account_id, key_file, env or config_dirs", path, k[len(k)-1], k[0], k[1], k[2])
	}
	return fmt.Sprintf("%s: unknown key %q at the top level: it takes cmd, [credential.<provider>.<harness>], [account.<provider>.<name>], [provider.<name>] and [[inactive]]", path, k[len(k)-1])
}

// dropUnknownAccounts removes the account tables of a provider the provider
// table does not hold, or of a command provider, which reads no login, and
// each table with more than one config dir, since an account is one login;
// each one is a warning.
func (s *Settings) dropUnknownAccounts(path string) []string {
	var warnings []string
	for provider, accounts := range s.Accounts {
		for name, src := range accounts {
			if len(src.ConfigDirs) > 1 {
				warnings = append(warnings, fmt.Sprintf("%s: [account.%s.%s] left out: an account is one login, config_dirs names %d", path, provider, name, len(src.ConfigDirs)))
				delete(accounts, name)
			}
		}
	}
	for provider := range s.Accounts {
		p, ok := s.Providers[provider]
		switch {
		case !ok:
			warnings = append(warnings, fmt.Sprintf("%s: [account.%s.*] left out: no provider %q", path, provider, provider))
		case p.Cmd != "":
			warnings = append(warnings, fmt.Sprintf("%s: [account.%s.*] left out: provider %q reads its quota from a command, not a login", path, provider, provider))
		default:
			continue
		}
		delete(s.Accounts, provider)
	}
	return warnings
}

// expandHome expands a leading "~/" against home; every other path is kept.
func expandHome(p, home string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// expandHome rewrites the path values of every source and account against
// home.
func (s *Settings) expandHome(home string) {
	for _, tables := range []map[string]map[string]CredentialSource{s.Credentials, s.Accounts} {
		for _, sources := range tables {
			for name, src := range sources {
				src.File = expandHome(src.File, home)
				src.KeyFile = expandHome(src.KeyFile, home)
				for i, dir := range src.ConfigDirs {
					src.ConfigDirs[i] = expandHome(dir, home)
				}
				sources[name] = src
			}
		}
	}
}
