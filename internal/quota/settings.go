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

// Settings is the per-user quota file: the quota command override and the
// credential sources per provider and harness.
type Settings struct {
	Cmd         string                                 `toml:"cmd"`
	Credentials map[string]map[string]CredentialSource `toml:"credential"`
	// Providers is the embedded provider table with the file's
	// [provider.<name>] tables merged over it; nil when there is no file.
	Providers map[string]provtable.Provider `toml:"-"`
}

// SettingsPath returns the per-user quota file under home.
func SettingsPath(home string) string {
	return filepath.Join(home, ".anjir2", "quota.toml")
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
	for _, k := range md.Undecoded() {
		// provtable.Load reads and warns about [provider] itself.
		if k[0] != "provider" {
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
	if len(k) >= 4 && k[0] == "credential" {
		return fmt.Sprintf("%s: unknown key %q in [credential.%s.%s]: it takes file, token, expires, type, account_id, key_file, env or config_dirs", path, k[len(k)-1], k[1], k[2])
	}
	return fmt.Sprintf("%s: unknown key %q at the top level: it takes cmd, [credential.<provider>.<harness>] and [provider.<name>]", path, k[len(k)-1])
}

// expandHome expands a leading "~/" against home; every other path is kept.
func expandHome(p, home string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// expandHome rewrites the path values of every source against home.
func (s *Settings) expandHome(home string) {
	for provider, harnesses := range s.Credentials {
		for harness, src := range harnesses {
			src.File = expandHome(src.File, home)
			src.KeyFile = expandHome(src.KeyFile, home)
			for i, dir := range src.ConfigDirs {
				src.ConfigDirs[i] = expandHome(dir, home)
			}
			harnesses[harness] = src
		}
		s.Credentials[provider] = harnesses
	}
}
