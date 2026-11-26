package provtable

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// Source is one built-in credential source, a [source.<provider>.<harness>]
// row of providers.toml: where the credential of that pair sits when quota.toml
// names none. It takes one kind: file with token (which may add expires, type,
// account_id and pi_key), key_file, env, or config_dirs. Source rows come from
// the embedded file only, so a user file can never set PiKey.
type Source struct {
	File        string `toml:"file"`
	Token       string `toml:"token"`
	Expires     string `toml:"expires"`
	TypeAt      string `toml:"type"`
	AccountIDAt string `toml:"account_id"`
	// PiKey marks a token that pi itself resolves ($NAME, ${NAME}).
	PiKey      bool     `toml:"pi_key"`
	KeyFile    string   `toml:"key_file"`
	Env        string   `toml:"env"`
	ConfigDirs []string `toml:"config_dirs"`
	// TryFirst names the harness of the same provider whose source is tried
	// before this one.
	TryFirst string `toml:"try_first"`
}

// Sources returns the built-in credential sources per provider and harness,
// with a leading "~/" of every path expanded against home.
func Sources(home string) (map[string]map[string]Source, error) {
	t, err := decodeEmbedded()
	if err != nil {
		return nil, err
	}
	for _, provider := range slices.Sorted(maps.Keys(t.Source)) {
		if _, ok := t.Provider[provider]; !ok {
			return nil, fmt.Errorf("embedded source %q: no [provider.%s]", provider, provider)
		}
		rows := t.Source[provider]
		for _, harness := range slices.Sorted(maps.Keys(rows)) {
			if err := checkSource(rows, harness); err != nil {
				return nil, fmt.Errorf("embedded source %s.%s: %w", provider, harness, err)
			}
		}
		for harness, src := range rows {
			src.File = expand(src.File, home)
			src.KeyFile = expand(src.KeyFile, home)
			src.ConfigDirs = slices.Clone(src.ConfigDirs)
			for i, dir := range src.ConfigDirs {
				src.ConfigDirs[i] = expand(dir, home)
			}
			rows[harness] = src
		}
	}
	return t.Source, nil
}

// checkSource checks the row of harness among the rows of one provider.
func checkSource(rows map[string]Source, harness string) error {
	s := rows[harness]
	kinds := []bool{s.File != "", s.KeyFile != "", s.Env != "", len(s.ConfigDirs) > 0}
	if len(slices.DeleteFunc(kinds, func(b bool) bool { return !b })) != 1 {
		return errors.New("want exactly one of file, key_file, env and config_dirs")
	}
	if s.File == "" && (s.Token != "" || s.Expires != "" || s.TypeAt != "" || s.AccountIDAt != "" || s.PiKey) {
		return errors.New("token, expires, type, account_id and pi_key go with file only")
	}
	for _, f := range []struct{ key, path string }{{"token", s.Token}, {"expires", s.Expires}, {"type", s.TypeAt}, {"account_id", s.AccountIDAt}} {
		if f.path != "" || (f.key == "token" && s.File != "") {
			if err := checkPath(f.key, f.path, false); err != nil {
				return err
			}
		}
	}
	if slices.Contains(s.ConfigDirs, "") {
		return errors.New("config_dirs: an entry is empty")
	}
	if s.TryFirst != "" {
		first, ok := rows[s.TryFirst]
		if !ok || s.TryFirst == harness || first.TryFirst != "" {
			return fmt.Errorf("try_first %q: want another harness of this provider with a source and no try_first", s.TryFirst)
		}
	}
	return nil
}

// expand expands a leading "~/" against home; every other path is kept.
func expand(p, home string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return p
}
